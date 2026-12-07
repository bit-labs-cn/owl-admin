package sms_provider

import (
	"encoding/json"
	"strconv"
	"strings"
)

const defaultPnvsSchemeName = "默认方案"

// buildPNVSTemplateParam 组装号码认证 TemplateParam JSON。
// Firefly 试用传 expire，号码认证模板使用 min，此处做 expire -> min 映射。
func buildPNVSTemplateParam(variables map[string]string) string {
	if len(variables) == 0 {
		return "{}"
	}
	params := make(map[string]string, len(variables))
	for k, v := range variables {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		params[key] = v
	}
	if _, ok := params["min"]; !ok {
		if expire, ok := params["expire"]; ok && strings.TrimSpace(expire) != "" {
			params["min"] = expire
		}
	}
	delete(params, "expire")
	if len(params) == 0 {
		return "{}"
	}
	b, err := json.Marshal(params)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func pnvsValidSeconds(variables map[string]string) int64 {
	if variables == nil {
		return 0
	}
	for _, key := range []string{"min", "expire"} {
		raw := strings.TrimSpace(variables[key])
		if raw == "" {
			continue
		}
		minutes, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || minutes <= 0 {
			continue
		}
		return minutes * 60
	}
	return 0
}
