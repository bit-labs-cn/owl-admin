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

// IhuyiProvider 互亿无线（HTTP API，无需 SDK）
type IhuyiProvider struct {
	configJSON string
	httpClient *http.Client
}

type ihuyiConfig struct {
	APIID  string `json:"apiId"`  // APIID
	APIKey string `json:"apiKey"` // APIKEY
}

func init() { Register("ihuyi", func() SmsProvider { return &IhuyiProvider{} }) }

func (p *IhuyiProvider) Name() string { return "互亿无线" }
func (p *IhuyiProvider) Code() string { return "ihuyi" }

func (p *IhuyiProvider) Init(configJSON string) error {
	p.configJSON = configJSON
	p.httpClient = &http.Client{Timeout: 30 * time.Second}
	return nil
}

func (p *IhuyiProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	var cfg ihuyiConfig
	if err := json.Unmarshal([]byte(p.configJSON), &cfg); err != nil {
		return nil, fmt.Errorf("ihuyi config parse: %w", err)
	}

	// 互亿无线使用完整短信内容
	content := req.Content
	if content == "" {
		return nil, fmt.Errorf("ihuyi: content is required (does not support template-based send)")
	}

	params := url.Values{}
	params.Set("account", cfg.APIID)
	params.Set("password", cfg.APIKey)
	params.Set("mobile", req.Phone)
	params.Set("content", content)
	params.Set("format", "json")

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"http://106.ihuyi.cn/webservice/sms.php",
		strings.NewReader(params.Encode()))
	if err != nil {
		return nil, fmt.Errorf("ihuyi build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ihuyi send: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result struct {
		Code  int    `json:"code"`
		Msg   string `json:"msg"`
		SMSID string `json:"smsid"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("ihuyi parse response: %w, body: %s", err, string(body))
	}
	if result.Code != 2 {
		return nil, fmt.Errorf("ihuyi send failed: [%d] %s", result.Code, result.Msg)
	}
	return &SendResult{ProviderMsgID: result.SMSID, Cost: 0.034}, nil
}

func (p *IhuyiProvider) QueryStatus(ctx context.Context, providerMsgID string) (string, error) {
	return "unknown", nil
}
