package service

import (
	"context"
	"strings"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/provider/jwt"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestTenantManagerDelegatedAccessWithoutMembership(t *testing.T) {
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(
		&model.Tenant{},
		&model.TenantUser{},
		&model.TenantManager{},
		&model.User{},
		&model.Role{},
		&model.Dept{},
		&model.UserGroup{},
		&model.OperationLog{},
	); err != nil {
		t.Fatal(err)
	}

	tDefault := &model.Tenant{Code: "default", Name: "默认租户", Status: model.TenantStatusEnabled, IsPlatform: true}
	tOrgA := &model.Tenant{Code: "orgA", Name: "组织A", Status: model.TenantStatusEnabled}
	tOrgB := &model.Tenant{Code: "orgB", Name: "组织B", Status: model.TenantStatusEnabled}
	for _, item := range []*model.Tenant{tDefault, tOrgA, tOrgB} {
		if err := gdb.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}

	mgrSvc := NewTenantManagerService(gdb, repository.NewTenantManagerRepository(gdb), tenantTestLockerFactory{}, validatorv10.New())
	platformCtx := tenant.WithPlatformAdmin(tenant.WithGlobalUser(context.Background()))

	// 1. 直接创建运维账号并授权 orgA 与 orgB：仅创建全局 admin_user + admin_tenant_manager，不在目标租户建 admin_tenant_user
	if err := mgrSvc.Save(platformCtx, &SaveTenantManagerReq{
		Username:    "ops01",
		Password:    "123qwe",
		Nickname:    "华东运维",
		TenantCodes: []string{"orgA", "orgB"},
		Remark:      "大区代维",
	}); err != nil {
		t.Fatalf("Save ops user: %v", err)
	}

	var opsUser model.User
	if err := gdb.Where("username = ?", "ops01").First(&opsUser).Error; err != nil {
		t.Fatalf("load opsUser: %v", err)
	}
	var memberCount int64
	if err := gdb.Model(&model.TenantUser{}).Where("user_id = ?", opsUser.ID).Count(&memberCount).Error; err != nil {
		t.Fatal(err)
	}
	if memberCount != 0 {
		t.Fatalf("expected 0 admin_tenant_user rows for delegated ops user, got %d", memberCount)
	}

	// SQLite 接受 PostgreSQL 不支持的 DISTINCT + 聚合排序，检查实际分页语句。
	var pageSQL string
	if err := gdb.Callback().Query().After("gorm:query").Register("test:manager_page", func(tx *gorm.DB) {
		sql := tx.Statement.SQL.String()
		if strings.Contains(sql, "MAX(tm.updated_at)") {
			pageSQL = sql
		}
	}); err != nil {
		t.Fatal(err)
	}
	total, grants, err := mgrSvc.Retrieve(platformCtx, &RetrieveTenantManagerReq{})
	if err != nil || total != 1 || len(grants) != 1 || len(grants[0].TenantCodes) != 2 {
		t.Fatalf("Retrieve grants = (%d, %+v, %v); want 1 user with 2 delegated orgs", total, grants, err)
	}

	if pageSQL == "" || strings.HasPrefix(pageSQL, "SELECT DISTINCT ") {
		t.Fatalf("manager page SQL = %q, want grouped query without DISTINCT", pageSQL)
	}

	// 2. 验证租户目录解析：登录及切换仅见被授权组织，且标记 IsAdmin=true, IsDelegated=true
	jwtSvc := jwt.NewJWTService(jwt.JWTOptions{SigningKey: "delegated-mgr-test-secret", Expire: 3600})
	userSvc := &UserService{
		db:       gdb,
		jwtSvc:   jwtSvc,
		userRepo: repository.NewUserRepository(gdb),
		validate: validatorv10.New(),
	}

	myTenants, err := userSvc.GetMyTenants(context.Background(), opsUser.ID)
	if err != nil || len(myTenants.Tenants) != 2 {
		t.Fatalf("GetMyTenants = (%+v, %v); want 2 delegated orgs", myTenants, err)
	}
	for _, opt := range myTenants.Tenants {
		if !opt.IsAdmin || !opt.IsDelegated {
			t.Fatalf("delegated org %s should have IsAdmin=true, IsDelegated=true, got %+v", opt.Code, opt)
		}
	}

	switched, err := userSvc.SwitchTenant(context.Background(), opsUser.ID, &SwitchTenantReq{TenantCode: "orgA"})
	if err != nil {
		t.Fatalf("SwitchTenant(orgA) failed: %v", err)
	}
	if switched.TenantID != "orgA" || !switched.IsTenantAdmin || !switched.IsDelegatedAdmin || switched.IsSuperAdmin {
		t.Fatalf("switched user = %+v; want TenantID=orgA, IsTenantAdmin=true, IsDelegatedAdmin=true, IsSuperAdmin=false", switched.User)
	}

	// 未被授权的 default 租户应拒绝切换
	if _, err := userSvc.SwitchTenant(context.Background(), opsUser.ID, &SwitchTenantReq{TenantCode: "default"}); err == nil {
		t.Fatal("expected SwitchTenant(default) to fail for non-delegated user")
	}

	// 3. 验证以 WithGlobalUser 保存自资料时，也不会在 orgA 中自动写入 admin_tenant_user
	if err := userSvc.userRepo.WithContext(tenant.WithGlobalUser(tenant.WithID(context.Background(), "orgA"))).Save(&opsUser); err != nil {
		t.Fatalf("global self save: %v", err)
	}
	if err := gdb.Model(&model.TenantUser{}).Where("user_id = ?", opsUser.ID).Count(&memberCount).Error; err != nil {
		t.Fatal(err)
	}
	if memberCount != 0 {
		t.Fatalf("expected still 0 admin_tenant_user rows after self update, got %d", memberCount)
	}

	// 4. 停用授权后，ResolveTenantAccess 立即失去访问权
	if err := mgrSvc.ChangeStatus(platformCtx, &TenantManagerStatusReq{
		UserID:     opsUser.ID,
		TenantCode: "orgA",
		Status:     model.TenantStatusDisabled,
	}); err != nil {
		t.Fatalf("ChangeStatus disabled: %v", err)
	}
	active, _, _, err := tenant.ResolveTenantAccess(context.Background(), gdb, "orgA", opsUser.ID)
	if err != nil || active {
		t.Fatalf("expected orgA access revoked immediately, got active=%v err=%v", active, err)
	}
	// orgB 仍然保留访问权
	activeB, isAdminB, isDelB, err := tenant.ResolveTenantAccess(context.Background(), gdb, "orgB", opsUser.ID)
	if err != nil || !activeB || !isAdminB || !isDelB {
		t.Fatalf("expected orgB active delegated admin, got active=%v admin=%v delegated=%v err=%v", activeB, isAdminB, isDelB, err)
	}

	// 5. 操作日志按租户和身份查询（平台态返回 tenantName 与精确筛选）
	for _, entry := range []model.OperationLog{
		{TenantID: "", UserId: 1, UserName: "admin", UserType: "super_admin", Method: "POST", Path: "/api/v1/tenant-managers", ApiName: "创建或分配组织管理权限", Status: 200},
		{TenantID: "orgA", UserId: int(opsUser.ID), UserName: "ops01", UserType: "delegated_admin", Method: "POST", Path: "/api/v1/roles", ApiName: "创建角色", Status: 200},
	} {
		row := entry
		if err := gdb.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	logSvc := NewLogService(gdb, repository.NewLogRepository(gdb), validatorv10.New())
	cnt, logs, err := logSvc.RetrieveOperationLogs(platformCtx, &RetrieveOperationLogsReq{TenantID: "orgA", UserType: "delegated_admin"})
	if err != nil || cnt != 1 || len(logs) != 1 || logs[0].TenantName != "组织A" {
		t.Fatalf("RetrieveOperationLogs filtered = (%d, %+v, %v); want 1 log for orgA", cnt, logs, err)
	}
	platCnt, platLogs, err := logSvc.RetrieveOperationLogs(platformCtx, &RetrieveOperationLogsReq{TenantID: "__platform__"})
	if err != nil || platCnt != 1 || len(platLogs) != 1 || platLogs[0].TenantName != "平台全局" {
		t.Fatalf("RetrieveOperationLogs __platform__ = (%d, %+v, %v); want 1 platform log", platCnt, platLogs, err)
	}
}
