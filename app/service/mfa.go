package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strconv"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/event"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	errContract "bit-labs.cn/owl/contract/errors"
	contractEvent "bit-labs.cn/owl/contract/event"
	"bit-labs.cn/owl/utils"
	"github.com/golang-module/carbon"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

const (
	mfaEnrollKeyPrefix = "admin:mfa:enroll:"
	mfaTicketKeyPrefix = "admin:mfa:ticket:"
	mfaEnrollTTL       = 10 * time.Minute
	mfaTicketTTL       = 5 * time.Minute
	mfaIssuer          = "BitLabs"
	recoveryCodeCount  = 2
)

type MFAEnrollView struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauthUrl"`
	QRCode     string `json:"qrCode"`
}

type MFAConfirmResult struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

type mfaTicket struct {
	TenantID   string `json:"tenantId,omitempty"`
	UserID     uint   `json:"userId"`
	RememberMe bool   `json:"rememberMe"`
	IP         string `json:"ip"`
	UserAgent  string `json:"userAgent"`
	DeviceID   string `json:"deviceId"`
}

type VerifyMFAReq struct {
	Ticket string `json:"ticket" validate:"required"`
	Code   string `json:"code" validate:"required"`
}

type ConfirmMFAReq struct {
	Code string `json:"code" validate:"required,len=6"`
}

type DisableMFAReq struct {
	Code string `json:"code" validate:"required"`
}

// CompleteLogin 在认人成功后签发会话。已开启双因素认证时只返回一次性票据。
func (i *UserService) CompleteLogin(ctx context.Context, user *model.User, remember bool, loginCtx *LoginContext, deviceID string) (*LoginResp, error) {
	if user == nil || user.ID == 0 && !user.IsSuperAdmin {
		return nil, ErrLogin
	}
	if mfaOn(user) {
		ticket, err := i.issueMFATicket(ctx, user, remember, loginCtx, deviceID)
		if err != nil {
			return nil, err
		}
		return &LoginResp{MFARequired: true, MFATicket: ticket}, nil
	}
	return i.issueSession(ctx, user, remember, loginCtx, deviceID)
}

// VerifyMFA 校验动态码或恢复码，通过后签发登录会话。恢复码用过即作废。
func (i *UserService) VerifyMFA(ctx context.Context, req *VerifyMFAReq) (*LoginResp, error) {
	if err := i.validate.Struct(req); err != nil {
		return nil, err
	}
	key := mfaTicketKeyPrefix + strings.TrimSpace(req.Ticket)
	raw, err := i.redisClient.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, errContract.NewBizError("MFA_TICKET_EXPIRED", "验证已过期，请重新登录")
		}
		return nil, err
	}
	var ticket mfaTicket
	if err = json.Unmarshal([]byte(raw), &ticket); err != nil {
		return nil, err
	}
	if tid, ok := tenant.ID(ctx); ok && tid != ticket.TenantID {
		return nil, ErrLogin
	}
	if ticket.TenantID != "" {
		ctx = tenant.WithID(ctx, ticket.TenantID)
	}
	user, err := i.userRepo.WithContext(ctx).FindById(ticket.UserID)
	if err != nil {
		return nil, err
	}
	if !mfaOn(user) {
		return nil, errContract.NewBizError("MFA_NOT_ENABLED", "该账号未开启双因素认证")
	}
	if err = i.consumeMFACode(ctx, user, req.Code); err != nil {
		return nil, err
	}
	if err = i.redisClient.Del(ctx, key).Err(); err != nil {
		return nil, err
	}
	return i.issueSession(ctx, user, ticket.RememberMe, &LoginContext{IP: ticket.IP, UserAgent: ticket.UserAgent}, ticket.DeviceID)
}

// BeginMFA 生成尚未生效的密钥，等用户输入一次正确动态码后再保存。
func (i *UserService) BeginMFA(ctx context.Context, userID uint) (*MFAEnrollView, error) {
	user, err := i.userRepo.WithContext(ctx).FindById(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errContract.NewBizError("MFA_ACCOUNT_NOT_FOUND", "账号不存在，无法开启双因素认证")
		}
		return nil, err
	}
	if mfaOn(user) {
		return nil, errContract.NewBizError("MFA_ALREADY_ENABLED", "双因素认证已开启")
	}
	secret, err := newTOTPSecret()
	if err != nil {
		return nil, err
	}
	if err = i.redisClient.Set(ctx, mfaEnrollKeyPrefix+userIDString(userID), secret, mfaEnrollTTL).Err(); err != nil {
		return nil, err
	}
	account := user.Email
	if account == "" {
		account = user.Username
	}
	otpauthURL := totpAuthURL(mfaIssuer, account, secret)
	qrCode, err := totpQRCode(otpauthURL)
	if err != nil {
		return nil, err
	}
	return &MFAEnrollView{Secret: secret, OTPAuthURL: otpauthURL, QRCode: qrCode}, nil
}

// ConfirmMFA 校验动态码后开启双因素认证，并返回只展示一次的两条恢复码。
func (i *UserService) ConfirmMFA(ctx context.Context, userID uint, code string) (*MFAConfirmResult, error) {
	key := mfaEnrollKeyPrefix + userIDString(userID)
	secret, err := i.redisClient.Get(ctx, key).Result()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, errContract.NewBizError("MFA_ENROLL_EXPIRED", "开启已过期，请重新开始")
		}
		return nil, err
	}
	if !verifyTOTP(secret, code, time.Now()) {
		return nil, errContract.NewBizError("MFA_CODE_INVALID", "动态码错误")
	}
	plain, hashes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(hashes)
	if err != nil {
		return nil, err
	}
	user, err := i.userRepo.WithContext(ctx).FindById(userID)
	if err != nil {
		return nil, err
	}
	user.MFAStatus = model.MFAStatusEnabled
	user.MFASecret = secret
	user.MFARecoveryCodes = string(encoded)
	if err = i.userRepo.WithContext(ctx).Save(user); err != nil {
		return nil, err
	}
	_ = i.redisClient.Del(ctx, key).Err()
	return &MFAConfirmResult{RecoveryCodes: plain}, nil
}

// DisableMFA 用动态码或恢复码关闭双因素认证，并清空恢复码。
func (i *UserService) DisableMFA(ctx context.Context, userID uint, code string) error {
	user, err := i.userRepo.WithContext(ctx).FindById(userID)
	if err != nil {
		return err
	}
	if !mfaOn(user) {
		return errContract.NewBizError("MFA_NOT_ENABLED", "双因素认证未开启")
	}
	if err = i.consumeMFACode(ctx, user, code); err != nil {
		return err
	}
	user.MFAStatus = model.MFAStatusDisabled
	user.MFASecret = ""
	user.MFARecoveryCodes = ""
	return i.userRepo.WithContext(ctx).Save(user)
}

// AuthorizeSensitive 在解绑等敏感操作前复核双因素认证。未开启时直接通过。
func (i *UserService) AuthorizeSensitive(ctx context.Context, userID uint, code string) error {
	user, err := i.userRepo.WithContext(ctx).FindById(userID)
	if err != nil {
		return err
	}
	if !mfaOn(user) {
		return nil
	}
	return i.consumeMFACode(ctx, user, code)
}

func (i *UserService) issueMFATicket(ctx context.Context, user *model.User, remember bool, loginCtx *LoginContext, deviceID string) (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ticket := hex.EncodeToString(buf)
	tid, _ := tenant.ID(ctx)
	payload := mfaTicket{TenantID: tid, UserID: user.ID, RememberMe: remember, DeviceID: deviceID}
	if loginCtx != nil {
		payload.IP = loginCtx.IP
		payload.UserAgent = loginCtx.UserAgent
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	if err = i.redisClient.Set(ctx, mfaTicketKeyPrefix+ticket, raw, mfaTicketTTL).Err(); err != nil {
		return "", err
	}
	return ticket, nil
}

func (i *UserService) issueSession(ctx context.Context, user *model.User, remember bool, loginCtx *LoginContext, deviceID string) (*LoginResp, error) {
	if i.jwtSvc != nil {
		nextCtx, resp, done, err := i.resolveLoginTenant(ctx, user, remember, loginCtx, deviceID)
		if err != nil {
			return nil, err
		}
		if done {
			return resp, nil
		}
		ctx = nextCtx
	}

	var token string
	var err error
	if remember {
		token, err = i.jwtSvc.GenerateTokenWithTTL(user, 30*24*time.Hour)
	} else {
		token, err = i.jwtSvc.GenerateToken(user)
	}
	if err != nil {
		return nil, err
	}

	ip, ua := "", ""
	if loginCtx != nil {
		ip = loginCtx.IP
		ua = loginCtx.UserAgent
	}
	if deviceID != "" {
		i.recordTrustedDevice(ctx, user.ID, deviceID, ip, ua, false)
	}

	loginEvt, err := contractEvent.NewEvent(event.UserLoginSuccess, &LoginSuccessEvent{
		Ctx:          ctx,
		UserID:       user.ID,
		Username:     user.Username,
		IsSuperAdmin: user.IsSuperAdmin || user.IsTenantAdmin,
		IP:           ip,
		UserAgent:    ua,
		LoginTime:    carbon.Now().ToDateTimeString(),
	}, contractEvent.WithPriority(contractEvent.PriorityHigh))
	if err != nil {
		return nil, err
	}
	if err = i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return i.eventBus.PublishTx(ctx, tx, loginEvt)
	}); err != nil {
		return nil, err
	}
	return &LoginResp{User: user, AccessToken: token, RememberMe: remember}, nil
}

func (i *UserService) consumeMFACode(ctx context.Context, user *model.User, code string) error {
	if verifyTOTP(user.MFASecret, code, time.Now()) {
		return nil
	}
	normalized := normalizeRecoveryCode(code)
	if normalized == "" {
		return errContract.NewBizError("MFA_CODE_INVALID", "动态码或恢复码错误")
	}
	var hashes []string
	if strings.TrimSpace(user.MFARecoveryCodes) != "" {
		if err := json.Unmarshal([]byte(user.MFARecoveryCodes), &hashes); err != nil {
			return err
		}
	}
	for idx, hash := range hashes {
		if !utils.BcryptCheck(normalized, hash) {
			continue
		}
		hashes = append(hashes[:idx], hashes[idx+1:]...)
		encoded, err := json.Marshal(hashes)
		if err != nil {
			return err
		}
		user.MFARecoveryCodes = string(encoded)
		return i.userRepo.WithContext(ctx).UpdateAuthColumn(user.ID, "mfa_recovery_codes", user.MFARecoveryCodes)
	}
	return errContract.NewBizError("MFA_CODE_INVALID", "动态码或恢复码错误")
}

func mfaOn(user *model.User) bool {
	return user != nil && user.MFAStatus == model.MFAStatusEnabled && strings.TrimSpace(user.MFASecret) != ""
}

func userIDString(id uint) string {
	return strconv.FormatUint(uint64(id), 10)
}

func newRecoveryCodes() (plain []string, hashes []string, err error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	plain = make([]string, 0, recoveryCodeCount)
	hashes = make([]string, 0, recoveryCodeCount)
	for n := 0; n < recoveryCodeCount; n++ {
		buf := make([]byte, 8)
		for i := range buf {
			idx, randErr := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
			if randErr != nil {
				return nil, nil, randErr
			}
			buf[i] = alphabet[idx.Int64()]
		}
		raw := string(buf)
		display := raw[:4] + "-" + raw[4:]
		plain = append(plain, display)
		hashes = append(hashes, utils.BcryptHash(raw))
	}
	return plain, hashes, nil
}

func normalizeRecoveryCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, "-", "")
	code = strings.ReplaceAll(code, " ", "")
	return code
}
