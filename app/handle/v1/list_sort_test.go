package v1

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bit-labs.cn/owl-admin/app/internal/sorttest"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/service"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/db/sortplugin"
	"bit-labs.cn/owl/provider/event"
	"bit-labs.cn/owl/provider/scheduler"
	"bit-labs.cn/owl/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

func TestAdminPageSorting(t *testing.T) {
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatal(err)
	}
	g, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := g.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := g.AutoMigrate(&model.User{}, &model.UserGroup{}, &model.Dept{}, &model.Role{}, &model.Position{}, &model.AppVersion{}, &model.Dict{}, &model.Tenant{}, &model.TenantUser{}, &model.TenantManager{}, &model.LoginLog{}, &model.OperationLog{}, &event.InboxEvent{}, &event.OutboxEvent{}, &scheduler.Job{}, &scheduler.Run{}, &model.LegalDocument{}, &model.LegalVersion{}, &model.LegalScene{}, &model.LegalSceneItem{}, &model.LegalEvent{}); err != nil {
		t.Fatal(err)
	}
	if err := g.Use(sortplugin.Plugin{}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"a", "b"} {
		id := uint(i + 1)
		created := time.Date(2026, 1, i+1, 0, 0, 0, 0, time.UTC)
		base := db.BaseModel{ID: id, CreatedAt: &created}
		for _, row := range []any{
			&model.User{BaseModel: base, Username: key, Nickname: key},
			&model.UserGroup{BaseModel: base, Name: key, Code: key},
			&model.Role{BaseModel: base, Name: key, Code: key},
			&model.Position{BaseModel: base, Name: key},
			&model.Dict{BaseModel: base, Name: key, Type: key},
			&model.AppVersion{ID: int64(id), Version: &key},
			&model.Tenant{Name: key, Code: key, IsPlatform: i == 1},
			&model.TenantManager{BaseModel: base, UserID: id, TenantCode: key},
			&model.LoginLog{Id: int(id), UserName: key},
			&model.OperationLog{Id: int(id), UserName: key},
			&event.InboxEvent{EventID: key},
			&event.OutboxEvent{EventID: key},
			&scheduler.Job{ID: id, Code: key, Name: key},
			&scheduler.Run{ID: id, JobID: id, JobName: key},
			&model.LegalDocument{BaseModel: base, Key: key, Name: key},
			&model.LegalVersion{BaseModel: base, DocumentID: 1, Version: key},
			&model.LegalScene{BaseModel: base, Key: key, Name: key},
			&model.LegalEvent{BaseModel: base, UserID: id, VersionID: id, DocumentKey: key, SceneKey: key, DocumentName: key},
		} {
			if err := g.Create(row).Error; err != nil {
				t.Fatalf("%T: %v", row, err)
			}
		}
	}
	v := validator.New()
	users := repository.NewUserRepository(g)
	logs := NewLogHandle(service.NewLogService(g, repository.NewLogRepository(g), v))
	events := NewEventHandle(service.NewEventService(repository.NewEventRepository(g), nil, nil, nil, v))
	jobs := NewSchedulerHandle(service.NewSchedulerService(repository.NewSchedulerRepository(g), nil, v, nil))
	legal := NewLegalHandle(service.NewLegalService(repository.NewLegalRepository(g), nil, v))
	hu := NewUserHandle(service.NewUserService(nil, users, nil, nil, nil, g, nil, nil, nil, nil, v, nil, nil, nil), nil, nil, nil)
	sorttest.Check(t, g, map[string]gin.HandlerFunc{
		"users":       hu.Retrieve,
		"groups":      NewUserGroupHandle(service.NewUserGroupService(repository.NewUserGroupRepository(g), users, g, nil, v)).Retrieve,
		"roles":       NewRoleHandle(service.NewRoleService(nil, repository.NewRoleRepository(g), nil, nil, v, g), nil).Retrieve,
		"positions":   NewPositionHandle(service.NewPositionService(repository.NewPositionRepository(g), g, nil, v)).Retrieve,
		"dict":        NewDictHandle(service.NewDictService(repository.NewDictRepository(g), nil, v)).Retrieve,
		"appVersions": NewAppVersionHandle(service.NewAppVersionService(repository.NewAppVersionRepository(g), g, nil, v, nil)).Retrieve,
		"tenants":     NewTenantHandle(service.NewTenantService(g, repository.NewTenantRepository(g), nil, nil, v)).Retrieve,
		"managers":    NewTenantManagerHandle(service.NewTenantManagerService(g, repository.NewTenantManagerRepository(g), nil, v)).Retrieve,
		"login":       logs.LoginLogs, "operation": logs.OperationLogs,
		"jobs": jobs.RetrieveJobs, "runs": jobs.RetrieveRuns,
		"inbox": events.RetrieveInbox, "outbox": events.RetrieveOutbox,
		"documents": legal.RetrieveDocuments, "versions": legal.RetrieveVersions,
		"scenes": legal.RetrieveScenes, "events": legal.RetrieveEvents,
	})
	for _, query := range []string{"sortField=password&sortOrder=desc", "sortField=admin_user.created_at&sortOrder=asc", "sortField=phone&sortOrder=asc%2Cname", "sortField=name&sortField=phone&sortOrder=asc", "sortOrder=asc", "sortField=phone"} {
		out := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(out)
		c.Request = httptest.NewRequest(http.MethodGet, "/?"+query, nil)
		hu.Retrieve(c)
		if out.Code != http.StatusBadRequest {
			t.Errorf("%q returned %d, want 400", query, out.Code)
		}
	}
}
