package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestUserHandle_GetIdentitiesByUserID_ReturnsCreatedAtAndRawJSON(t *testing.T) {
	gin.SetMode(gin.TestMode)
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatalf("init snowflake: %v", err)
	}
	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := tx.AutoMigrate(&model.User{}, &model.UserIdentity{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	user := &model.User{
		Username: "admin",
		Nickname: "超级管理员",
		Status:   model.UserStatusEnabled,
	}
	user.SetPassword("Secret123!")
	if err := tx.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	userRepo := repository.NewUserRepository(tx)
	idRepo := repository.NewUserIdentityRepository(tx)
	idSvc := service.NewUserIdentityService(idRepo, userRepo)
	raw := `{"id":21941108,"login":"glen","email":"bit-labs@qq.com"}`
	if err := idSvc.BindIdentity(context.Background(), user.ID, "github", "21941108", "bit-labs@qq.com", "glen", "", raw); err != nil {
		t.Fatalf("bind identity: %v", err)
	}

	handle := &UserHandle{identitySvc: idSvc}
	r := gin.New()
	r.GET("/api/v1/users/:id/identities", handle.GetIdentitiesByUserID)

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/users/%d/identities", user.ID), nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Success bool                     `json:"success"`
		Data    []map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if !resp.Success || len(resp.Data) != 1 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	item := resp.Data[0]
	if item["createdAt"] == nil || item["createdAt"] == "" {
		t.Fatalf("expected non-empty createdAt, got %+v", item)
	}
	if item["raw_json"] != raw {
		t.Fatalf("expected raw_json=%s, got %v", raw, item["raw_json"])
	}
}
