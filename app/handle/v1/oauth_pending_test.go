package v1

import (
	"context"
	"testing"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupPendingTestEnv(t *testing.T) (*gorm.DB, service.OAuthStore, *service.OAuthPendingService, *service.UserIdentityService, *model.User) {
	t.Helper()
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatalf("init snowflake: %v", err)
	}
	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := tx.AutoMigrate(&model.User{}, &model.UserIdentity{}, &model.Tenant{}, &model.TenantUser{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	existing := &model.User{
		Username: "bob",
		Nickname: "Bob",
		Email:    "bob@bit-labs.cn",
		Phone:    "13800138001",
		Status:   model.UserStatusEnabled,
	}
	existing.SetPassword("Secret123!")
	if err := tx.Create(existing).Error; err != nil {
		t.Fatalf("create existing user: %v", err)
	}

	userRepo := repository.NewUserRepository(tx)
	idRepo := repository.NewUserIdentityRepository(tx)
	idSvc := service.NewUserIdentityService(idRepo, userRepo)
	store := service.NewMemoryOAuthStore()
	jwtSvc := jwt.NewJWTService(jwt.JWTOptions{
		SigningKey: "test-signing-key-32-bytes-minimum!",
		Expire:     3600,
	})
	pendingSvc := service.NewOAuthPendingService(store, idSvc, userRepo, jwtSvc, nil)
	return tx, store, pendingSvc, idSvc, existing
}

func TestOAuthPending_MatchAndBindByPasswordAndCode(t *testing.T) {
	tx, store, pendingSvc, idSvc, existing := setupPendingTestEnv(t)
	ctx := tenant.WithID(context.Background(), "default")

	// 1. 第三方邮箱命中已有用户，CreatePending 不应自动建号
	pt, err := pendingSvc.CreatePending(ctx, "github", "GitHub", "gh-999", "bob_gh", "Bob GH", "bob@bit-labs.cn", "", "{}")
	if err != nil {
		t.Fatalf("CreatePending: %v", err)
	}
	var userCount int64
	tx.Model(&model.User{}).Count(&userCount)
	if userCount != 1 {
		t.Fatalf("expected 1 user (must not auto-create), got %d", userCount)
	}

	view, err := pendingSvc.GetPendingView(ctx, pt)
	if err != nil {
		t.Fatalf("GetPendingView: %v", err)
	}
	if view.MatchedBy != "email" || view.PrefillAccount != "bob@bit-labs.cn" {
		t.Fatalf("unexpected match view: %+v", view)
	}

	// 2. 错误密码必须被拒绝
	if _, err := pendingSvc.BindExistingAccount(ctx, pt, "bob@bit-labs.cn", "password", "", "WrongPwd", false); err == nil {
		t.Fatal("expected wrong password to fail")
	}

	// 3. 错误验证码必须被拒绝
	if err := store.SaveBindCode(ctx, "bob@bit-labs.cn", "123456", 5*time.Minute); err != nil {
		t.Fatalf("SaveBindCode: %v", err)
	}
	if _, err := pendingSvc.BindExistingAccount(ctx, pt, "bob@bit-labs.cn", "code", "000000", "", false); err == nil {
		t.Fatal("expected wrong code to fail")
	}

	// 4. 正确验证码绑定成功，且关联到已有用户
	loginResp, err := pendingSvc.BindExistingAccount(ctx, pt, "bob@bit-labs.cn", "code", "123456", "", true)
	if err != nil {
		t.Fatalf("BindExistingAccount by code: %v", err)
	}
	if loginResp.ID != existing.ID || loginResp.AccessToken == "" {
		t.Fatalf("unexpected loginResp: %+v", loginResp)
	}
	identities, err := idSvc.ListByUserID(ctx, existing.ID)
	if err != nil || len(identities) != 1 || identities[0].Provider != "github" {
		t.Fatalf("expected github identity bound to existing user, got %+v err=%v", identities, err)
	}

	// 5. pending_token 消费后不可重放
	if _, err := pendingSvc.GetPendingView(ctx, pt); err == nil {
		t.Fatal("expected consumed pending_token to be invalid")
	}
}

func TestOAuthPending_CreateNewAccount(t *testing.T) {
	tx, _, pendingSvc, idSvc, existing := setupPendingTestEnv(t)
	ctx := tenant.WithID(context.Background(), "default")

	pt, err := pendingSvc.CreatePending(ctx, "google", "Google", "gg-888", "new_user", "New User", "new@bit-labs.cn", "", "{}")
	if err != nil {
		t.Fatalf("CreatePending: %v", err)
	}
	loginResp, err := pendingSvc.CreateNewAccount(ctx, pt, false)
	if err != nil {
		t.Fatalf("CreateNewAccount: %v", err)
	}
	if loginResp.ID == 0 || loginResp.ID == existing.ID || loginResp.AccessToken == "" {
		t.Fatalf("expected distinct new user created, got %+v", loginResp)
	}
	var userCount int64
	tx.Model(&model.User{}).Count(&userCount)
	if userCount != 2 {
		t.Fatalf("expected 2 users total, got %d", userCount)
	}
	identities, err := idSvc.ListByUserID(ctx, loginResp.ID)
	if err != nil || len(identities) != 1 || identities[0].Provider != "google" {
		t.Fatalf("expected google identity bound to new user, got %+v err=%v", identities, err)
	}
}
