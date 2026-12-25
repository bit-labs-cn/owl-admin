package service

import (
	"context"
	"testing"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl/contract/event"
	"github.com/alicebob/miniredis/v2"
	"github.com/go-playground/validator/v10"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type mfaTestBus struct{ event.EventBus }

func (mfaTestBus) PublishTx(context.Context, *gorm.DB, *event.Event) error { return nil }

func TestMFALoginLifecycle(t *testing.T) {
	f := newScopeFixture(t)
	cache := miniredis.RunT(t)
	rc := redis.NewClient(&redis.Options{Addr: cache.Addr()})
	t.Cleanup(func() { _ = rc.Close() })
	svc := &UserService{
		db:          f.db,
		userRepo:    repository.NewUserRepository(f.db),
		redisClient: rc,
		validate:    validator.New(),
		eventBus:    mfaTestBus{},
		jwtSvc:      jwt.NewJWTService(jwt.JWTOptions{SigningKey: "local-test-only-signing-key-32-bytes", Expire: 3600}),
	}
	ctx := t.Context()
	id := f.dev1.ID
	if err := f.db.Model(&model.User{}).Where("id = ?", id).Update("is_super_admin", true).Error; err != nil {
		t.Fatal(err)
	}
	load := func() *model.User {
		t.Helper()
		u, err := svc.userRepo.WithContext(ctx).FindById(id)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	enroll, err := svc.BeginMFA(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if enroll.QRCode == "" || enroll.OTPAuthURL == "" || mfaOn(load()) {
		t.Fatal("invalid enrollment")
	}
	if _, err := svc.ConfirmMFA(ctx, id, "invalid"); err == nil {
		t.Fatal("expected invalid enrollment code")
	}
	code, err := totpCode(enroll.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.ConfirmMFA(ctx, id, code)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.RecoveryCodes) != 2 || !mfaOn(load()) {
		t.Fatal("MFA enrollment failed")
	}
	challenge := func() *VerifyMFAReq {
		t.Helper()
		login, err := svc.CompleteLogin(ctx, load(), true, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if !login.MFARequired || login.MFATicket == "" || login.AccessToken != "" {
			t.Fatal("expected MFA challenge only")
		}
		return &VerifyMFAReq{Ticket: login.MFATicket, Code: code}
	}
	verify := func(req *VerifyMFAReq) {
		t.Helper()
		login, err := svc.VerifyMFA(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		if login.AccessToken == "" || login.ID != id || !login.RememberMe {
			t.Fatal("expected authenticated session")
		}
	}
	// 首次关联 Owl 身份也必须完成本地双因素验证。
	if err := f.db.AutoMigrate(&model.UserIdentity{}); err != nil {
		t.Fatal(err)
	}
	account := load()
	account.Email = "lift-test@example.invalid"
	account.SetPassword("LocalTest-Only123!")
	if err := svc.userRepo.WithContext(ctx).Save(account); err != nil {
		t.Fatal(err)
	}
	identities := NewUserIdentityService(repository.NewUserIdentityRepository(f.db), svc.userRepo)
	pending := NewOAuthPendingService(NewMemoryOAuthStore(), identities, svc.userRepo, svc.jwtSvc, nil)
	pending.SetUserService(svc)
	token, err := pending.CreatePending(ctx, "owl", "统一身份认证", "lift-test", "lift-test", "测试员", account.Email, "", "{}")
	if err != nil {
		t.Fatal(err)
	}
	bound, err := pending.BindExistingAccount(ctx, token, account.Email, "password", "", "LocalTest-Only123!", true)
	if err != nil {
		t.Fatal(err)
	}
	if !bound.MFARequired || bound.MFATicket == "" || bound.AccessToken != "" {
		t.Fatal("expected MFA challenge after linking Owl account")
	}
	req := &VerifyMFAReq{Ticket: bound.MFATicket}
	req.Code = "invalid"
	if _, err := svc.VerifyMFA(ctx, req); err == nil {
		t.Fatal("invalid code accepted")
	}
	req.Code = code
	verify(req)
	if _, err := svc.VerifyMFA(ctx, req); err == nil {
		t.Fatal("ticket reused")
	}
	req = challenge()
	req.Code = result.RecoveryCodes[0]
	verify(req)
	req = challenge()
	req.Code = result.RecoveryCodes[0]
	if _, err := svc.VerifyMFA(ctx, req); err == nil {
		t.Fatal("recovery code reused")
	}
	cache.FastForward(mfaTicketTTL + time.Second)
	req.Code = code
	if _, err := svc.VerifyMFA(ctx, req); err == nil {
		t.Fatal("expired ticket accepted")
	}
	if err := svc.DisableMFA(ctx, id, result.RecoveryCodes[1]); err != nil {
		t.Fatal(err)
	}
	u := load()
	if mfaOn(u) || u.MFASecret != "" || u.MFARecoveryCodes != "" {
		t.Fatal("MFA data retained")
	}
	login, err := svc.CompleteLogin(ctx, u, false, nil, "")
	if err != nil || login.AccessToken == "" || login.MFARequired {
		t.Fatalf("login after disable: %v", err)
	}
}
