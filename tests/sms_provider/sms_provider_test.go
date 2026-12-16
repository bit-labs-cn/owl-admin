package sms_provider_test

import (
	"testing"

	provider "bit-labs.cn/owl-admin/app-sms/service/sms_provider"
)

func TestAllProviderNamesAndCodes(t *testing.T) {
	codes := provider.All()
	if len(codes) < 8 {
		t.Errorf("Expected at least 8 providers, got %d", len(codes))
	}

	for _, code := range codes {
		p, err := provider.Get(code)
		if err != nil {
			t.Errorf("Get(%q) failed: %v", code, err)
			continue
		}
		if p == nil {
			t.Errorf("Get(%q) returned nil", code)
			continue
		}
		if p.Name() == "" {
			t.Errorf("Provider %q has empty Name()", code)
		}
		if p.Code() == "" {
			t.Errorf("Provider %q has empty Code()", code)
		}
	}
}

func TestRegistryGetInvalid(t *testing.T) {
	_, err := provider.Get("nonexistent_provider")
	if err == nil {
		t.Error("Expected error for nonexistent provider")
	}
}

func TestProviderCodesConsistency(t *testing.T) {
	codes := provider.All()
	for _, code := range codes {
		p, _ := provider.Get(code)
		if p != nil && p.Code() != code {
			t.Errorf("Provider %q: Code() returned %q", code, p.Code())
		}
	}
}
