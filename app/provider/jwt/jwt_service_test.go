package jwt

import (
	"errors"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
)

func TestTenantClaimRoundTrip(t *testing.T) {
	service := NewJWTService(JWTOptions{SigningKey: "test signing key", Expire: 60})
	user := &model.User{}
	user.TenantID = "acme"
	token, err := service.GenerateToken(user)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := service.ParseToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.TenantID != user.TenantID {
		t.Errorf("tenant ID = %q; want %q", parsed.TenantID, user.TenantID)
	}

	// 内置平台管理员支持 TenantID="" 的平台全局态令牌，普通用户仍必须绑定非空 TenantID。
	superAdmin := &model.User{IsSuperAdmin: true}
	superAdmin.ID = 1
	platformToken, err := service.GenerateToken(superAdmin)
	if err != nil {
		t.Fatalf("platform global token generate failed: %v", err)
	}
	parsedAdmin, err := service.ParseToken(platformToken)
	if err != nil || !parsedAdmin.IsSuperAdmin || parsedAdmin.TenantID != "" {
		t.Fatalf("parsed platform admin = (%+v, %v); want IsSuperAdmin=true TenantID=''", parsedAdmin, err)
	}
	if _, err := service.GenerateToken(&model.User{}); !errors.Is(err, tenant.ErrMissingID) {
		t.Errorf("non-super-admin zero TenantID = %v; want ErrMissingID", err)
	}
}
