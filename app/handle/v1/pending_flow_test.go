package v1

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"github.com/gin-gonic/gin"
)

func TestPendingAccountHandlers(t *testing.T) {
	db, _, pending, identities, existing := setupPendingTestEnv(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	// 模拟系统内置管理员在选择租户前首次关联 GitHub。
	if err := db.Model(existing).Update("is_super_admin", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.UserRole{}, &model.UserDept{}, &model.UserGroupUser{}); err != nil {
		t.Fatal(err)
	}
	rw, err := tenant.NewRewriter("public", []string{"admin_user_role", "admin_user_dept", "admin_user_group", "admin_user_group_user", "admin_tenant_user"}, []string{"admin_user", "admin_user_identity", "admin_tenant"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Use(tenant.NewPlugin(rw)); err != nil {
		t.Fatal(err)
	}
	scope := tenant.WithGlobalUser(t.Context())
	db = db.WithContext(scope)
	h := NewOAuthPendingHandle(pending, nil)
	call := func(fn gin.HandlerFunc, method, path, token string, body map[string]string, want bool) {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rr := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rr)
		c.Request = httptest.NewRequestWithContext(scope, method, path, bytes.NewReader(payload))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "token", Value: token}}
		fn(c)
		var response struct {
			Success *bool
			Msg     string
		}
		if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil || rr.Code >= 500 || response.Success == nil || *response.Success != want || (!want && response.Msg == "") {
			t.Fatalf("%s %s HTTP %d expected success=%t: %s", method, path, rr.Code, want, response.Msg)
		}
		t.Logf("%s %s success=%t", method, path, want)
	}
	first, err := pending.CreatePending(scope, "github", "GitHub", "gh-qa", "qa", "QA", existing.Email, "", "{}")
	if err != nil {
		t.Fatal(err)
	}
	call(h.GetPending, "GET", "/oauth/pending/:token", first, nil, true)
	call(h.SendBindCode, "POST", "/oauth/pending/send-bind-code", "", map[string]string{"pendingToken": first}, false)
	call(h.BindExisting, "POST", "/oauth/pending/bind", "", map[string]string{"pendingToken": first, "method": "password", "account": existing.Username, "password": "Secret123!"}, true)
	var link model.UserIdentity
	if err := db.First(&link).Error; err != nil || link.UserID != existing.ID {
		t.Fatalf("expected existing account to be linked: %v", err)
	}
	linked, err := identities.FindExistingBinding(scope, "github", "gh-qa")
	if err != nil || linked == nil || linked.ID != existing.ID {
		t.Fatalf("GitHub identity did not resolve to bound user: %v", err)
	}
	call(h.GetPending, "GET", "/oauth/pending/:token", first, nil, false)
	// 普通新用户的签发用例使用明确租户，不赋予平台身份。
	scope = tenant.WithID(t.Context(), "default")
	second, err := pending.CreatePending(scope, "github", "GitHub", "gh-new", "qa_new", "QA New", "qa_new@example.com", "", "{}")
	if err != nil {
		t.Fatal(err)
	}
	call(h.CreateNew, "POST", "/oauth/pending/create", "", map[string]string{"pendingToken": second}, true)
	var count int64
	if err := db.Model(&model.User{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("expected two distinct users, got %d: %v", count, err)
	}
	if err := db.Model(&model.UserIdentity{}).Where("user_id <> ?", existing.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("expected identity on new account, got %d: %v", count, err)
	}
}
