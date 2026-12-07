package sms_provider

import (
	"encoding/json"
	"testing"
)

func TestBuildPNVSTemplateParamExpireToMin(t *testing.T) {
	raw := buildPNVSTemplateParam(map[string]string{
		"code":   "123456",
		"expire": "10",
	})
	var got map[string]string
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["code"] != "123456" {
		t.Fatalf("code = %q", got["code"])
	}
	if got["min"] != "10" {
		t.Fatalf("min = %q", got["min"])
	}
	if _, ok := got["expire"]; ok {
		t.Fatalf("expire should be removed, got %v", got)
	}
}

func TestBuildPNVSTemplateParamPreferMin(t *testing.T) {
	raw := buildPNVSTemplateParam(map[string]string{
		"code":   "654321",
		"min":    "5",
		"expire": "10",
	})
	var got map[string]string
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["min"] != "5" {
		t.Fatalf("min = %q", got["min"])
	}
}

func TestPnvsValidSeconds(t *testing.T) {
	if sec := pnvsValidSeconds(map[string]string{"expire": "10"}); sec != 600 {
		t.Fatalf("expire seconds = %d", sec)
	}
	if sec := pnvsValidSeconds(map[string]string{"min": "5"}); sec != 300 {
		t.Fatalf("min seconds = %d", sec)
	}
}
