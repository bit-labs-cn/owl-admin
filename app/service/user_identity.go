package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"gorm.io/gorm"
)

var ErrLastLoginMethod = errors.New("至少保留一种登录方式（本地密码或外部身份）")

type UserIdentityService struct {
	repo     repository.UserIdentityRepositoryInterface
	userRepo repository.UserRepositoryInterface
}

func NewUserIdentityService(
	repo repository.UserIdentityRepositoryInterface,
	userRepo repository.UserRepositoryInterface,
) *UserIdentityService {
	return &UserIdentityService{
		repo:     repo,
		userRepo: userRepo,
	}
}

func (s *UserIdentityService) ListByUserID(ctx context.Context, userID uint) ([]model.UserIdentity, error) {
	return s.repo.WithContext(ctx).ListByUserID(userID)
}

// FindExistingBinding 仅查找已绑定的统一用户（含存量单字段兼容），未绑定时返回 gorm.ErrRecordNotFound，不自动建号。
func (s *UserIdentityService) FindExistingBinding(ctx context.Context, provider, providerUserID string) (*model.User, error) {
	identity, err := s.repo.WithContext(ctx).FindByProvider(provider, providerUserID)
	if err == nil && identity != nil {
		return s.userRepo.WithContext(ctx).FindById(identity.UserID)
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	if existing, err := s.userRepo.WithContext(ctx).GetByNameAndThirdProvider("", provider, providerUserID); err == nil && existing.ID > 0 {
		_ = s.BindIdentity(ctx, existing.ID, provider, providerUserID, existing.Email, existing.Nickname, existing.Avatar, existing.SourceRaw)
		return &existing, nil
	}
	return nil, gorm.ErrRecordNotFound
}

// MatchCandidateUser 按手机号 -> 邮箱 -> 名称优先级检索系统内可能匹配的已有账号。
func (s *UserIdentityService) MatchCandidateUser(ctx context.Context, phone, email, username string) (userID uint, matchedBy, hint string) {
	repo := s.userRepo.WithContext(ctx)
	if p := strings.TrimSpace(phone); p != "" {
		if u, err := repo.GetByPhone(p); err == nil && u.ID > 0 {
			return u.ID, "phone", maskPhone(u.Phone)
		}
	}
	if e := strings.ToLower(strings.TrimSpace(email)); e != "" {
		if u, err := repo.GetByEmail(e); err == nil && u.ID > 0 {
			return u.ID, "email", maskEmail(u.Email)
		}
	}
	if name := strings.TrimSpace(username); name != "" {
		if u, err := repo.GetByName(name); err == nil && u.ID > 0 {
			return u.ID, "username", maskName(u.Username)
		}
	}
	return 0, "", ""
}

// CreateUserWithIdentity 在用户明确选择“不绑定，创建新账号”时，根据第三方信息创建独立用户并绑定身份。
func (s *UserIdentityService) CreateUserWithIdentity(
	ctx context.Context,
	pending *OAuthPendingData,
	randomPwd string,
) (*model.User, error) {
	if existing, err := s.FindExistingBinding(ctx, pending.Provider, pending.ProviderUserID); err == nil && existing != nil {
		return existing, nil
	}

	baseUsername := strings.TrimSpace(pending.Username)
	if baseUsername == "" {
		baseUsername = fmt.Sprintf("%s_%s", pending.Provider, pending.ProviderUserID)
	}
	username := baseUsername
	repo := s.userRepo.WithContext(ctx)
	for i := 1; ; i++ {
		_, nameErr := repo.GetByName(username)
		if nameErr != nil && !repo.Unique(0, username, pending.Provider, pending.ProviderUserID) {
			break
		}
		username = fmt.Sprintf("%s_%d", baseUsername, i)
		if i > 20 {
			username = fmt.Sprintf("%s_%d", baseUsername, time.Now().UnixNano()%100000)
			break
		}
	}

	nickname := strings.TrimSpace(pending.Nickname)
	if nickname == "" {
		nickname = username
	}
	user := &model.User{
		Username: username,
		Nickname: nickname,
		Email:    strings.ToLower(strings.TrimSpace(pending.Email)),
		Phone:    strings.TrimSpace(pending.Phone),
		Status:   model.UserStatusEnabled,
		Source:   pending.Provider,
		SourceID: pending.ProviderUserID,
	}
	user.SetPassword(randomPwd)
	if err := repo.Save(user); err != nil {
		return nil, err
	}
	if err := s.BindIdentity(ctx, user.ID, pending.Provider, pending.ProviderUserID, user.Email, nickname, "", pending.RawJSON); err != nil {
		_ = repo.Delete(user.ID)
		return nil, err
	}
	return user, nil
}

// ResolveOrBindOnLogin 根据第三方身份查找统一用户；未绑定则创建新用户并写入 admin_user_identity（兼容旧测试）。
func (s *UserIdentityService) ResolveOrBindOnLogin(
	ctx context.Context,
	provider, providerUserID, username, nickname, email, avatar, rawJSON, randomPwd string,
) (*model.User, error) {
	if u, err := s.FindExistingBinding(ctx, provider, providerUserID); err == nil && u != nil {
		return u, nil
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return s.CreateUserWithIdentity(ctx, &OAuthPendingData{
		Provider:       provider,
		ProviderUserID: providerUserID,
		Username:       username,
		Nickname:       nickname,
		Email:          email,
		RawJSON:        rawJSON,
	}, randomPwd)
}

func (s *UserIdentityService) BindIdentity(
	ctx context.Context,
	userID uint,
	provider, providerUserID, email, nickname, avatar, rawJSON string,
) error {
	if exist, err := s.repo.WithContext(ctx).FindByProvider(provider, providerUserID); err == nil && exist != nil {
		if exist.UserID != userID {
			return errors.New("该第三方账号已被其他用户绑定")
		}
		exist.Email = email
		exist.Nickname = nickname
		exist.Avatar = avatar
		exist.RawJSON = rawJSON
		return s.repo.WithContext(ctx).Save(exist)
	}
	_ = s.repo.WithContext(ctx).PurgeSoftDeleted(provider, providerUserID, userID)
	return s.repo.WithContext(ctx).Save(&model.UserIdentity{
		UserID:         userID,
		Provider:       provider,
		ProviderUserID: providerUserID,
		Email:          email,
		Nickname:       nickname,
		Avatar:         avatar,
		RawJSON:        rawJSON,
	})
}

func (s *UserIdentityService) UnbindIdentity(ctx context.Context, userID uint, provider string) error {
	user, err := s.userRepo.WithContext(ctx).FindById(userID)
	if err != nil {
		return err
	}
	count, err := s.repo.WithContext(ctx).CountByUserID(userID)
	if err != nil {
		return err
	}
	hasLocalPassword := strings.TrimSpace(user.Password) != "" && user.Source == ""
	if !hasLocalPassword && count <= 1 {
		return ErrLastLoginMethod
	}
	if err := s.repo.WithContext(ctx).DeleteByUserAndProvider(userID, provider); err != nil {
		return err
	}
	if user.Source == provider {
		user.Source = ""
		user.SourceID = ""
		return s.userRepo.WithContext(ctx).Save(user)
	}
	return nil
}

func maskEmail(email string) string {
	parts := strings.SplitN(email, "@", 2)
	if len(parts) != 2 || len(parts[0]) == 0 {
		return email
	}
	name := parts[0]
	if len(name) <= 2 {
		return name[:1] + "***@" + parts[1]
	}
	return name[:2] + "***@" + parts[1]
}

func maskPhone(phone string) string {
	if len(phone) < 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}

func maskName(name string) string {
	r := []rune(name)
	if len(r) <= 2 {
		return string(r[:1]) + "*"
	}
	return string(r[:1]) + "***" + string(r[len(r)-1:])
}
