package sms_provider

import (
	"fmt"
	"strings"
)

const pnvsDefaultSendIntervalSec int64 = 60

// IsFrequencyError 判断是否为服务商侧发送频率限制错误。
func IsFrequencyError(err error) bool {
	if err == nil {
		return false
	}
	upper := strings.ToUpper(err.Error())
	return strings.Contains(upper, "FREQUENCY") ||
		strings.Contains(err.Error(), "频率") ||
		strings.Contains(upper, "TOO_OFTEN")
}

// FrequencyError 构造统一的频率限制错误。
func FrequencyError(providerCode string, intervalSec int64) error {
	if intervalSec <= 0 {
		intervalSec = pnvsDefaultSendIntervalSec
	}
	return fmt.Errorf("%s send failed: [FREQUENCY] 发送过于频繁，请 %d 秒后再试", providerCode, intervalSec)
}

// ResolveMaxAttempts 根据服务商策略与通道重试次数计算允许的最大重试次数。
func ResolveMaxAttempts(p SmsProvider, channelRetryCount int) int {
	if policy, ok := p.(RetryPolicy); ok {
		if override, use := policy.MaxRetriesOverride(); use {
			if override < 0 {
				return 0
			}
			return override
		}
	}
	if channelRetryCount < 0 {
		return 0
	}
	return channelRetryCount
}

// ShouldRetrySend 判断本次发送失败后是否允许在当前服务商上重试。
func ShouldRetrySend(p SmsProvider, err error) bool {
	if policy, ok := p.(RetryPolicy); ok {
		return policy.IsRetryable(err)
	}
	return !IsFrequencyError(err)
}
