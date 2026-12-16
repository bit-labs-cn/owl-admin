package seeder

import (
	"context"
	"errors"
	"log"
	"os"
	"strings"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"gorm.io/gorm"
)

const (
	defaultSuperAdminUsername  = "admin"
	defaultSuperAdminPassword  = "123qwe"
	defaultTenantAdminUsername = "default-admin"
	defaultTenantAdminPassword = "123qwe"
)

// InitSuperAdmin 在数据库里初始化唯一的内置超管。
//
// 超管不再是配置里的虚拟账号，而是 admin_user 表里 is_super_admin = true 的真实记录。
// 已经有超管时直接跳过，不覆盖用户名、密码或任何资料，避免重启后把改过的密码重置回去。
// 首次部署可以用环境变量 OWL_SUPER_ADMIN_USERNAME / OWL_SUPER_ADMIN_PASSWORD 指定初始账号。
func InitSuperAdmin(gdb *gorm.DB) error {
	var count int64
	if err := gdb.Model(&model.User{}).Where("is_super_admin = ?", true).Count(&count).Error; err != nil {
		log.Printf("内置超管初始化失败，检查超管失败: %v", err)
		return err
	}
	if count > 0 {
		return nil
	}

	username := strings.TrimSpace(os.Getenv("OWL_SUPER_ADMIN_USERNAME"))
	if username == "" {
		username = defaultSuperAdminUsername
	}
	password := os.Getenv("OWL_SUPER_ADMIN_PASSWORD")
	usingDefaultPassword := password == ""
	if usingDefaultPassword {
		password = defaultSuperAdminPassword
	}

	var existing model.User
	err := gdb.Where("username = ?", username).First(&existing).Error
	if err == nil {
		log.Printf("内置超管未创建：用户名 %s 已被普通用户占用，请用 OWL_SUPER_ADMIN_USERNAME 指定其他用户名", username)
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		log.Printf("内置超管初始化失败，查询用户名失败: %v", err)
		return err
	}

	admin := model.User{
		Username:     username,
		Nickname:     "超级管理员",
		Status:       model.UserStatusEnabled,
		Sex:          model.UserSexUnknown,
		Source:       model.UserSourceLocal,
		IsSuperAdmin: true,
	}
	admin.SetPassword(password)
	if err := gdb.Create(&admin).Error; err != nil {
		log.Printf("内置超管初始化失败，创建账号失败: %v", err)
		return err
	}

	log.Printf("已创建内置超管 %s", username)
	if usingDefaultPassword {
		log.Printf("警告：内置超管使用默认密码，请登录后立即修改")
	}
	return nil
}

// InitDefaultTenantAdmin 为默认平台租户幂等初始化租户超级管理员（default-admin / 123qwe）。
// 若目标租户已存在任意启用的租户超级管理员（含后续更换），则直接跳过，不覆盖也不重复分配。
func InitDefaultTenantAdmin(gdb *gorm.DB, tenantCode string) error {
	tenantCode = strings.TrimSpace(tenantCode)
	if gdb == nil || tenantCode == "" {
		return nil
	}
	var ctx context.Context
	if gdb.Statement != nil && gdb.Statement.Context != nil {
		ctx = gdb.Statement.Context
	} else {
		ctx = context.Background()
	}
	tenantCtx := tenant.WithID(ctx, tenantCode)
	globalCtx := tenant.WithGlobalUser(tenantCtx)

	var adminCount int64
	if err := gdb.WithContext(tenantCtx).Model(&model.TenantUser{}).
		Where("tenant_id = ? AND is_admin = ? AND status = ?", tenantCode, true, model.TenantStatusEnabled).
		Count(&adminCount).Error; err != nil {
		log.Printf("默认租户管理员初始化失败，检查成员失败: %v", err)
		return err
	}
	if adminCount > 0 {
		return nil
	}

	if err := gdb.Transaction(func(tx *gorm.DB) error {
		var user model.User
		err := tx.WithContext(globalCtx).
			Where("username = ? AND source = ?", defaultTenantAdminUsername, model.UserSourceLocal).
			First(&user).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			user = model.User{
				Username: defaultTenantAdminUsername,
				Nickname: "默认租户管理员",
				Status:   model.UserStatusEnabled,
				Sex:      model.UserSexUnknown,
				Source:   model.UserSourceLocal,
			}
			user.SetPassword(defaultTenantAdminPassword)
			if err := tx.WithContext(globalCtx).Omit("Roles", "Groups", "Depts", "Menus").Create(&user).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else if user.IsSuperAdmin {
			return errors.New("default-admin 与内置平台管理员冲突")
		}

		var existing model.TenantUser
		memberErr := tx.WithContext(tenantCtx).Unscoped().
			Where("user_id = ?", user.ID).
			First(&existing).Error
		if errors.Is(memberErr, gorm.ErrRecordNotFound) {
			return tx.WithContext(tenantCtx).Create(&model.TenantUser{
				UserID:  user.ID,
				Status:  model.TenantStatusEnabled,
				IsAdmin: true,
			}).Error
		}
		if memberErr != nil {
			return memberErr
		}
		return tx.WithContext(tenantCtx).Unscoped().Model(&model.TenantUser{}).
			Where("id = ?", existing.ID).
			Updates(map[string]any{
				"deleted_at": nil,
				"status":     model.TenantStatusEnabled,
				"is_admin":   true,
			}).Error
	}); err != nil {
		log.Printf("默认租户管理员初始化失败: %v", err)
		return err
	}
	log.Printf("已为默认租户(%s)绑定租户管理员 %s", tenantCode, defaultTenantAdminUsername)
	return nil
}
