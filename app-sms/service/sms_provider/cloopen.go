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

// CloopenProvider 容联云通讯（HTTP REST API）
type CloopenProvider struct {
	configJSON string
	httpClient *http.Client
}

type cloopenConfig struct {
	AccountSID string `json:"accountSid"`
	AuthToken  string `json:"authToken"`
	AppID      string `json:"appId"`
}

func init() { Register("cloopen", func() SmsProvider { return &CloopenProvider{} }) }

func (p *CloopenProvider) Name() string { return "容联云通讯" }
func (p *CloopenProvider) Code() string { return "cloopen" }

func (p *CloopenProvider) Init(configJSON string) error {
	p.configJSON = configJSON
	p.httpClient = &http.Client{Timeout: 30 * time.Second}
	return nil
}

func (p *CloopenProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	var cfg cloopenConfig
	if err := json.Unmarshal([]byte(p.configJSON), &cfg); err != nil {
		return nil, fmt.Errorf("cloopen config parse: %w", err)
	}

	// 构建模板参数 JSON 字符串
	tplParams := make([]string, 0, len(req.Variables))
	for _, v := range req.Variables {
		tplParams = append(tplParams, v)
	}
	tplParamsJSON, _ := json.Marshal(tplParams)

	payload := map[string]interface{}{
		"to":            req.Phone,
		"templateId":    req.TemplateCode,
		"appId":         cfg.AppID,
		"datas":         string(tplParamsJSON),
	}
	payloadBytes, _ := json.Marshal(payload)

	apiURL := fmt.Sprintf("https://app.cloopen.com:8883/2013-12-26/Applications/%s/SMS/TemplateSMS", cfg.AppID)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(payloadBytes))
	if err != nil {
		return nil, fmt.Errorf("cloopen build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.SetBasicAuth(cfg.AccountSID, cfg.AuthToken)

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("cloopen send: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result struct {
		StatusCode string `json:"statusCode"`
		StatusMsg  string `json:"statusMsg"`
		SMSMessageSid string `json:"SMSMessageSid"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("cloopen parse response: %w, body: %s", err, string(body))
	}
	if result.StatusCode != "000000" {
		return nil, fmt.Errorf("cloopen send failed: [%s] %s", result.StatusCode, result.StatusMsg)
	}
	return &SendResult{ProviderMsgID: result.SMSMessageSid, Cost: 0.040}, nil
}

func (p *CloopenProvider) QueryStatus(ctx context.Context, providerMsgID string) (string, error) {
	return "unknown", nil
}
