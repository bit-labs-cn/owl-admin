package sms_provider

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ConfigFieldType 配置项输入类型
type ConfigFieldType string

const (
	FieldTypeText     ConfigFieldType = "text"
	FieldTypePassword ConfigFieldType = "password"
	FieldTypeURL      ConfigFieldType = "url"
)

// ConfigField 单个配置项定义（供前端动态表单渲染）
type ConfigField struct {
	Key         string          `json:"key"`
	Label       string          `json:"label"`
	Type        ConfigFieldType `json:"type"`
	Required    bool            `json:"required"`
	Placeholder string          `json:"placeholder,omitempty"`
	Default     string          `json:"default,omitempty"`
	Hint        string          `json:"hint,omitempty"`
}

// ProviderTypeInfo 已注册服务商类型及其配置项
type ProviderTypeInfo struct {
	Code   string        `json:"code"`
	Name   string        `json:"name"`
	Fields []ConfigField `json:"fields"`
}

var providerSchemas = map[string][]ConfigField{
	"aliyun": {
		{Key: "accessKeyId", Label: "AccessKey ID", Type: FieldTypeText, Required: true, Placeholder: "LTAI5t..."},
		{Key: "accessKeySecret", Label: "AccessKey Secret", Type: FieldTypePassword, Required: true},
		{Key: "signName", Label: "短信签名", Type: FieldTypeText, Required: true, Hint: "阿里云已审核通过的签名，如：星火"},
	},
	"aliyun_pnvs": {
		{Key: "accessKeyId", Label: "AccessKey ID", Type: FieldTypeText, Required: true, Placeholder: "LTAI5t..."},
		{Key: "accessKeySecret", Label: "AccessKey Secret", Type: FieldTypePassword, Required: true},
		{Key: "signName", Label: "短信签名", Type: FieldTypeText, Required: true, Hint: "号码认证控制台赠送签名，如：鸿通互联验证码"},
		{Key: "schemeName", Label: "方案名称", Type: FieldTypeText, Required: false, Default: "默认方案", Hint: "号码认证控制台方案名，留空使用默认方案"},
	},
	"tencent": {
		{Key: "secretId", Label: "SecretId", Type: FieldTypeText, Required: true},
		{Key: "secretKey", Label: "SecretKey", Type: FieldTypePassword, Required: true},
		{Key: "sdkAppId", Label: "短信 SdkAppId", Type: FieldTypeText, Required: true, Hint: "腾讯云短信应用 ID"},
		{Key: "region", Label: "地域", Type: FieldTypeText, Required: false, Default: "ap-guangzhou", Placeholder: "ap-guangzhou"},
		{Key: "signName", Label: "短信签名", Type: FieldTypeText, Required: true},
	},
	"huawei": {
		{Key: "appKey", Label: "AppKey", Type: FieldTypeText, Required: true},
		{Key: "appSecret", Label: "AppSecret", Type: FieldTypePassword, Required: true},
		{Key: "sendUrl", Label: "发送接口地址", Type: FieldTypeURL, Required: true, Placeholder: "https://smsapi.cn-north-4.myhuaweicloud.com:443/sms/batchSendSms/v1"},
		{Key: "sender", Label: "发送通道号", Type: FieldTypeText, Required: true, Hint: "华为云短信发送方通道号"},
		{Key: "signature", Label: "短信签名", Type: FieldTypeText, Required: false},
	},
	"twilio": {
		{Key: "accountSid", Label: "Account SID", Type: FieldTypeText, Required: true},
		{Key: "authToken", Label: "Auth Token", Type: FieldTypePassword, Required: true},
		{Key: "fromNumber", Label: "发送号码", Type: FieldTypeText, Required: true, Placeholder: "+1234567890", Hint: "Twilio 已购买的号码"},
	},
	"cloopen": {
		{Key: "accountSid", Label: "Account SID", Type: FieldTypeText, Required: true},
		{Key: "authToken", Label: "Auth Token", Type: FieldTypePassword, Required: true},
		{Key: "appId", Label: "应用 AppId", Type: FieldTypeText, Required: true},
	},
	"ihuyi": {
		{Key: "apiId", Label: "APIID", Type: FieldTypeText, Required: true},
		{Key: "apiKey", Label: "APIKEY", Type: FieldTypePassword, Required: true},
	},
	"montnets": {
		{Key: "userId", Label: "账号", Type: FieldTypeText, Required: true},
		{Key: "password", Label: "密码", Type: FieldTypePassword, Required: true},
	},
	"ucpaas": {
		{Key: "account", Label: "账号", Type: FieldTypeText, Required: true},
		{Key: "password", Label: "密码", Type: FieldTypePassword, Required: true},
	},
}

// AllProviderTypes 返回所有已注册服务商及其配置 schema
func AllProviderTypes() []ProviderTypeInfo {
	codes := All()
	out := make([]ProviderTypeInfo, 0, len(codes))
	for _, code := range codes {
		p, err := Get(code)
		if err != nil {
			continue
		}
		fields := providerSchemas[code]
		if fields == nil {
			fields = []ConfigField{}
		}
		out = append(out, ProviderTypeInfo{
			Code:   code,
			Name:   p.Name(),
			Fields: fields,
		})
	}
	return out
}

// ConfigFields 获取指定服务商的配置项定义
func ConfigFields(code string) ([]ConfigField, error) {
	fields, ok := providerSchemas[code]
	if !ok {
		return nil, fmt.Errorf("sms provider %q has no config schema", code)
	}
	return fields, nil
}

// ParseConfigMap 将配置 JSON 解析为键值 map（供编辑表单回填）
func ParseConfigMap(code, configJSON string) (map[string]string, error) {
	if strings.TrimSpace(configJSON) == "" {
		return map[string]string{}, nil
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(configJSON), &raw); err != nil {
		return nil, fmt.Errorf("config json parse: %w", err)
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		switch val := v.(type) {
		case string:
			out[k] = val
		case float64:
			out[k] = fmt.Sprintf("%v", val)
		case bool:
			out[k] = fmt.Sprintf("%v", val)
		default:
			b, _ := json.Marshal(val)
			out[k] = string(b)
		}
	}
	return out, nil
}

// BuildConfigJSON 根据 schema 校验并序列化配置
func BuildConfigJSON(code string, values map[string]string) (string, error) {
	fields, err := ConfigFields(code)
	if err != nil {
		return "", err
	}
	out := make(map[string]string, len(fields))
	for _, f := range fields {
		v := strings.TrimSpace(values[f.Key])
		if v == "" {
			v = strings.TrimSpace(f.Default)
		}
		if f.Required && v == "" {
			return "", fmt.Errorf("请填写%s", f.Label)
		}
		if v != "" {
			out[f.Key] = v
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ValidateConfigJSON 校验已有配置 JSON 是否符合 schema
func ValidateConfigJSON(code, configJSON string) error {
	values, err := ParseConfigMap(code, configJSON)
	if err != nil {
		return err
	}
	_, err = BuildConfigJSON(code, values)
	return err
}
