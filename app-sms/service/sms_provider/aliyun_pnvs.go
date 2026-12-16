package sms_provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	dypnsapi "github.com/alibabacloud-go/dypnsapi-20170525/v3/client"
	"github.com/alibabacloud-go/tea/dara"
)

type AliyunPnvsProvider struct {
	client     *dypnsapi.Client
	configJSON string
	signName   string
	schemeName string
}

type aliyunPnvsConfig struct {
	AccessKeyID     string `json:"accessKeyId"`
	AccessKeySecret string `json:"accessKeySecret"`
	SignName        string `json:"signName"`
	SchemeName      string `json:"schemeName"`
}

func init() { Register("aliyun_pnvs", func() SmsProvider { return &AliyunPnvsProvider{} }) }

func (p *AliyunPnvsProvider) Name() string { return "阿里云号码认证" }
func (p *AliyunPnvsProvider) Code() string { return "aliyun_pnvs" }

// MaxRetriesOverride 禁用平台级频控接口的自动重试，避免触发 biz.FREQUENCY。
func (p *AliyunPnvsProvider) MaxRetriesOverride() (int, bool) { return 0, true }

// IsRetryable 频率限制错误不允许在同服务商上立即重试。
func (p *AliyunPnvsProvider) IsRetryable(err error) bool { return !IsFrequencyError(err) }

func (p *AliyunPnvsProvider) Init(configJSON string) error {
	p.configJSON = configJSON
	var cfg aliyunPnvsConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("aliyun_pnvs config parse: %w", err)
	}
	config := &openapi.Config{
		AccessKeyId:     &cfg.AccessKeyID,
		AccessKeySecret: &cfg.AccessKeySecret,
		Endpoint:        func() *string { s := "dypnsapi.aliyuncs.com"; return &s }(),
	}
	client, err := dypnsapi.NewClient(config)
	if err != nil {
		return fmt.Errorf("aliyun_pnvs client init: %w", err)
	}
	p.client = client
	p.signName = strings.TrimSpace(cfg.SignName)
	schemeName := strings.TrimSpace(cfg.SchemeName)
	if schemeName == "" {
		schemeName = defaultPnvsSchemeName
	}
	p.schemeName = schemeName
	return nil
}

func (p *AliyunPnvsProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	sign := strings.TrimSpace(req.SignName)
	if sign == "" {
		sign = p.signName
	}
	if sign == "" {
		return nil, fmt.Errorf("aliyun_pnvs: signName required")
	}
	templateCode := strings.TrimSpace(req.TemplateCode)
	if templateCode == "" {
		return nil, fmt.Errorf("aliyun_pnvs: templateCode required")
	}

	phone := parsePhone(req.Phone)
	templateParam := buildPNVSTemplateParam(req.Variables)
	countryCode := "86"
	returnVerifyCode := false
	intervalSec := pnvsDefaultSendIntervalSec

	sendReq := &dypnsapi.SendSmsVerifyCodeRequest{
		PhoneNumber:      &phone,
		SignName:         &sign,
		TemplateCode:     &templateCode,
		TemplateParam:    &templateParam,
		SchemeName:       &p.schemeName,
		CountryCode:      &countryCode,
		ReturnVerifyCode: &returnVerifyCode,
		Interval:         &intervalSec,
	}
	if validSec := pnvsValidSeconds(req.Variables); validSec > 0 {
		sendReq.ValidTime = &validSec
	}

	runtime := &dara.RuntimeOptions{}
	resp, err := p.client.SendSmsVerifyCodeWithContext(ctx, sendReq, runtime)
	if err != nil {
		return nil, fmt.Errorf("aliyun_pnvs send: %w", err)
	}
	if resp == nil || resp.Body == nil {
		return nil, fmt.Errorf("aliyun_pnvs: empty response body")
	}

	code := ""
	if resp.Body.Code != nil {
		code = *resp.Body.Code
	}
	success := resp.Body.Success != nil && *resp.Body.Success
	if code != "OK" && !success {
		msg := ""
		if resp.Body.Message != nil {
			msg = *resp.Body.Message
		}
		if code == "" {
			code = "FAILED"
		}
		if strings.Contains(strings.ToUpper(code), "FREQUENCY") {
			return nil, FrequencyError("aliyun_pnvs", pnvsDefaultSendIntervalSec)
		}
		return nil, fmt.Errorf("aliyun_pnvs send failed: [%s] %s", code, msg)
	}

	providerMsgID := ""
	if resp.Body.Model != nil && resp.Body.Model.BizId != nil {
		providerMsgID = *resp.Body.Model.BizId
	}
	if providerMsgID == "" && resp.Body.RequestId != nil {
		providerMsgID = *resp.Body.RequestId
	}
	return &SendResult{ProviderMsgID: providerMsgID, Cost: 0.045}, nil
}

func (p *AliyunPnvsProvider) QueryStatus(ctx context.Context, providerMsgID string) (string, error) {
	return "unknown", nil
}
