package service

import (
	"testing"
	"time"
)

func TestTOTPRoundTrip(t *testing.T) {
	secret, err := newTOTPSecret()
	if err != nil {
		t.Fatalf("secret: %v", err)
	}
	now := time.Now()
	code, err := totpCode(secret, now)
	if err != nil {
		t.Fatalf("code: %v", err)
	}
	if !verifyTOTP(secret, code, now) {
		t.Fatal("current code should verify")
	}
	if verifyTOTP(secret, "000000", now) && code != "000000" {
		t.Fatal("wrong code should fail")
	}
}
