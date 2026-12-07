package model

import (
	"bit-labs.cn/owl/provider/db"
)

// Channel 通道策略
type Channel struct {
	db.BaseModel
	Name          string `gorm:"size:64;not null;comment:通道名称" json:"name"`
	Strategy      string `gorm:"size:32;not null;default:'priority';comment:策略:priority/round_robin/random" json:"strategy"`
	ProviderIDs   string `gorm:"size:255;not null;comment:服务商ID列表(逗号分隔,按优先级)" json:"providerIds"`
	RetryCount    int    `gorm:"not null;default:3;comment:最大重试次数" json:"retryCount"`
	RetryInterval int    `gorm:"not null;default:5;comment:重试间隔(秒)" json:"retryInterval"`
	IsEnabled     bool   `gorm:"not null;default:true;comment:是否启用" json:"isEnabled"`
	Remark        string `gorm:"size:255;default:'';comment:备注" json:"remark"`
}

func (Channel) TableName() string { return "sms_channel" }
