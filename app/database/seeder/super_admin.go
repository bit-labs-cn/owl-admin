package seeder

import (
	"errors"
	"log"
	"os"
	"strings"

	"bit-labs.cn/owl-admin/app/model"
	"gorm.io/gorm"
)

const (
	defaultSuperAdminUsername = "admin"
	defaultSuperAdminPassword = "123qwe"
)

// InitSuperAdmin 在数据库里初始化唯一的内置超管。
//
// 超管不再是配置里的虚拟账号，而是 admin_user 表里 is_super_admin = true 的真实记录。
// 已经有超管时直接跳过，不覆盖用户名、密码或任何资料，避免重启后把改过的密码重置回去。
// 首次部署可以用环境变量 OWL_SUPER_ADMIN_USERNAME / OWL_SUPER_ADMIN_PASSWORD 指定初始账号。
func InitSuperAdmin(gdb *gorm.DB) {
	var count int64
	if err := gdb.Model(&model.User{}).Where("is_super_admin = ?", true).Count(&count).Error; err != nil {
		log.Printf("内置超管初始化失败，检查超管失败: %v", err)
		return
	}
	if count > 0 {
		return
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
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		log.Printf("内置超管初始化失败，查询用户名失败: %v", err)
		return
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
		return
	}

	log.Printf("已创建内置超管 %s", username)
	if usingDefaultPassword {
		log.Printf("警告：内置超管使用默认密码，请登录后立即修改")
	}
}
