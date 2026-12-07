package sms_provider

import (
	"fmt"
	"sort"
	"sync"
)

var (
	mu       sync.RWMutex
	registry = map[string]func() SmsProvider{}
)

// Register 注册服务商工厂
func Register(code string, factory func() SmsProvider) {
	mu.Lock()
	defer mu.Unlock()
	registry[code] = factory
}

// Get 获取服务商实例
func Get(code string) (SmsProvider, error) {
	mu.RLock()
	defer mu.RUnlock()
	f, ok := registry[code]
	if !ok {
		return nil, fmt.Errorf("sms provider %q not registered", code)
	}
	return f(), nil
}

// All 返回所有已注册的服务商编码
func All() []string {
	mu.RLock()
	defer mu.RUnlock()
	codes := make([]string, 0, len(registry))
	for k := range registry {
		codes = append(codes, k)
	}
	sort.Strings(codes)
	return codes
}
