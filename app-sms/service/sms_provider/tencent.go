package sms_provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	sms "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/sms/v20210111"
)

type TencentProvider struct {
	client     *sms.Client
	configJSON string
	signName   string
}

type tencentConfig struct {
	SecretID  string `json:"secretId"`
	SecretKey string `json:"secretKey"`
	SdkAppID  string `json:"sdkAppId"`
	Region    string `json:"region"`
	SignName  string `json:"signName"`
}

func init() { Register("tencent", func() SmsProvider { return &TencentProvider{} }) }

func (p *TencentProvider) Name() string { return "腾讯云短信" }
func (p *TencentProvider) Code() string { return "tencent" }

func (p *TencentProvider) Init(configJSON string) error {
	p.configJSON = configJSON
	var cfg tencentConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("tencent config parse: %w", err)
	}
	if cfg.Region == "" {
		cfg.Region = "ap-guangzhou"
	}
	credential := common.NewCredential(cfg.SecretID, cfg.SecretKey)
	cpf := profile.NewClientProfile()
	client, err := sms.NewClient(credential, cfg.Region, cpf)
	if err != nil {
		return fmt.Errorf("tencent client init: %w", err)
	}
	p.client = client
	p.signName = strings.TrimSpace(cfg.SignName)
	return nil
}

func (p *TencentProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	var cfg tencentConfig
	_ = json.Unmarshal([]byte(p.configJSON), &cfg)

	sendReq := sms.NewSendSmsRequest()
	sendReq.SmsSdkAppId = &cfg.SdkAppID
	sign := strings.TrimSpace(req.SignName)
	if sign == "" {
		sign = p.signName
	}
	sendReq.SignName = &sign
	sendReq.TemplateId = &req.TemplateCode

	// 模板参数
	tparams := make([]*string, 0, len(req.Variables))
	for _, v := range req.Variables {
		vv := v
		tparams = append(tparams, &vv)
	}
	sendReq.TemplateParamSet = tparams

	// 手机号
	phones := []*string{&req.Phone}
	sendReq.PhoneNumberSet = phones

	resp, err := p.client.SendSms(sendReq)
	if err != nil {
		return nil, fmt.Errorf("tencent send: %w", err)
	}
	if resp.Response == nil || len(resp.Response.SendStatusSet) == 0 {
		return nil, fmt.Errorf("tencent: empty response")
	}
	status := resp.Response.SendStatusSet[0]
	if status.Code == nil || *status.Code != "Ok" {
		errMsg := ""
		errCode := ""
		if status.Code != nil {
			errCode = *status.Code
		}
		if status.Message != nil {
			errMsg = *status.Message
		}
		return nil, fmt.Errorf("tencent send failed: [%s] %s", errCode, errMsg)
	}
	providerMsgID := ""
	if status.SerialNo != nil {
		providerMsgID = *status.SerialNo
	}
	return &SendResult{ProviderMsgID: providerMsgID, Cost: 0.040}, nil
}

func (p *TencentProvider) QueryStatus(ctx context.Context, providerMsgID string) (string, error) {
	return "unknown", nil
}
