package sms_provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	alibabacloud "github.com/alibabacloud-go/dysmsapi-20170525/v4/client"
	util "github.com/alibabacloud-go/tea-utils/v2/service"
)

type AliyunProvider struct {
	client     *alibabacloud.Client
	configJSON string
	signName   string
}

type aliyunConfig struct {
	AccessKeyID     string `json:"accessKeyId"`
	AccessKeySecret string `json:"accessKeySecret"`
	SignName        string `json:"signName"`
}

func init() { Register("aliyun", func() SmsProvider { return &AliyunProvider{} }) }

func (p *AliyunProvider) Name() string { return "阿里云短信" }
func (p *AliyunProvider) Code() string { return "aliyun" }

func (p *AliyunProvider) Init(configJSON string) error {
	p.configJSON = configJSON
	var cfg aliyunConfig
	if err := json.Unmarshal([]byte(configJSON), &cfg); err != nil {
		return fmt.Errorf("aliyun config parse: %w", err)
	}
	config := &openapi.Config{
		AccessKeyId:     &cfg.AccessKeyID,
		AccessKeySecret: &cfg.AccessKeySecret,
		Endpoint:        func() *string { s := "dysmsapi.aliyuncs.com"; return &s }(),
	}
	client, err := alibabacloud.NewClient(config)
	if err != nil {
		return fmt.Errorf("aliyun client init: %w", err)
	}
	p.client = client
	p.signName = strings.TrimSpace(cfg.SignName)
	return nil
}

func (p *AliyunProvider) Send(ctx context.Context, req *SendRequest) (*SendResult, error) {
	// 转换变量为 JSON 字符串
	varMap := make(map[string]*string)
	tplParams := make(map[string]*string)
	for k, v := range req.Variables {
		tplParams[k] = func(s string) *string { return &s }(v)
		varMap[k] = func(s string) *string { return &s }(v)
	}
	_ = varMap

	sign := strings.TrimSpace(req.SignName)
	if sign == "" {
		sign = p.signName
	}

	sendReq := &alibabacloud.SendSmsRequest{
		PhoneNumbers: &req.Phone,
		SignName:     &sign,
		TemplateCode: &req.TemplateCode,
		TemplateParam: func() *string {
			if len(req.Variables) == 0 {
				return nil
			}
			b, _ := json.Marshal(req.Variables)
			s := string(b)
			return &s
		}(),
	}

	runtime := &util.RuntimeOptions{}
	resp, err := p.client.SendSmsWithOptions(sendReq, runtime)
	if err != nil {
		return nil, fmt.Errorf("aliyun send: %w", err)
	}
	if resp.Body == nil {
		return nil, fmt.Errorf("aliyun: empty response body")
	}
	code := ""
	if resp.Body.Code != nil {
		code = *resp.Body.Code
	}
	if code != "OK" {
		msg := ""
		if resp.Body.Message != nil {
			msg = *resp.Body.Message
		}
		return nil, fmt.Errorf("aliyun send failed: [%s] %s", code, msg)
	}
	providerMsgID := ""
	if resp.Body.BizId != nil {
		providerMsgID = *resp.Body.BizId
	}
	return &SendResult{ProviderMsgID: providerMsgID, Cost: 0.045}, nil
}

func (p *AliyunProvider) QueryStatus(ctx context.Context, providerMsgID string) (string, error) {
	// 阿里云查询状态需要手机号和日期，简化处理返回 unknown
	return "unknown", nil
}

// parsePhone 提取手机号（去除国际区号前缀）
func parsePhone(phone string) string {
	phone = strings.TrimPrefix(phone, "+")
	if len(phone) > 11 {
		return phone[len(phone)-11:]
	}
	return phone
}
