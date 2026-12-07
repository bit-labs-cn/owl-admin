package model

import (
	"time"

	"bit-labs.cn/owl/provider/db"
)

// Message 短信发送记录
type Message struct {
	db.BaseModel
	BatchNo         string     `gorm:"size:64;not null;index:idx_batch_no;comment:批次号" json:"batchNo"`
	Phone           string     `gorm:"size:32;not null;index:idx_phone;comment:手机号" json:"phone"`
	TemplateID      uint       `gorm:"not null;comment:模板ID" json:"templateId,string"`
	TemplateCode    string     `gorm:"size:64;not null;comment:模板编码(快照)" json:"templateCode"`
	TemplateContent string     `gorm:"size:500;not null;comment:模板内容(快照)" json:"templateContent"`
	VariablesJSON   string     `gorm:"type:text;default:'';comment:实际变量JSON" json:"variablesJson"`
	FinalContent    string     `gorm:"size:500;default:'';comment:渲染后内容" json:"finalContent"`
	ProviderID      *uint      `gorm:"comment:实际发送服务商ID" json:"providerId,string,omitempty"`
	ProviderCode    string     `gorm:"size:32;default:'';comment:服务商编码(快照)" json:"providerCode"`
	ProviderMsgID   string     `gorm:"size:128;default:'';comment:服务商消息ID" json:"providerMsgId"`
	Status          string     `gorm:"size:16;not null;default:'pending';index:idx_status;comment:状态" json:"status"`
	ErrorCode       string     `gorm:"size:64;default:'';comment:错误码" json:"errorCode"`
	ErrorMsg        string     `gorm:"size:500;default:'';comment:错误信息" json:"errorMsg"`
	RetryCount      int        `gorm:"not null;default:0;comment:已重试次数" json:"retryCount"`
	ChannelID       *uint      `gorm:"comment:使用的通道ID" json:"channelId,string,omitempty"`
	SendAt          *time.Time `gorm:"comment:计划发送时间(NULL=立即)" json:"sendAt,omitempty"`
	SentAt          *time.Time `gorm:"comment:实际发送时间" json:"sentAt,omitempty"`
	DeliveredAt     *time.Time `gorm:"comment:送达时间" json:"deliveredAt,omitempty"`
	Cost            float64    `gorm:"type:decimal(10,4);default:0;comment:费用(元)" json:"cost"`
	IP              string     `gorm:"size:45;default:'';comment:请求IP" json:"ip"`
}

func (Message) TableName() string { return "sms_message" }
