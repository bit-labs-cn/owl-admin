package model

import (
	"testing"

	"bit-labs.cn/owl/utils"
)

func TestUserChangePassword(t *testing.T) {
	user := &User{}
	user.SetPassword("old-password")

	if err := user.ChangePassword("wrong-password", "new-password"); err == nil {
		t.Fatal("expected error for wrong old password")
	}
	if !utils.BcryptCheck("old-password", user.Password) {
		t.Fatal("password should remain unchanged after failed change")
	}

	if err := user.ChangePassword("old-password", "new-password"); err != nil {
		t.Fatalf("change password failed: %v", err)
	}
	if user.Password == "new-password" {
		t.Fatal("new password must be stored as bcrypt hash, not plaintext")
	}
	if !utils.BcryptCheck("new-password", user.Password) {
		t.Fatal("new password hash should match new password")
	}
	if utils.BcryptCheck("old-password", user.Password) {
		t.Fatal("old password should no longer match")
	}
}
