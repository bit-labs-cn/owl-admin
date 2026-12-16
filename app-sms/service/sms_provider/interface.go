package sms_provider

import "context"

// SendRequest 统一发送请求
type SendRequest struct {
	Phone        string            `json:"phone"`        // 手机号（含国际区号）
	SignName     string            `json:"signName"`     // 签名
	TemplateCode string            `json:"templateCode"` // 服务商侧模板 ID
	Variables    map[string]string `json:"variables"`    // 模板变量
	Content      string            `json:"content"`      // 完整短信内容（部分服务商支持）
}

// SendResult 统一发送结果
type SendResult struct {
	ProviderMsgID string  `json:"providerMsgId"` // 服务商消息 ID
	Cost          float64 `json:"cost"`          // 费用估算
}

// SmsProvider 短信服务商统一接口
type SmsProvider interface {
	// Name 服务商名称
	Name() string
	// Code 服务商编码
	Code() string
	// Init 初始化（传入配置 JSON）
	Init(configJSON string) error
	// Send 发送短信
	Send(ctx context.Context, req *SendRequest) (*SendResult, error)
	// QueryStatus 查询消息状态（可选，部分服务商支持）
	QueryStatus(ctx context.Context, providerMsgID string) (status string, err error)
}

// RetryPolicy 描述短信服务商的重试策略；未实现时沿用通道默认配置。
type RetryPolicy interface {
	// MaxRetriesOverride 返回允许的最大重试次数；第二个返回值为 false 时沿用通道配置。
	MaxRetriesOverride() (int, bool)
	// IsRetryable 判断发送错误是否允许继续重试；返回 false 时立即停止当前服务商重试。
	IsRetryable(err error) bool
}
