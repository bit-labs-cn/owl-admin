package service

import (
	"testing"
)

func TestRenderTemplate(t *testing.T) {
	content := "您的验证码是${code}，有效期${expire}分钟"
	vars := map[string]string{"code": "123456", "expire": "5"}
	result := renderTemplate(content, vars)
	expected := "您的验证码是123456，有效期5分钟"
	if result != expected {
		t.Errorf("got %q, want %q", result, expected)
	}

	content2 := "您好${name}，验证码${code}"
	vars2 := map[string]string{"code": "654321"}
	result2 := renderTemplate(content2, vars2)
	expected2 := "您好${name}，验证码654321"
	if result2 != expected2 {
		t.Errorf("got %q, want %q", result2, expected2)
	}

	// no variables
	content3 := "这是一条测试短信"
	result3 := renderTemplate(content3, nil)
	if result3 != content3 {
		t.Errorf("got %q, want %q", result3, content3)
	}
}

func TestParseProviderIDs(t *testing.T) {
	tests := []struct {
		input string
		count int
	}{
		{"1,2,3", 3},
		{"1, 2, 3", 3},
		{"", 0},
		{"   ", 0},
		{"1", 1},
		{"1,abc,3", 2},
	}
	for _, tt := range tests {
		ids := parseProviderIDs(tt.input)
		if len(ids) != tt.count {
			t.Errorf("parseProviderIDs(%q): got %d IDs, want %d", tt.input, len(ids), tt.count)
		}
	}
}

func TestParseProviderTplMap(t *testing.T) {
	m := parseProviderTplMap(`{"aliyun":"SMS_123","tencent":"456"}`)
	if m["aliyun"] != "SMS_123" {
		t.Errorf("aliyun = %q, want SMS_123", m["aliyun"])
	}

	m2 := parseProviderTplMap("")
	if len(m2) != 0 {
		t.Errorf("Expected empty map, got %v", m2)
	}

	m3 := parseProviderTplMap("invalid json")
	if len(m3) != 0 {
		t.Errorf("Expected empty map for invalid json, got %v", m3)
	}
}

func TestToJSON(t *testing.T) {
	j := toJSON(map[string]string{"code": "123456"})
	if j != `{"code":"123456"}` {
		t.Errorf("got %q", j)
	}
	if toJSON(nil) != "" {
		t.Error("toJSON(nil) should be empty")
	}
}