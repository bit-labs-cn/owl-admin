package v1

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-playground/validator/v10"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupDictHandleTest(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatalf("init snowflake: %v", err)
	}
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := gdb.AutoMigrate(&model.Dict{}, &model.DictItem{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	dicts := []model.Dict{
		{BaseModel: db.BaseModel{ID: 1}, Name: "性别", Type: "gender", Status: 1, Desc: "用户性别分类", Sort: 1},
		{BaseModel: db.BaseModel{ID: 2}, Name: "用户状态", Type: "user_status", Status: 1, Desc: "用户账号状态", Sort: 2},
		{BaseModel: db.BaseModel{ID: 3}, Name: "在线状态", Type: "online_status", Status: 2, Desc: "用户在线状态", Sort: 3},
	}
	for _, d := range dicts {
		if err := gdb.Create(&d).Error; err != nil {
			t.Fatalf("seed dict: %v", err)
		}
	}

	items := []model.DictItem{
		{BaseModel: db.BaseModel{ID: 11}, Label: "禁用", Value: "2", Extend: "danger", Status: 1, Sort: 2, DictType: "user_status", DictID: 2},
		{BaseModel: db.BaseModel{ID: 12}, Label: "正常", Value: "1", Extend: "success", Status: 1, Sort: 1, DictType: "user_status", DictID: 2},
		{BaseModel: db.BaseModel{ID: 13}, Label: "停用项", Value: "9", Extend: "info", Status: 2, Sort: 3, DictType: "user_status", DictID: 2},
	}
	for _, item := range items {
		if err := gdb.Create(&item).Error; err != nil {
			t.Fatalf("seed item: %v", err)
		}
	}

	gin.SetMode(gin.TestMode)
	engine := gin.New()
	svc := service.NewDictService(repository.NewDictRepository(gdb), nil, validator.New())
	h := NewDictHandle(svc)
	gv1 := engine.Group("/api/v1")
	gv1.GET("/dict", h.Retrieve)
	gv1.GET("/dict/:id", h.Detail)
	gv1.GET("/dict/:id/item", h.RetrieveItems)
	gv1.GET("/dict/types/:type/items", h.GetItemsByType)

	return engine, gdb
}

func TestDictReadOnlyEndpoints(t *testing.T) {
	engine, _ := setupDictHandleTest(t)

	// 1. 列表分页与按 sort 升序返回
	req := httptest.NewRequest(http.MethodGet, "/api/v1/dict?page=1&pageSize=10", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /dict status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Success     bool `json:"success"`
		Total       int  `json:"total"`
		CurrentPage int  `json:"currentPage"`
		PageSize    int  `json:"pageSize"`
		Data        struct {
			List []model.Dict `json:"list"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal /dict: %v", err)
	}
	if !listResp.Success || listResp.Total != 3 || len(listResp.Data.List) != 3 {
		t.Fatalf("unexpected /dict resp: %+v", listResp)
	}
	if listResp.Data.List[0].Type != "gender" || listResp.Data.List[1].Type != "user_status" || listResp.Data.List[2].Type != "online_status" {
		t.Fatalf("dicts not ordered by sort asc: %+v", listResp.Data.List)
	}

	// 2. 字典类型模糊搜索
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dict?type=status&status=1", nil)
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("unmarshal filtered /dict: %v", err)
	}
	if listResp.Total != 1 || len(listResp.Data.List) != 1 || listResp.Data.List[0].Type != "user_status" {
		t.Fatalf("unexpected filtered /dict resp: %+v", listResp)
	}

	// 3. 字典项按 sort 升序返回（包含管理视图下的全部状态项）
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dict/2/item", nil)
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	var itemsResp struct {
		Success bool             `json:"success"`
		Data    []model.DictItem `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &itemsResp); err != nil {
		t.Fatalf("unmarshal /dict/2/item: %v", err)
	}
	if !itemsResp.Success || len(itemsResp.Data) != 3 {
		t.Fatalf("unexpected /dict/2/item resp: %+v", itemsResp)
	}
	if itemsResp.Data[0].Label != "正常" || itemsResp.Data[1].Label != "禁用" || itemsResp.Data[2].Label != "停用项" {
		t.Fatalf("dict items not ordered by sort asc: %+v", itemsResp.Data)
	}

	// 4. 按类型获取仅返回启用项
	req = httptest.NewRequest(http.MethodGet, "/api/v1/dict/types/user_status/items", nil)
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &itemsResp); err != nil {
		t.Fatalf("unmarshal /dict/types/user_status/items: %v", err)
	}
	if !itemsResp.Success || len(itemsResp.Data) != 2 {
		t.Fatalf("expected 2 enabled items, got %+v", itemsResp)
	}
}
