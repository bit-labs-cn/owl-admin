package model

import (
	"bit-labs.cn/owl/provider/db"
)

// Template 短信模板
type Template struct {
	db.BaseModel
	Name           string `gorm:"size:128;not null;comment:模板名称" json:"name"`
	Code           string `gorm:"size:64;not null;uniqueIndex:uk_template_code;comment:模板编码" json:"code"`
	Content        string `gorm:"size:500;not null;comment:模板内容,变量用${var}" json:"content"`
	Variables      string `gorm:"size:500;default:'';comment:变量列表JSON数组" json:"variables"`
	ProviderTplMap string `gorm:"type:text;default:'';comment:各服务商模板ID映射JSON" json:"providerTplMap"`
	Category       string `gorm:"size:32;default:'notification';comment:分类:verification/notification/marketing" json:"category"`
	Status         string `gorm:"size:16;not null;default:'draft';comment:状态:draft/active/disabled" json:"status"`
	ChannelID      *uint  `gorm:"comment:指定通道ID(可选)" json:"channelId,string,omitempty"`
	Remark         string `gorm:"size:255;default:'';comment:备注" json:"remark"`
}

func (Template) TableName() string { return "sms_template" }
