package model

// 服务商编码常量
const (
	ProviderCodeAliyun   = "aliyun"
	ProviderCodeTencent  = "tencent"
	ProviderCodeHuawei   = "huawei"
	ProviderCodeTwilio   = "twilio"
	ProviderCodeIhuyi    = "ihuyi"
	ProviderCodeUcpaas   = "ucpaas"
	ProviderCodeCloopen  = "cloopen"
	ProviderCodeMontnets = "montnets"
)

// 通道策略
const (
	ChannelStrategyPriority   = "priority"
	ChannelStrategyRoundRobin = "round_robin"
	ChannelStrategyRandom     = "random"
)

// 模板分类
const (
	TemplateCategoryVerification = "verification"
	TemplateCategoryNotification = "notification"
	TemplateCategoryMarketing    = "marketing"
)

// 模板状态
const (
	TemplateStatusDraft    = "draft"
	TemplateStatusActive   = "active"
	TemplateStatusDisabled = "disabled"
)

// 消息状态
const (
	MessageStatusPending   = "pending"
	MessageStatusSending   = "sending"
	MessageStatusSent      = "sent"
	MessageStatusFailed    = "failed"
	MessageStatusDelivered = "delivered"
	MessageStatusUnknown   = "unknown"
)
