package model

import (
	"bit-labs.cn/owl/provider/db"
)

// Provider 短信服务商配置
type Provider struct {
	db.BaseModel
	Name       string `gorm:"size:64;not null;comment:服务商名称" json:"name"`
	Code       string `gorm:"size:32;not null;uniqueIndex:uk_provider_code;comment:服务商编码" json:"code"`
	ConfigJSON string `gorm:"type:text;not null;comment:配置JSON(敏感字段加密)" json:"-"`
	IsEnabled  bool   `gorm:"not null;default:true;comment:是否启用" json:"isEnabled"`
	Remark     string `gorm:"size:255;default:'';comment:备注" json:"remark"`
}

func (Provider) TableName() string { return "sms_provider" }
