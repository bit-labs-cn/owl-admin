package service

import (
	"context"
	"errors"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	errContract "bit-labs.cn/owl/contract/errors"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func assertBizCode(t *testing.T, err error, want string) {
	t.Helper()
	var bizErr *errContract.BizError
	if !errors.As(err, &bizErr) || bizErr.Code != want {
		t.Fatalf("err = %v; want BizError code %s", err, want)
	}
}

type tenantTestLocker struct{}

func (tenantTestLocker) Lock(string) error { return nil }
func (tenantTestLocker) Unlock()           {}

type tenantTestLockerFactory struct{}

func (tenantTestLockerFactory) New() redis.Locker { return tenantTestLocker{} }

func newTenantServiceTestEnv(t *testing.T) (*TenantService, *gorm.DB) {
	t.Helper()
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
	if err := gdb.AutoMigrate(&model.Tenant{}, &model.TenantUser{}, &model.User{}); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewTenantRepository(gdb)
	svc := NewTenantService(gdb, repo, nil, tenantTestLockerFactory{}, validatorv10.New())
	return svc, gdb
}

func TestTenantServiceLifecycleAndPlatformProtection(t *testing.T) {
	svc, gdb := newTenantServiceTestEnv(t)
	ctx := context.Background()

	platform := &model.Tenant{
		Code:       "default",
		Name:       "默认租户",
		Status:     model.TenantStatusEnabled,
		IsPlatform: true,
	}
	if err := gdb.Create(platform).Error; err != nil {
		t.Fatal(err)
	}

	assertBizCode(t, svc.ChangeStatus(ctx, &TenantStatusReq{Code: platform.Code, Status: model.TenantStatusDisabled}), CodeTenantDefault)
	assertBizCode(t, svc.DeleteTenant(ctx, platform.Code), CodeTenantDefault)

	created, err := svc.CreateTenant(ctx, &CreateTenantReq{
		Code:          "acme",
		Name:          "Acme Lift",
		AdminUsername: "acmeAdmin",
		AdminPassword: "secretPassword123",
	})
	if err != nil {
		t.Fatalf("CreateTenant error = %v", err)
	}
	if created.Code != "acme" || created.Status != model.TenantStatusEnabled {
		t.Fatalf("created tenant = %+v", created)
	}

	var admin model.User
	if err := gdb.Where("username = ?", "acmeAdmin").First(&admin).Error; err != nil {
		t.Fatalf("expected tenant admin user created: %v", err)
	}
	var member model.TenantUser
	if err := gdb.Where("tenant_id = ? AND user_id = ?", created.Code, admin.ID).First(&member).Error; err != nil {
		t.Fatalf("expected tenant_user membership created: %v", err)
	}
	if !member.IsAdmin {
		t.Fatalf("tenant membership IsAdmin = false; want true")
	}

	extraUser := &model.User{Username: "alice", Status: model.UserStatusEnabled, Source: model.UserSourceLocal}
	extraUser.SetPassword("password123")
	if err := gdb.Create(extraUser).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.UpsertMember(ctx, created.Code, &TenantMemberReq{UserID: extraUser.ID, IsAdmin: false, Status: model.TenantStatusEnabled}); err != nil {
		t.Fatalf("UpsertMember error = %v", err)
	}
	count, members, err := svc.ListMembers(ctx, &RetrieveTenantMembersReq{TenantCode: created.Code})
	if err != nil || count != 2 || len(members) != 2 {
		t.Fatalf("ListMembers = (%d, %d, %v); want 2", count, len(members), err)
	}
	if err := svc.RemoveMember(ctx, created.Code, extraUser.ID); err != nil {
		t.Fatalf("RemoveMember error = %v", err)
	}
	count, _, err = svc.ListMembers(ctx, &RetrieveTenantMembersReq{TenantCode: created.Code})
	if err != nil || count != 1 {
		t.Fatalf("ListMembers after remove = (%d, %v); want 1", count, err)
	}

	// 不能取消/停用/移出租户唯一超级管理员
	assertBizCode(t, svc.UpsertMember(ctx, created.Code, &TenantMemberReq{UserID: admin.ID, IsAdmin: false, Status: model.TenantStatusEnabled}), CodeTenantAdminRequired)
	assertBizCode(t, svc.UpsertMember(ctx, created.Code, &TenantMemberReq{UserID: admin.ID, IsAdmin: true, Status: model.TenantStatusDisabled}), CodeTenantAdminRequired)
	assertBizCode(t, svc.RemoveMember(ctx, created.Code, admin.ID), CodeTenantAdminRequired)

	// 指定新超管后，原业务租户超管自动降级，保持每个业务租户一个超级管理员
	if err := svc.SetTenantAdmin(ctx, created.Code, &SetTenantAdminReq{UserID: extraUser.ID}); err != nil {
		t.Fatalf("SetTenantAdmin error = %v", err)
	}
	detailWithAdmin, err := svc.Detail(ctx, created.Code)
	if err != nil || detailWithAdmin.AdminUserID != extraUser.ID || detailWithAdmin.AdminUsername != "alice" || detailWithAdmin.AdminCount != 1 {
		t.Fatalf("Detail admin summary = (%+v, %v); want extraUser(%d)/alice/count=1", detailWithAdmin, err, extraUser.ID)
	}
	if err := svc.RemoveMember(ctx, created.Code, admin.ID); err != nil {
		t.Fatalf("RemoveMember former admin after transfer error = %v", err)
	}

	_, dupErr := svc.CreateTenant(ctx, &CreateTenantReq{
		Code:          "acme",
		Name:          "Duplicate",
		AdminPassword: "secretPassword123",
	})
	assertBizCode(t, dupErr, CodeTenantExists)

	if err := svc.UpdateTenant(ctx, &UpdateTenantReq{
		Code:   created.Code,
		Name:   "Acme Lift Updated",
		Status: model.TenantStatusEnabled,
		Remark: "updated",
	}); err != nil {
		t.Fatalf("UpdateTenant error = %v", err)
	}
	got, err := svc.Detail(ctx, created.Code)
	if err != nil || got.Name != "Acme Lift Updated" || got.Remark != "updated" {
		t.Fatalf("Detail after update = (%+v, %v)", got, err)
	}

	// 内置平台管理员不属于任何租户，不可作为普通租户成员或租户超管写入 admin_tenant_user
	rootAdmin := &model.User{Username: "platform_root", Status: model.UserStatusEnabled, Source: model.UserSourceLocal, IsSuperAdmin: true}
	if err := gdb.Create(rootAdmin).Error; err != nil {
		t.Fatal(err)
	}
	assertBizCode(t, svc.SetTenantAdmin(ctx, created.Code, &SetTenantAdminReq{UserID: rootAdmin.ID}), "SUPER_ADMIN_IMMUTABLE")
	assertBizCode(t, svc.UpsertMember(ctx, created.Code, &TenantMemberReq{UserID: rootAdmin.ID, IsAdmin: true, Status: model.TenantStatusEnabled}), "SUPER_ADMIN_IMMUTABLE")

	if err := svc.ChangeStatus(ctx, &TenantStatusReq{Code: created.Code, Status: model.TenantStatusDisabled}); err != nil {
		t.Fatalf("ChangeStatus error = %v", err)
	}
	if err := svc.DeleteTenant(ctx, created.Code); err != nil {
		t.Fatalf("DeleteTenant error = %v", err)
	}
}

func TestUpsertMemberTransfersTenantAdmin(t *testing.T) {
	svc, gdb := newTenantServiceTestEnv(t)
	ctx := context.Background()

	defaultTenant := &model.Tenant{
		Code:       "default",
		Name:       "默认租户",
		Status:     model.TenantStatusEnabled,
		IsPlatform: true,
	}
	otherTenant := &model.Tenant{
		Code:   "other",
		Name:   "其他租户",
		Status: model.TenantStatusEnabled,
	}
	for _, item := range []*model.Tenant{defaultTenant, otherTenant} {
		if err := gdb.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}

	defaultAdmin := &model.User{Username: "default-admin", Status: model.UserStatusEnabled, Source: model.UserSourceLocal}
	defaultAdmin.SetPassword("123qwe")
	client01 := &model.User{Username: "client01", Status: model.UserStatusEnabled, Source: model.UserSourceLocal}
	client01.SetPassword("123qwe")
	disabledUser := &model.User{Username: "disabled01", Status: model.UserStatusDisabled, Source: model.UserSourceLocal}
	disabledUser.SetPassword("123qwe")
	otherAdmin := &model.User{Username: "other-admin", Status: model.UserStatusEnabled, Source: model.UserSourceLocal}
	otherAdmin.SetPassword("123qwe")
	for _, u := range []*model.User{defaultAdmin, client01, disabledUser, otherAdmin} {
		if err := gdb.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}

	for _, m := range []*model.TenantUser{
		{TenantID: "default", UserID: defaultAdmin.ID, Status: model.TenantStatusEnabled, IsAdmin: true},
		{TenantID: "default", UserID: client01.ID, Status: model.TenantStatusEnabled, IsAdmin: false},
		{TenantID: "default", UserID: disabledUser.ID, Status: model.TenantStatusDisabled, IsAdmin: false},
		{TenantID: "other", UserID: otherAdmin.ID, Status: model.TenantStatusEnabled, IsAdmin: true},
	} {
		if err := gdb.Create(m).Error; err != nil {
			t.Fatal(err)
		}
	}

	// 将成员 client01 设为租户管理员后，原租户管理员 default-admin 应自动取消管理员身份，且不影响其他租户管理员
	if err := svc.UpsertMember(ctx, "default", &TenantMemberReq{
		UserID:  client01.ID,
		IsAdmin: true,
		Status:  model.TenantStatusEnabled,
	}); err != nil {
		t.Fatalf("UpsertMember promote client01 error = %v", err)
	}

	var gotDefaultAdmin, gotClient01, gotOtherAdmin model.TenantUser
	if err := gdb.Where("tenant_id = ? AND user_id = ?", "default", defaultAdmin.ID).First(&gotDefaultAdmin).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Where("tenant_id = ? AND user_id = ?", "default", client01.ID).First(&gotClient01).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Where("tenant_id = ? AND user_id = ?", "other", otherAdmin.ID).First(&gotOtherAdmin).Error; err != nil {
		t.Fatal(err)
	}
	if gotDefaultAdmin.IsAdmin {
		t.Fatalf("default-admin IsAdmin = true; want false after client01 promoted")
	}
	if !gotClient01.IsAdmin || gotClient01.Status != model.TenantStatusEnabled {
		t.Fatalf("client01 membership = %+v; want IsAdmin=true, Status=1", gotClient01)
	}
	if !gotOtherAdmin.IsAdmin {
		t.Fatalf("other-admin IsAdmin = false; want true (must not be cleared across tenants)")
	}

	// 禁用用户或停用状态成员不可设为租户管理员
	assertBizCode(t, svc.UpsertMember(ctx, "default", &TenantMemberReq{
		UserID:  disabledUser.ID,
		IsAdmin: true,
		Status:  model.TenantStatusEnabled,
	}), "TENANT_ADMIN_DISABLED")
	assertBizCode(t, svc.UpsertMember(ctx, "default", &TenantMemberReq{
		UserID:  defaultAdmin.ID,
		IsAdmin: true,
		Status:  model.TenantStatusDisabled,
	}), "TENANT_ADMIN_DISABLED")
}

func TestTenantUpdatePreservesOmittedStatus(t *testing.T) {
	svc, db := newTenantServiceTestEnv(t)
	ctx := context.Background()
	for _, item := range []model.Tenant{
		{Code: "default", Name: "Default", IsPlatform: true, Status: model.TenantStatusEnabled},
		{Code: "inactive", Name: "Inactive", Status: model.TenantStatusDisabled},
	} {
		if err := db.Create(&item).Error; err != nil {
			t.Fatal(err)
		}
		if err := svc.UpdateTenant(ctx, &UpdateTenantReq{Code: item.Code, Name: "Renamed"}); err != nil {
			t.Fatal(err)
		}
		got, err := svc.Detail(ctx, item.Code)
		if err != nil {
			t.Fatal(err)
		}
		if got.Status != item.Status {
			t.Errorf("%s status = %d, want %d", item.Code, got.Status, item.Status)
		}
	}
}

func TestCreateTenantRequiresUsableAdmin(t *testing.T) {
	svc, db := newTenantServiceTestEnv(t)
	user := model.User{Username: "inactive", Status: model.UserStatusDisabled}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	req := CreateTenantReq{Code: "acme", Name: "Acme", AdminPassword: "example123"}
	_, err := svc.CreateTenant(context.Background(), &req)
	assertBizCode(t, err, "TENANT_ADMIN_USERNAME_REQUIRED")
	req.AdminUserID = user.ID
	_, err = svc.CreateTenant(context.Background(), &req)
	assertBizCode(t, err, "TENANT_ADMIN_DISABLED")
	var total int64
	if err := db.Model(&model.Tenant{}).Count(&total).Error; err != nil || total != 0 {
		t.Fatalf("tenant count = %d, %v, want 0", total, err)
	}
}
