package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	errContract "bit-labs.cn/owl/contract/errors"
	mailerContract "bit-labs.cn/owl/contract/mailer"
	"bit-labs.cn/owl/provider/mailer"
	"bit-labs.cn/owl/utils"
	"gorm.io/gorm"
)

const defaultOAuthPendingTTL = 10 * time.Minute

type OAuthPendingView struct {
	Provider         string `json:"provider"`
	ProviderName     string `json:"providerName"`
	Nickname         string `json:"nickname"`
	Email            string `json:"email,omitempty"`
	Phone            string `json:"phone,omitempty"`
	MatchedBy        string `json:"matchedBy,omitempty"`
	MatchedHint      string `json:"matchedHint,omitempty"`
	MatchedEmailHint string `json:"matchedEmailHint,omitempty"`
	MatchedPhoneHint string `json:"matchedPhoneHint,omitempty"`
	HasMatchedEmail  bool   `json:"hasMatchedEmail,omitempty"`
	HasMatchedPhone  bool   `json:"hasMatchedPhone,omitempty"`
	PrefillAccount   string `json:"prefillAccount,omitempty"`
}

// SMSSender 定义发送短信验证码的可选回调，由外部短信模块注入。
type SMSSender func(ctx context.Context, phone, code string) error

type OAuthPendingService struct {
	mu          sync.Mutex
	store       OAuthStore
	identitySvc *UserIdentityService
	userRepo    repository.UserRepositoryInterface
	jwtSvc      *jwt.JWTService
	mailer      *mailer.MailerManager
	smsSender   SMSSender
	userSvc     *UserService
}

func (s *OAuthPendingService) SetSMSSender(fn SMSSender) {
	s.smsSender = fn
}

func (s *OAuthPendingService) SetUserService(userSvc *UserService) {
	s.userSvc = userSvc
}

func NewOAuthPendingService(
	store OAuthStore,
	identitySvc *UserIdentityService,
	userRepo repository.UserRepositoryInterface,
	jwtSvc *jwt.JWTService,
	mailerMgr *mailer.MailerManager,
) *OAuthPendingService {
	return &OAuthPendingService{
		store:       store,
		identitySvc: identitySvc,
		userRepo:    userRepo,
		jwtSvc:      jwtSvc,
		mailer:      mailerMgr,
	}
}

// CreatePending 匹配系统内潜在账号并生成短期 pending_token 存入 OAuthStore。
func (s *OAuthPendingService) CreatePending(
	ctx context.Context,
	provider, providerName, providerUserID, username, nickname, email, phone, rawJSON string,
) (string, error) {
	matchedUID, matchedBy, matchedHint := s.identitySvc.MatchCandidateUser(ctx, phone, email, username)
	token, err := randomHexToken(24)
	if err != nil {
		return "", err
	}
	data := &OAuthPendingData{
		Provider:       provider,
		ProviderName:   providerName,
		ProviderUserID: providerUserID,
		Username:       username,
		Nickname:       nickname,
		Email:          strings.ToLower(strings.TrimSpace(email)),
		Phone:          strings.TrimSpace(phone),
		RawJSON:        rawJSON,
		MatchedUserID:  matchedUID,
		MatchedBy:      matchedBy,
		MatchedHint:    matchedHint,
		ExpiresAt:      time.Now().Add(defaultOAuthPendingTTL),
	}
	if err := s.store.SaveOAuthPending(ctx, token, data, defaultOAuthPendingTTL); err != nil {
		return "", err
	}
	return token, nil
}

func (s *OAuthPendingService) GetPendingView(ctx context.Context, token string) (*OAuthPendingView, error) {
	data, err := s.store.GetOAuthPending(ctx, strings.TrimSpace(token))
	if err != nil {
		return nil, errContract.NewBizError("OAUTH_PENDING_EXPIRED", "授权会话已过期，请重新登录")
	}
	view := &OAuthPendingView{
		Provider:     data.Provider,
		ProviderName: data.ProviderName,
		Nickname:     data.Nickname,
		Email:        data.Email,
		Phone:        data.Phone,
		MatchedBy:    data.MatchedBy,
		MatchedHint:  data.MatchedHint,
	}
	if data.MatchedUserID > 0 {
		if u, uErr := s.userRepo.WithContext(ctx).FindById(data.MatchedUserID); uErr == nil && u != nil {
			if strings.TrimSpace(u.Email) != "" {
				view.HasMatchedEmail = true
				view.MatchedEmailHint = maskEmail(u.Email)
			}
			if strings.TrimSpace(u.Phone) != "" {
				view.HasMatchedPhone = true
				view.MatchedPhoneHint = maskPhone(u.Phone)
			}
		}
	}
	if data.MatchedBy == "phone" && data.Phone != "" {
		view.PrefillAccount = data.Phone
	} else if data.MatchedBy == "email" && data.Email != "" {
		view.PrefillAccount = data.Email
	}
	return view, nil
}

// SendBindCode 发送绑定已有账号的验证码（支持邮箱与手机号）。
func (s *OAuthPendingService) SendBindCode(ctx context.Context, pendingToken, account string) error {
	pending, err := s.store.GetOAuthPending(ctx, strings.TrimSpace(pendingToken))
	if err != nil {
		return errContract.NewBizError("OAUTH_PENDING_EXPIRED", "授权会话已过期，请重新登录")
	}
	acct := strings.TrimSpace(account)
	if acct == "" {
		return errContract.NewBizError("INVALID_ACCOUNT", "请输入手机号或邮箱")
	}

	if !strings.Contains(acct, "@") {
		if cnt, cErr := s.userRepo.WithContext(ctx).CountByPhone(acct); cErr == nil && cnt > 1 {
			return errContract.NewBizError("AMBIGUOUS_PHONE", "系统中存在多个相同手机号的账号，请使用用户名和密码绑定")
		}
		u, err := s.userRepo.WithContext(ctx).GetByPhone(acct)
		if err != nil || u.ID == 0 {
			return UserNotFound()
		}
		if pending.MatchedUserID > 0 && u.ID != pending.MatchedUserID {
			return errContract.NewBizError("ACCOUNT_MISMATCH", "该手机号与当前待绑定账号不匹配，禁止向其他用户手机号发送验证码")
		}
		if s.smsSender == nil {
			return errContract.NewBizError("SMS_NOT_CONFIGURED", "短信验证码通道暂未启用，请使用邮箱验证码或密码验证绑定")
		}
		code, err := generateNumericCode(6)
		if err != nil {
			return err
		}
		if err := s.store.SaveBindCode(ctx, acct, code, 10*time.Minute); err != nil {
			return err
		}
		if err := s.smsSender(ctx, acct, code); err != nil {
			_ = s.store.DeleteBindCode(ctx, acct)
			return err
		}
		return nil
	}

	email := strings.ToLower(acct)
	if cnt, cErr := s.userRepo.WithContext(ctx).CountByEmail(email); cErr == nil && cnt > 1 {
		return errContract.NewBizError("AMBIGUOUS_EMAIL", "系统中存在多个相同邮箱的账号，请使用用户名和密码绑定")
	}
	u, err := s.userRepo.WithContext(ctx).GetByEmail(email)
	if err != nil || u.ID == 0 {
		return UserNotFound()
	}
	if pending.MatchedUserID > 0 && u.ID != pending.MatchedUserID {
		return errContract.NewBizError("ACCOUNT_MISMATCH", "该邮箱与当前待绑定账号不匹配，禁止向其他用户邮箱发送验证码")
	}

	code, err := generateNumericCode(6)
	if err != nil {
		return err
	}
	if err := s.store.SaveBindCode(ctx, email, code, 10*time.Minute); err != nil {
		return err
	}
	if s.mailer != nil {
		subject := "账号绑定验证码"
		body := fmt.Sprintf("您正在绑定第三方登录方式，验证码为：%s，10 分钟内有效。如非本人操作请忽略。", code)
		htmlBody := fmt.Sprintf("<p>您正在绑定第三方登录方式，验证码为：<strong>%s</strong>，10 分钟内有效。</p><p>如非本人操作请忽略。</p>", code)
		if err := s.mailer.Send(ctx, &mailerContract.Message{
			To:      []string{email},
			Subject: subject,
			Body:    body,
			HTML:    htmlBody,
		}); err != nil {
			_ = s.store.DeleteBindCode(ctx, email)
			return EmailSendFailed()
		}
	}
	return nil
}

// BindExistingAccount 验证已有账号（密码或验证码）并将待绑定第三方身份关联到该账号。
func (s *OAuthPendingService) BindExistingAccount(
	ctx context.Context,
	pendingToken, account, method, code, password string,
	rememberMe bool,
) (*LoginResp, error) {
	pending, err := s.store.GetOAuthPending(ctx, strings.TrimSpace(pendingToken))
	if err != nil {
		return nil, errContract.NewBizError("OAUTH_PENDING_EXPIRED", "授权会话已过期，请重新登录")
	}

	user, err := s.findAccountUser(ctx, account)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, UserNotFound()
		}
		return nil, err
	}
	if user == nil || user.ID == 0 {
		return nil, UserNotFound()
	}
	if pending.MatchedUserID > 0 && user.ID != pending.MatchedUserID {
		return nil, errContract.NewBizError("ACCOUNT_MISMATCH", "所选账号与当前授权匹配账号不一致，禁止跨账号绑定")
	}
	if user.Status != model.UserStatusEnabled {
		return nil, ErrLogin
	}

	switch strings.TrimSpace(method) {
	case "password":
		if !utils.BcryptCheck(password, user.Password) {
			return nil, ErrLogin
		}
	case "code":
		accountKey := strings.ToLower(strings.TrimSpace(account))
		stored, gErr := s.store.GetBindCode(ctx, accountKey)
		if gErr != nil || stored != strings.TrimSpace(code) {
			if !strings.Contains(accountKey, "@") {
				return nil, errContract.NewBizError("SMS_CODE_INVALID", "手机验证码错误或已过期")
			}
			return nil, EmailCodeInvalid()
		}
		_ = s.store.DeleteBindCode(ctx, accountKey)
	default:
		return nil, errors.New("不支持的验证方式")
	}

	if err := s.identitySvc.BindIdentity(
		ctx,
		user.ID,
		pending.Provider,
		pending.ProviderUserID,
		pending.Email,
		pending.Nickname,
		"",
		pending.RawJSON,
	); err != nil {
		return nil, err
	}
	_ = s.store.DeleteOAuthPending(ctx, strings.TrimSpace(pendingToken))

	return s.issueLoginResp(ctx, user, rememberMe)
}

// CreateNewAccount 用户明确选择不绑定已有账号时，按第三方信息快速创建新用户并登录。
func (s *OAuthPendingService) CreateNewAccount(ctx context.Context, pendingToken string, rememberMe bool) (*LoginResp, error) {
	tokenKey := strings.TrimSpace(pendingToken)
	s.mu.Lock()
	defer s.mu.Unlock()

	pending, err := s.store.GetOAuthPending(ctx, tokenKey)
	if err != nil {
		return nil, errContract.NewBizError("OAUTH_PENDING_EXPIRED", "授权会话已过期，请重新登录")
	}
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	randomPwd := hex.EncodeToString(buf)

	user, err := s.identitySvc.CreateUserWithIdentity(ctx, pending, randomPwd)
	if err != nil {
		return nil, err
	}
	_ = s.store.DeleteOAuthPending(ctx, tokenKey)
	return s.issueLoginResp(ctx, user, rememberMe)
}

func (s *OAuthPendingService) findAccountUser(ctx context.Context, account string) (*model.User, error) {
	acct := strings.TrimSpace(account)
	repo := s.userRepo.WithContext(ctx)
	if strings.Contains(acct, "@") {
		email := strings.ToLower(acct)
		if cnt, err := repo.CountByEmail(email); err == nil && cnt > 1 {
			return nil, errContract.NewBizError("AMBIGUOUS_EMAIL", "系统中存在多个相同邮箱的账号，请使用用户名和密码绑定")
		}
		u, err := repo.GetByEmail(email)
		return &u, err
	}
	if cnt, err := repo.CountByPhone(acct); err == nil && cnt > 1 {
		return nil, errContract.NewBizError("AMBIGUOUS_PHONE", "系统中存在多个相同手机号的账号，请使用用户名和密码绑定")
	}
	if u, err := repo.GetByPhone(acct); err == nil && u.ID > 0 {
		return &u, nil
	}
	u, err := repo.GetByName(acct)
	return &u, err
}

func (s *OAuthPendingService) issueLoginResp(ctx context.Context, user *model.User, rememberMe bool) (*LoginResp, error) {
	if s.userSvc != nil {
		return s.userSvc.CompleteLogin(ctx, user, rememberMe, &LoginContext{
			IP:        "",
			UserAgent: "",
		}, "")
	}
	if user.TenantID == "" {
		if tid, ok := tenant.ID(ctx); ok {
			user.TenantID = tid
		}
	}
	var token string
	var err error
	if rememberMe {
		token, err = s.jwtSvc.GenerateTokenWithTTL(user, 30*24*time.Hour)
	} else {
		token, err = s.jwtSvc.GenerateToken(user)
	}
	if err != nil {
		return nil, err
	}
	return &LoginResp{
		User:        user,
		AccessToken: token,
		RememberMe:  rememberMe,
	}, nil
}
