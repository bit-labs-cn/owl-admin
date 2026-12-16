package service

import (
	"context"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestUserSwitchTenantAcrossMultipleMemberships(t *testing.T) {
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&model.Tenant{}, &model.TenantUser{}, &model.TenantManager{}, &model.User{}, &model.Role{}, &model.Dept{}, &model.UserGroup{}); err != nil {
		t.Fatal(err)
	}

	t1 := &model.Tenant{Code: "default", Name: "默认租户", Status: model.TenantStatusEnabled, IsPlatform: true}
	t2 := &model.Tenant{Code: "acme", Name: "Acme", Status: model.TenantStatusEnabled}
	t3 := &model.Tenant{Code: "disabled", Name: "Disabled", Status: model.TenantStatusDisabled}
	for _, item := range []*model.Tenant{t1, t2, t3} {
		if err := gdb.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}

	user := &model.User{Username: "alice", Nickname: "Alice", Status: model.UserStatusEnabled, Source: model.UserSourceLocal}
	user.SetPassword("secret123")
	if err := gdb.Create(user).Error; err != nil {
		t.Fatal(err)
	}

	for _, m := range []*model.TenantUser{
		{TenantID: t1.Code, UserID: user.ID, Status: model.TenantStatusEnabled, IsAdmin: false},
		{TenantID: t2.Code, UserID: user.ID, Status: model.TenantStatusEnabled, IsAdmin: true},
		{TenantID: t3.Code, UserID: user.ID, Status: model.TenantStatusEnabled, IsAdmin: false},
	} {
		if err := gdb.Create(m).Error; err != nil {
			t.Fatal(err)
		}
	}

	jwtSvc := jwt.NewJWTService(jwt.JWTOptions{SigningKey: "multi-tenant-test-secret", Expire: 3600})
	svc := &UserService{
		db:       gdb,
		jwtSvc:   jwtSvc,
		userRepo: repository.NewUserRepository(gdb),
		validate: validatorv10.New(),
	}

	ctx := tenant.WithID(context.Background(), t1.Code)
	myTenants, err := svc.GetMyTenants(ctx, user.ID)
	if err != nil {
		t.Fatalf("GetMyTenants error = %v", err)
	}
	if myTenants.CurrentTenantID != t1.Code || len(myTenants.Tenants) != 2 {
		t.Fatalf("GetMyTenants = %+v; want current=%s and 2 active tenants", myTenants, t1.Code)
	}

	switched, err := svc.SwitchTenant(ctx, user.ID, &SwitchTenantReq{TenantID: t2.Code})
	if err != nil {
		t.Fatalf("SwitchTenant to t2 error = %v", err)
	}
	if switched.AccessToken == "" || switched.TenantID != t2.Code || !switched.IsTenantAdmin || switched.IsSuperAdmin {
		t.Fatalf("switched resp = (%+v, tokenLen=%d); want tenant=%s, IsTenantAdmin=true and IsSuperAdmin=false", switched.User, len(switched.AccessToken), t2.Code)
	}
	claims, err := jwtSvc.ParseToken(switched.AccessToken)
	if err != nil || claims.TenantID != t2.Code {
		t.Fatalf("parsed JWT = (%+v, %v); want TenantID=%s", claims, err, t2.Code)
	}

	if _, err := svc.SwitchTenant(ctx, user.ID, &SwitchTenantReq{TenantID: t3.Code}); err == nil {
		t.Fatalf("expected error switching to disabled tenant")
	}

	other := &model.User{Username: "bob", Status: model.UserStatusEnabled, Source: model.UserSourceLocal}
	if err := gdb.Create(other).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SwitchTenant(ctx, other.ID, &SwitchTenantReq{TenantID: t2.Code}); err == nil {
		t.Fatalf("expected error switching to tenant where user is not a member")
	}

	// 内置唯一平台管理员即使未加入业务租户，也能以平台全局态登录（TenantID=""）、查看所有启用租户、自由切换进入并切回平台全局态。
	platformAdmin := &model.User{Username: "root_admin", Status: model.UserStatusEnabled, Source: model.UserSourceLocal, IsSuperAdmin: true}
	if err := gdb.Create(platformAdmin).Error; err != nil {
		t.Fatal(err)
	}
	adminCtx := tenant.WithPlatformAdmin(ctx)
	loginCtx, loginResp, loginDone, err := svc.resolveLoginTenant(context.Background(), platformAdmin, false, nil, "")
	if err != nil || loginDone || loginResp != nil {
		t.Fatalf("platform admin resolveLoginTenant = (%+v, done=%v, err=%v); want direct platform mode entry", loginResp, loginDone, err)
	}
	if _, hasTID := tenant.ID(loginCtx); hasTID || platformAdmin.TenantID != "" || !platformAdmin.IsSuperAdmin {
		t.Fatalf("platform admin after resolveLoginTenant: tenant.ID=%v user.TenantID=%q IsSuperAdmin=%v", hasTID, platformAdmin.TenantID, platformAdmin.IsSuperAdmin)
	}
	allTenants, err := svc.GetMyTenants(adminCtx, platformAdmin.ID)
	if err != nil || !allTenants.IsSuperAdmin || len(allTenants.Tenants) != 2 {
		t.Fatalf("platform admin GetMyTenants = (%+v, %v); want IsSuperAdmin=true and 2 active tenants", allTenants, err)
	}
	adminSwitched, err := svc.SwitchTenant(adminCtx, platformAdmin.ID, &SwitchTenantReq{TenantID: t2.Code})
	if err != nil || adminSwitched.TenantID != t2.Code || !adminSwitched.IsSuperAdmin {
		t.Fatalf("platform admin SwitchTenant to t2 = (%+v, %v); want TenantID=%s IsSuperAdmin=true", adminSwitched, err, t2.Code)
	}
	adminBack, err := svc.SwitchTenant(tenant.WithID(adminCtx, t2.Code), platformAdmin.ID, &SwitchTenantReq{})
	if err != nil || adminBack.TenantID != "" || !adminBack.IsSuperAdmin || adminBack.AccessToken == "" {
		t.Fatalf("platform admin SwitchTenant back to platform mode = (%+v, %v); want TenantID='' IsSuperAdmin=true", adminBack, err)
	}
}

func TestGlobalAuthLookupAndSingleTenantDirectEntry(t *testing.T) {
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&model.Tenant{}, &model.TenantUser{}, &model.TenantManager{}, &model.User{}, &model.Role{}, &model.UserRole{}, &model.Dept{}, &model.UserDept{}, &model.UserGroup{}, &model.UserGroupUser{}); err != nil {
		t.Fatal(err)
	}

	onlyTenant := &model.Tenant{Code: "single", Name: "唯一租户", Status: model.TenantStatusEnabled, IsPlatform: false}
	if err := gdb.Create(onlyTenant).Error; err != nil {
		t.Fatal(err)
	}
	role := &model.Role{Owned: tenant.Owned{TenantID: onlyTenant.Code}, Name: "维保员", Code: "worker", Status: 1}
	if err := gdb.Create(role).Error; err != nil {
		t.Fatal(err)
	}
	user := &model.User{Username: "solo", Nickname: "Solo", Status: model.UserStatusEnabled, Source: model.UserSourceLocal, IsSuperAdmin: false}
	user.SetPassword("secret123")
	if err := gdb.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&model.TenantUser{TenantID: onlyTenant.Code, UserID: user.ID, Status: model.TenantStatusEnabled, IsAdmin: false}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&model.UserRole{Owned: tenant.Owned{TenantID: onlyTenant.Code}, UserID: user.ID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}

	svc := &UserService{
		db:       gdb,
		jwtSvc:   jwt.NewJWTService(jwt.JWTOptions{SigningKey: "single-tenant-secret", Expire: 3600}),
		userRepo: repository.NewUserRepository(gdb),
		validate: validatorv10.New(),
	}

	globalCtx := tenant.WithGlobalUser(context.Background())
	found, err := svc.GetUserByName(globalCtx, "solo")
	if err != nil {
		t.Fatalf("GetUserByName(globalCtx) error = %v", err)
	}
	if len(found.Roles) != 0 {
		t.Fatalf("expected global auth lookup to skip tenant role preloads, got %d roles", len(found.Roles))
	}

	nextCtx, resp, done, err := svc.resolveLoginTenant(globalCtx, found, false, nil, "")
	if err != nil || done || resp != nil {
		t.Fatalf("resolveLoginTenant = (resp=%+v, done=%v, err=%v); want direct entry", resp, done, err)
	}
	tid, ok := tenant.ID(nextCtx)
	if !ok || tid != onlyTenant.Code || found.TenantID != onlyTenant.Code {
		t.Fatalf("resolved tenant = (%q, %v), user.TenantID=%q; want %q", tid, ok, found.TenantID, onlyTenant.Code)
	}
	if found.IsSuperAdmin || found.IsTenantAdmin {
		t.Fatalf("expected non-admin single tenant user to have no admin flags, got super=%v tenant=%v", found.IsSuperAdmin, found.IsTenantAdmin)
	}
	if len(found.Roles) != 1 || found.Roles[0].ID != role.ID {
		t.Fatalf("expected roles reloaded in target tenant ctx, got %+v", found.Roles)
	}
}
