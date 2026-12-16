package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl-admin/app/tenant"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestOperationLogRecordsDelegatedAdminAndMasksPasswords(t *testing.T) {
	gin.SetMode(gin.TestMode)
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(&model.OperationLog{}); err != nil {
		t.Fatal(err)
	}

	logSvc := service.NewLogService(gdb, repository.NewLogRepository(gdb), validatorv10.New())
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Set(ContextKeyUser, &model.User{
			Username:         "ops01",
			IsDelegatedAdmin: true,
			IsTenantAdmin:    true,
			TenantID:         "orgA",
		})
		// Mock user id cleanly
		if u, ok := c.Get(ContextKeyUser); ok {
			u.(*model.User).ID = 99
		}
		c.Request = c.Request.WithContext(tenant.WithID(c.Request.Context(), "orgA"))
		c.Next()
	})
	engine.Use(OperationLog(logSvc))
	engine.POST("/api/v1/tenant-managers", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodPost, "/api/v1/tenant-managers", strings.NewReader(`{"username":"ops02","password":"secret123","tenantCodes":["orgA"]}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d; want 200", rec.Code)
	}

	var saved model.OperationLog
	if err := gdb.First(&saved).Error; err != nil {
		t.Fatalf("load OperationLog: %v", err)
	}
	if saved.UserType != "delegated_admin" {
		t.Fatalf("UserType = %q; want delegated_admin", saved.UserType)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(saved.ReqBody), &body); err != nil {
		t.Fatalf("parse ReqBody %q: %v", saved.ReqBody, err)
	}
	if body["password"] != "******" {
		t.Fatalf("expected password masked in audit ReqBody, got %#v", body["password"])
	}
}
