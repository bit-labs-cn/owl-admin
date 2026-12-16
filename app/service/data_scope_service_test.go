package service

import (
	"context"
	"testing"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// scopeFixture 造一棵部门和两个用户，给数据范围相关用例复用。
// 插件已注册在 fixture 的 DB 上，service 只写业务查询，隔离由插件完成。
type scopeFixture struct {
	db      *gorm.DB
	root    model.Dept
	dev     model.Dept
	devSub  model.Dept
	market  model.Dept
	dev1    model.User
	market1 model.User
}

func newScopeFixture(t *testing.T) *scopeFixture {
	t.Helper()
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
		&model.User{}, &model.Dept{}, &model.Role{}, &model.LoginLog{}, &model.OperationLog{},
	); err != nil {
		t.Fatal(err)
	}
	if err := gdb.Use(datascope.NewPlugin(datascope.NewRegistry())); err != nil {
		t.Fatal(err)
	}

	f := &scopeFixture{db: gdb}
	f.root = model.Dept{Name: "总部"}
	if err := gdb.Create(&f.root).Error; err != nil {
		t.Fatal(err)
	}
	f.dev = model.Dept{Name: "研发", ParentId: int(f.root.ID)}
	f.market = model.Dept{Name: "市场", ParentId: int(f.root.ID)}
	for _, dept := range []*model.Dept{&f.dev, &f.market} {
		if err := gdb.Create(dept).Error; err != nil {
			t.Fatal(err)
		}
	}
	f.devSub = model.Dept{Name: "研发一组", ParentId: int(f.dev.ID)}
	if err := gdb.Create(&f.devSub).Error; err != nil {
		t.Fatal(err)
	}

	f.dev1 = model.User{Username: "dev1", Status: model.UserStatusEnabled, Depts: []model.Dept{f.dev}}
	f.market1 = model.User{Username: "market1", Status: model.UserStatusEnabled, Depts: []model.Dept{f.market}}
	for _, user := range []*model.User{&f.dev1, &f.market1} {
		if err := gdb.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// grant 给用户挂一个启用角色，并按数据范围绑定部门。
func (f *scopeFixture) grant(t *testing.T, userID uint, dataScope int, deptIDs ...uint) model.Role {
	t.Helper()
	role := model.Role{Name: "role-" + string(rune('a'+len(deptIDs))), Code: "role" + string(rune('a'+len(deptIDs))), Status: model.RoleStatusEnabled, DataScope: dataScope}
	for _, id := range deptIDs {
		role.ScopeDepts = append(role.ScopeDepts, model.Dept{BaseModel: db.BaseModel{ID: id}})
	}
	if err := f.db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("INSERT INTO admin_user_role (user_id, role_id) VALUES (?, ?)", userID, role.ID).Error; err != nil {
		t.Fatal(err)
	}
	return role
}

// ctx 解析用户数据范围并写进上下文，模拟 DataScope 中间件在请求入口做的事。
// 解析发生在 scope 写入之前，本身不会被插件过滤。
func (f *scopeFixture) ctx(t *testing.T, user *model.User) context.Context {
	t.Helper()
	scope, err := NewDataScopeService(f.db).Resolve(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	return datascope.WithScope(context.Background(), scope)
}

func TestDeptServiceScopeFilter(t *testing.T) {
	f := newScopeFixture(t)
	f.grant(t, f.dev1.ID, model.DataScopeDeptAndChild)

	svc := NewDeptService(repository.NewDeptRepository(f.db), testLockerFactory{}, validatorv10.New())
	_, list, err := svc.RetrieveDepts(f.ctx(t, &f.dev1), &RetrieveDeptReq{})
	if err != nil {
		t.Fatal(err)
	}

	visible := map[uint]uint{}
	for _, dept := range list {
		visible[dept.ID] = uint(dept.ParentId)
	}
	if _, ok := visible[f.market.ID]; ok {
		t.Fatal("市场部不在范围内，不应出现")
	}
	if parent, ok := visible[f.dev.ID]; !ok || parent != 0 {
		t.Fatalf("研发部应可见且重新挂到根，got parent=%d ok=%v", parent, ok)
	}
	if parent, ok := visible[f.devSub.ID]; !ok || parent != f.dev.ID {
		t.Fatalf("研发一组应挂在研发部下，got parent=%d ok=%v", parent, ok)
	}
	if _, ok := visible[f.root.ID]; ok {
		t.Fatal("父部门不在范围内时不应通过列表泄露")
	}

	super := model.User{BaseModel: db.BaseModel{ID: 1}, IsSuperAdmin: true}
	_, all, err := svc.RetrieveDepts(f.ctx(t, &super), &RetrieveDeptReq{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 4 {
		t.Fatalf("超管应看到全部部门，got %d", len(all))
	}
}

func TestDeptServiceScopeWriteDenied(t *testing.T) {
	f := newScopeFixture(t)
	f.grant(t, f.dev1.ID, model.DataScopeDeptAndChild)

	svc := NewDeptService(repository.NewDeptRepository(f.db), testLockerFactory{}, validatorv10.New())
	ctx := f.ctx(t, &f.dev1)

	if err := svc.CreateDept(ctx, &CreateDeptReq{Name: "市场二组", ParentId: int(f.market.ID), Status: 1}); err == nil {
		t.Fatal("在范围外部门下建部门应被拒绝")
	}
	if err := svc.CreateDept(ctx, &CreateDeptReq{Name: "范围外根部门", ParentId: 0, Status: 1}); err == nil {
		t.Fatal("受限用户建根部门应被拒绝")
	}
	if err := svc.DeleteDept(ctx, f.market.ID); err == nil {
		t.Fatal("删除范围外部门应被拒绝")
	}
	if err := svc.CreateDept(ctx, &CreateDeptReq{Name: "研发二组", ParentId: int(f.dev.ID), Status: 1}); err != nil {
		t.Fatalf("在范围内建部门应成功: %v", err)
	}
}

func TestLogServiceScopeFilter(t *testing.T) {
	f := newScopeFixture(t)
	f.grant(t, f.dev1.ID, model.DataScopeDept)

	for _, row := range []model.LoginLog{
		{Ip: "10.0.0.1", UserId: int(f.dev1.ID), UserName: "dev1"},
		{Ip: "10.0.0.2", UserId: int(f.market1.ID), UserName: "market1"},
	} {
		log := row
		if err := f.db.Create(&log).Error; err != nil {
			t.Fatal(err)
		}
	}

	svc := NewLogService(f.db, repository.NewLogRepository(f.db), validatorv10.New())
	_, list, err := svc.RetrieveLoginLogs(f.ctx(t, &f.dev1), &RetrieveLoginLogsReq{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].UserName != "dev1" {
		t.Fatalf("本部门范围应只看到本部门日志，got %+v", list)
	}

	super := model.User{BaseModel: db.BaseModel{ID: 1}, IsSuperAdmin: true}
	_, all, err := svc.RetrieveLoginLogs(f.ctx(t, &super), &RetrieveLoginLogsReq{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("超管应看到全部日志，got %d", len(all))
	}
}

func TestUserServiceScopeWriteDenied(t *testing.T) {
	f := newScopeFixture(t)
	f.grant(t, f.dev1.ID, model.DataScopeDeptAndChild)

	svc := NewUserService(
		NewRoleService(nil, repository.NewRoleRepository(f.db), nil, testLockerFactory{}, validatorv10.New(), f.db),
		repository.NewUserRepository(f.db),
		repository.NewDeptRepository(f.db),
		repository.NewRoleRepository(f.db),
		repository.NewTrustedDeviceRepository(f.db),
		f.db,
		nil,
		nil,
		nil,
		testLockerFactory{},
		validatorv10.New(),
		nil,
		nil,
		nil,
	)
	ctx := f.ctx(t, &f.dev1)

	if err := svc.CreateUser(ctx, &CreateUserReq{
		UserBatchFields: UserBatchFields{Username: "market2", Status: model.UserStatusEnabled},
		Password:        "123456",
	}); err == nil {
		t.Fatal("受限用户不能建无部门用户")
	}

	if _, err := svc.GetUserDetail(ctx, f.market1.ID); err == nil {
		t.Fatal("查看范围外用户详情应被拒绝")
	}
	if _, err := svc.GetUserDetail(ctx, f.dev1.ID); err != nil {
		t.Fatalf("查看本人详情应允许: %v", err)
	}
}
