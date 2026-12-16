package sms_provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// MontnetsProvider 漫道科技（HTTP 表单 API）
type MontnetsProvider struct {
	configJSON string
	httpClient *http.Client
}

type montnetsConfig struct {
	UserID   string `json:"userId"`   // 账号
	Password string `json:"password"` // 密码
}

func init() { Register("montnets", func() SmsProvider { return &MontnetsProvider{} }) }

func (p *MontnetsProvider) Name() string { return "漫道科技" }
func (p *MontnetsProvider) Code() string { return "montnets" }

func (p *MontnetsProvider) Init(configJSON string) error {
	p.configJSON = configJSON
	p.httpClient = &http.Client{Timeout: 30 * time.Second}
	return nil
}

func (p *MontnetsProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	var cfg montnetsConfig
	if err := json.Unmarshal([]byte(p.configJSON), &cfg); err != nil {
		return nil, fmt.Errorf("montnets config parse: %w", err)
	}

	content := req.Content
	if content == "" {
		return nil, fmt.Errorf("montnets: content is required")
	}

	params := url.Values{}
	params.Set("userid", cfg.UserID)
	params.Set("pwd", cfg.Password)
	params.Set("mobile", req.Phone)
	params.Set("content", content)
	params.Set("sendtime", "")
	params.Set("action", "send")

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://sdkhttp.eucp.b2m.cn/sdkproxy/sms6_ws.jsp",
		strings.NewReader(params.Encode()))
	if err != nil {
		return nil, fmt.Errorf("montnets build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("montnets send: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	var result struct {
		ReturnCode  string `json:"returncode"`
		Remainpoint string `json:"remainpoint"`
		MessageID   string `json:"messageid"`
		Msg         string `json:"msg"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		// 漫道可能返回 XML，简化处理
		bodyStr := string(body)
		if strings.Contains(bodyStr, "success") || strings.Contains(bodyStr, "returncode>0") {
			return &SendResult{ProviderMsgID: "", Cost: 0.032}, nil
		}
		return nil, fmt.Errorf("montnets parse response: %w, body: %s", err, bodyStr)
	}
	if result.ReturnCode != "0" {
		return nil, fmt.Errorf("montnets send failed: [%s] %s", result.ReturnCode, result.Msg)
	}
	return &SendResult{ProviderMsgID: result.MessageID, Cost: 0.032}, nil
}

func (p *MontnetsProvider) QueryStatus(ctx context.Context, providerMsgID string) (string, error) {
	return "unknown", nil
}
