package seeder

import (
	"context"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInitDefaultTenantAdminIdempotent(t *testing.T) {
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
	if err := gdb.Create(&model.Tenant{
		Code:       "default",
		Name:       "默认租户",
		Status:     model.TenantStatusEnabled,
		IsPlatform: true,
	}).Error; err != nil {
		t.Fatal(err)
	}

	db := gdb.WithContext(tenant.WithID(context.Background(), "default"))
	InitDefaultTenantAdmin(db, "default")

	var adminUser model.User
	if err := gdb.Where("username = ?", "default-admin").First(&adminUser).Error; err != nil {
		t.Fatalf("expected default-admin created, err=%v", err)
	}
	if adminUser.IsSuperAdmin {
		t.Fatal("default-admin must not be platform super admin")
	}
	if !utils.BcryptCheck("123qwe", adminUser.Password) {
		t.Fatal("default-admin password mismatch; want 123qwe")
	}

	var member model.TenantUser
	if err := gdb.Where("tenant_id = ? AND user_id = ?", "default", adminUser.ID).First(&member).Error; err != nil {
		t.Fatalf("expected TenantUser binding, err=%v", err)
	}
	if !member.IsAdmin || member.Status != model.TenantStatusEnabled {
		t.Fatalf("unexpected member flags: %+v", member)
	}

	// 幂等重跑不重复创建用户或成员记录
	InitDefaultTenantAdmin(db, "default")
	var memberCount int64
	if err := gdb.Model(&model.TenantUser{}).Where("tenant_id = ?", "default").Count(&memberCount).Error; err != nil || memberCount != 1 {
		t.Fatalf("member count after re-run = (%d, %v); want 1", memberCount, err)
	}

	// 更换其他租户超管后，重启不会强行覆盖回 default-admin
	other := model.User{Username: "custom-default-admin", Status: model.UserStatusEnabled, Source: model.UserSourceLocal}
	other.SetPassword("123qwe")
	if err := gdb.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Where("user_id = ?", adminUser.ID).Delete(&model.TenantUser{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&model.TenantUser{TenantID: "default", UserID: other.ID, Status: model.TenantStatusEnabled, IsAdmin: true}).Error; err != nil {
		t.Fatal(err)
	}
	InitDefaultTenantAdmin(db, "default")
	var defaultAdminMemberCount int64
	if err := gdb.Model(&model.TenantUser{}).Where("tenant_id = ? AND user_id = ? AND deleted_at IS NULL", "default", adminUser.ID).Count(&defaultAdminMemberCount).Error; err != nil || defaultAdminMemberCount != 0 {
		t.Fatalf("expected custom admin preserved without restoring default-admin, got count=%d err=%v", defaultAdminMemberCount, err)
	}
}
