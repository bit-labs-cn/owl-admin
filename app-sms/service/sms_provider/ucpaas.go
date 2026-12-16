package sms_provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// UcpaasProvider 253创蓝/用友通信（HTTP JSON API）
type UcpaasProvider struct {
	configJSON string
	httpClient *http.Client
}

type ucpaasConfig struct {
	Account  string `json:"account"`  // 账号
	Password string `json:"password"` // 密码
}

func init() { Register("ucpaas", func() SmsProvider { return &UcpaasProvider{} }) }

func (p *UcpaasProvider) Name() string { return "253创蓝" }
func (p *UcpaasProvider) Code() string { return "ucpaas" }

func (p *UcpaasProvider) Init(configJSON string) error {
	p.configJSON = configJSON
	p.httpClient = &http.Client{Timeout: 30 * time.Second}
	return nil
}

func (p *UcpaasProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	var cfg ucpaasConfig
	if err := json.Unmarshal([]byte(p.configJSON), &cfg); err != nil {
		return nil, fmt.Errorf("ucpaas config parse: %w", err)
	}

	payload := map[string]interface{}{
		"account":  cfg.Account,
		"password": cfg.Password,
		"msg":      req.Content, // 完整短信内容
		"phone":    req.Phone,
	}
	payloadBytes, _ := json.Marshal(payload)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://smssh1.253.com/msg/send/json",
		bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("ucpaas build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ucpaas send: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result struct {
		Code     string `json:"code"`
		MsgID    string `json:"msgId"`
		ErrorMsg string `json:"errorMsg"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("ucpaas parse response: %w, body: %s", err, string(body))
	}
	if result.Code != "0" {
		return nil, fmt.Errorf("ucpaas send failed: [%s] %s", result.Code, result.ErrorMsg)
	}
	return &SendResult{ProviderMsgID: result.MsgID, Cost: 0.036}, nil
}

func (p *UcpaasProvider) QueryStatus(ctx context.Context, providerMsgID string) (string, error) {
	return "unknown", nil
}
