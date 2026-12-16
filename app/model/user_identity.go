package model

import (
	"bit-labs.cn/owl/provider/db"
)

// UserIdentity 统一账号的外部身份绑定表，支持一个用户绑定多种登录方式（GitHub/Gitee/Google 等）。
type UserIdentity struct {
	db.BaseModel
	UserID         uint   `gorm:"column:user_id;not null;uniqueIndex:uniq_user_provider,priority:1;index;comment:关联用户ID" json:"user_id"`
	Provider       string `gorm:"column:provider;type:varchar(64);not null;uniqueIndex:uniq_user_provider,priority:2;uniqueIndex:uniq_provider_uid,priority:1;comment:身份提供方" json:"provider"`
	ProviderUserID string `gorm:"column:provider_user_id;type:varchar(256);not null;uniqueIndex:uniq_provider_uid,priority:2;comment:提供方唯一用户ID" json:"provider_user_id"`
	Email          string `gorm:"column:email;type:varchar(256);comment:第三方邮箱" json:"email"`
	Nickname       string `gorm:"column:nickname;type:varchar(128);comment:第三方昵称" json:"nickname"`
	Avatar         string `gorm:"column:avatar;type:varchar(512);comment:第三方头像" json:"avatar"`
	RawJSON        string `gorm:"column:raw_json;type:text;comment:原始资料" json:"-"`
}

func (UserIdentity) TableName() string {
	return "admin_user_identity"
}
