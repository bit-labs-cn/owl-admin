package service

import (
	"fmt"

	errContract "bit-labs.cn/owl/contract/errors"
)

const (
	CodeRecordNotFound     = "RECORD_NOT_FOUND"
	CodeProviderCodeExists = "PROVIDER_CODE_EXISTS"
	CodeChannelNameExists  = "CHANNEL_NAME_EXISTS"
	CodeTemplateCodeExists = "TEMPLATE_CODE_EXISTS"
	CodeTemplateNotFound   = "TEMPLATE_NOT_FOUND"
	CodeProviderNotFound   = "PROVIDER_NOT_FOUND"
	CodeChannelNotFound    = "CHANNEL_NOT_FOUND"
	CodeProviderInitFail   = "PROVIDER_INIT_FAIL"
	CodeTemplateNotActive  = "TEMPLATE_NOT_ACTIVE"
	CodeNoActiveProvider   = "NO_ACTIVE_PROVIDER"
	CodeAllProvidersFail   = "ALL_PROVIDERS_FAIL"
)

func RecordNotFound() *errContract.BizError {
	return errContract.NewBizError(CodeRecordNotFound, "记录不存在")
}

func ProviderCodeExists() *errContract.BizError {
	return errContract.NewBizError(CodeProviderCodeExists, "该服务商类型已存在，请直接编辑已有记录，勿重复添加")
}

func ChannelNameExists() *errContract.BizError {
	return errContract.NewBizError(CodeChannelNameExists, "通道名称已存在")
}

func TemplateCodeExists() *errContract.BizError {
	return errContract.NewBizError(CodeTemplateCodeExists, "模板编码已存在")
}

func TemplateNotFound() *errContract.BizError {
	return errContract.NewBizError(CodeTemplateNotFound, "短信模板不存在")
}

func ProviderNotFound() *errContract.BizError {
	return errContract.NewBizError(CodeProviderNotFound, "服务商不存在")
}

func ChannelNotFound() *errContract.BizError {
	return errContract.NewBizError(CodeChannelNotFound, "通道不存在")
}

func ProviderInitFailed(code string, err error) *errContract.BizError {
	return errContract.NewBizError(CodeProviderInitFail, fmt.Sprintf("服务商 %s 初始化失败: %v", code, err))
}

func TemplateNotActive() *errContract.BizError {
	return errContract.NewBizError("TEMPLATE_NOT_ACTIVE", "模板未启用")
}

func NoActiveProvider() *errContract.BizError {
	return errContract.NewBizError(CodeNoActiveProvider, "没有可用的短信服务商")
}

func AllProvidersFailed(code string, err error) *errContract.BizError {
	return errContract.NewBizError(CodeAllProvidersFail, fmt.Sprintf("服务商 %s 发送失败: %v", code, err))
}

func MessageResendNotAllowed() *errContract.BizError {
	return errContract.NewBizError("MESSAGE_RESEND_NOT_ALLOWED", "该消息已发送成功，无需重发")
}
