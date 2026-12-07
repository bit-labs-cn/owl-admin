package sms_provider

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// HuaweiProvider 华为云短信（REST API，WSSE 签名认证）
type HuaweiProvider struct {
	appKey     string
	appSecret  string
	sendURL    string
	sender     string
	signature  string
	httpClient *http.Client
}

func (p *HuaweiProvider) Name() string { return "华为云" }
func (p *HuaweiProvider) Code() string { return "huawei" }

func (p *HuaweiProvider) Init(configJSON string) error {
	var cfg struct {
		AppKey    string `json:"appKey"`
		AppSecret string `json:"appSecret"`
		SendURL   string `json:"sendUrl"`
		Sender    string `json:"sender"`
		Signature string `json:"signature"`
	}
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return err
	}
	p.appKey = cfg.AppKey
	p.appSecret = cfg.AppSecret
	p.sendURL = cfg.SendURL
	p.sender = cfg.Sender
	p.signature = cfg.Signature
	p.httpClient = &http.Client{Timeout: 10 * time.Second}
	return nil
}

func (p *HuaweiProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	if p.appKey == "" || p.appSecret == "" {
		return nil, fmt.Errorf("huawei: appKey/appSecret not configured")
	}

	start := time.Now()

	formData := url.Values{}
	formData.Set("from", p.sender)
	formData.Set("to", req.Phone)
	formData.Set("templateId", req.TemplateCode)
	if len(req.Variables) > 0 {
		params, _ := json.Marshal(req.Variables)
		formData.Set("templateParas", string(params))
	}
	signature := strings.TrimSpace(req.SignName)
	if signature == "" {
		signature = p.signature
	}
	if signature != "" {
		formData.Set("signature", signature)
	}

	body := formData.Encode()

	timestamp := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	stringToSign := fmt.Sprintf("POST\n%s\n%s\n%s", p.sendURL, "application/x-www-form-urlencoded", timestamp)
	mac := hmac.New(sha256.New, []byte(p.appSecret))
	mac.Write([]byte(stringToSign))
	sign := hex.EncodeToString(mac.Sum(nil))

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.sendURL, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpReq.Header.Set("Authorization", `WSSE realm="SDP",profile="UsernameToken",type="Appkey"`)
	httpReq.Header.Set("X-WSSE", fmt.Sprintf(
		`UsernameToken Username="%s",PasswordDigest="%s",Nonce="0",Created="%s"`,
		p.appKey, sign, timestamp,
	))

	resp, err := p.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("huawei http: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)
	cost := time.Since(start).Seconds()

	var result struct {
		Code     string `json:"code"`
		Desc     string `json:"description"`
		SmsMsgID string `json:"smsMsgId"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("huawei parse: %s", string(respBody))
	}

	if result.Code != "000000" {
		return nil, fmt.Errorf("huawei error [%s]: %s", result.Code, result.Desc)
	}

	return &SendResult{
		ProviderMsgID: result.SmsMsgID,
		Cost:          cost,
	}, nil
}

func (p *HuaweiProvider) QueryStatus(_ context.Context, _ string) (string, error) {
	return "", fmt.Errorf("huawei: QueryStatus not implemented, use webhook callback")
}

func init() {
	Register("huawei", func() SmsProvider { return &HuaweiProvider{} })
}
