package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"bit-labs.cn/owl-admin/app/event"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	contractEvent "bit-labs.cn/owl/contract/event"
	"bit-labs.cn/owl/provider/db"
	"github.com/go-playground/validator/v10"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

func TestNormalizeBatchUserIDs(t *testing.T) {
	ids, err := normalizeBatchUserIDs([]string{"1", "1", "2", "", "0"})
	if err != nil || len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
		t.Fatalf("ids=%v err=%v", ids, err)
	}
	if _, err := normalizeBatchUserIDs(nil); err == nil {
		t.Fatal("expected empty")
	}
}

func TestBatchDeleteAndStatus(t *testing.T) {
	gdb := setupUserImportDB(t)
	svc := newImportUserService(t, gdb, nil)

	u1 := model.User{Username: "b1", Nickname: "B1", Status: 1}
	u2 := model.User{Username: "b2", Nickname: "B2", Status: 1}
	u1.SetPassword("Passw0rd")
	u2.SetPassword("Passw0rd")
	if err := gdb.Create(&u1).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&u2).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&model.UserIdentity{
		UserID:         u1.ID,
		Provider:       "gitee",
		ProviderUserID: "g-1",
		Nickname:       "B1-Gitee",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&model.UserIdentity{
		UserID:         u2.ID,
		Provider:       "github",
		ProviderUserID: "gh-2",
		Nickname:       "B2-GitHub",
	}).Error; err != nil {
		t.Fatal(err)
	}

	if err := svc.BatchChangeUserStatus(context.Background(), &BatchChangeUserStatusReq{
		BatchUserIDsReq: BatchUserIDsReq{IDs: []string{cast.ToString(u1.ID), cast.ToString(u2.ID)}},
		Status:          model.UserStatusDisabled,
	}); err != nil {
		t.Fatal(err)
	}
	var got model.User
	_ = gdb.First(&got, u1.ID)
	if got.Status != model.UserStatusDisabled {
		t.Fatalf("status=%d", got.Status)
	}

	if err := svc.BatchDeleteUsers(context.Background(), &BatchUserIDsReq{
		IDs: []string{cast.ToString(u1.ID), cast.ToString(u2.ID)},
	}); err != nil {
		t.Fatal(err)
	}
	var count int64
	_ = gdb.Model(&model.User{}).Count(&count)
	if count != 0 {
		t.Fatalf("count=%d", count)
	}
	var idCount int64
	_ = gdb.Unscoped().Model(&model.UserIdentity{}).Count(&idCount)
	if idCount != 0 {
		t.Fatalf("expected user identities deleted, got %d", idCount)
	}
}

func TestBatchAssignRolesAndDept(t *testing.T) {
	gdb := setupUserImportDB(t)
	bus := newTestEventBus(t, gdb)
	var published atomic.Int32
	_ = bus.Subscribe(event.AssignRoleToUser, func(ctx context.Context, e *contractEvent.Event) error {
		published.Add(1)
		return nil
	})
	svc := newImportUserService(t, gdb, bus)

	role := model.Role{Name: "客服", Code: "cs", Status: 1}
	if err := gdb.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	dept := model.Dept{Name: "研发部", Status: 1}
	if err := gdb.Create(&dept).Error; err != nil {
		t.Fatal(err)
	}
	u1 := model.User{Username: "r1", Nickname: "R1", Status: 1}
	u2 := model.User{Username: "r2", Nickname: "R2", Status: 1}
	u1.SetPassword("Passw0rd")
	u2.SetPassword("Passw0rd")
	if err := gdb.Create(&u1).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&u2).Error; err != nil {
		t.Fatal(err)
	}

	ids := []string{cast.ToString(u1.ID), cast.ToString(u2.ID)}
	if err := svc.BatchAssignUserRoles(context.Background(), &BatchAssignUserRolesReq{
		BatchUserIDsReq: BatchUserIDsReq{IDs: ids},
		RoleIDs:         []string{cast.ToString(role.ID)},
	}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "批量角色事件投递", func() bool { return published.Load() == 2 })
	if got := published.Load(); got != 2 {
		t.Fatalf("published=%d", got)
	}
	loaded, err := svc.userRepo.FindById(u1.ID)
	if err != nil || len(loaded.Roles) != 1 || loaded.Roles[0].Name != "客服" {
		t.Fatalf("roles=%+v err=%v", loaded, err)
	}

	if err := svc.BatchAssignUserDept(context.Background(), &BatchAssignUserDeptReq{
		BatchUserIDsReq: BatchUserIDsReq{IDs: ids},
		DeptID:          cast.ToString(dept.ID),
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err = svc.userRepo.FindById(u1.ID)
	if err != nil || len(loaded.Depts) != 1 || loaded.Depts[0].Name != "研发部" {
		t.Fatalf("depts=%+v err=%v", loaded, err)
	}

	if err := svc.BatchAssignUserDept(context.Background(), &BatchAssignUserDeptReq{
		BatchUserIDsReq: BatchUserIDsReq{IDs: ids},
		DeptID:          "",
	}); err != nil {
		t.Fatal(err)
	}
	loaded, err = svc.userRepo.FindById(u1.ID)
	if err != nil || len(loaded.Depts) != 0 {
		t.Fatalf("cleared depts=%+v err=%v", loaded.Depts, err)
	}
}

type failingEventBus struct {
	contractEvent.EventBus
	failAfter int
	calls     atomic.Int32
}

func (b *failingEventBus) PublishTx(ctx context.Context, tx *gorm.DB, evt *contractEvent.Event) error {
	if int(b.calls.Add(1)) >= b.failAfter {
		return errors.New("outbox insert failed")
	}
	return b.EventBus.PublishTx(ctx, tx, evt)
}

func TestBatchAssignDeptPreservesRolesGroupsAndUsesConstantSQL(t *testing.T) {
	gdb := setupUserImportDB(t)
	if err := gdb.AutoMigrate(&model.UserRole{}, &model.UserDept{}, &model.UserGroupUser{}); err != nil {
		t.Fatal(err)
	}
	svc := newImportUserService(t, gdb, nil)

	role := model.Role{Name: "测试角色", Code: "test_role", Status: 1}
	group := model.UserGroup{Name: "测试组", Code: "test_grp", Status: 1}
	dept := model.Dept{Name: "平台组", Status: 1}
	if err := gdb.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&dept).Error; err != nil {
		t.Fatal(err)
	}

	users := make([]model.User, 0, 100)
	ids := make([]string, 0, 100)
	for n := 0; n < 100; n++ {
		u := model.User{Username: "q01_u_" + cast.ToString(n), Status: model.UserStatusEnabled}
		u.SetPassword("Passw0rd")
		if err := gdb.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if err := gdb.Create(&model.UserRole{UserID: u.ID, RoleID: role.ID}).Error; err != nil {
			t.Fatal(err)
		}
		if err := gdb.Create(&model.UserGroupUser{UserID: u.ID, UserGroupID: group.ID}).Error; err != nil {
			t.Fatal(err)
		}
		users = append(users, u)
		ids = append(ids, cast.ToString(u.ID))
	}

	var roleOrGroupWrites atomic.Int32
	var sqlCount atomic.Int32
	cb := gdb.Callback()
	_ = cb.Query().Before("gorm:query").Register("test_count_query", func(_ *gorm.DB) {
		sqlCount.Add(1)
	})
	_ = cb.Create().Before("gorm:create").Register("test_watch_create", func(tx *gorm.DB) {
		sqlCount.Add(1)
		if tx.Statement != nil && (tx.Statement.Table == "admin_user_role" || tx.Statement.Table == "admin_user_group_user") {
			roleOrGroupWrites.Add(1)
		}
	})
	_ = cb.Delete().Before("gorm:delete").Register("test_watch_delete", func(tx *gorm.DB) {
		sqlCount.Add(1)
		if tx.Statement != nil && (tx.Statement.Table == "admin_user_role" || tx.Statement.Table == "admin_user_group_user") {
			roleOrGroupWrites.Add(1)
		}
	})
	defer func() {
		_ = cb.Query().Remove("test_count_query")
		_ = cb.Create().Remove("test_watch_create")
		_ = cb.Delete().Remove("test_watch_delete")
	}()

	sqlCount.Store(0)
	if err := svc.BatchAssignUserDept(context.Background(), &BatchAssignUserDeptReq{
		BatchUserIDsReq: BatchUserIDsReq{IDs: ids[:1]},
		DeptID:          cast.ToString(dept.ID),
	}); err != nil {
		t.Fatal(err)
	}
	oneUserSQL := sqlCount.Load()

	sqlCount.Store(0)
	if err := svc.BatchAssignUserDept(context.Background(), &BatchAssignUserDeptReq{
		BatchUserIDsReq: BatchUserIDsReq{IDs: ids},
		DeptID:          cast.ToString(dept.ID),
	}); err != nil {
		t.Fatal(err)
	}
	hundredUsersSQL := sqlCount.Load()

	if roleOrGroupWrites.Load() != 0 {
		t.Fatalf("BatchAssignUserDept touched role/group tables %d times; want 0", roleOrGroupWrites.Load())
	}
	if hundredUsersSQL > oneUserSQL+2 {
		t.Fatalf("expected constant SQL count for 1 vs 100 users, got 1=%d 100=%d", oneUserSQL, hundredUsersSQL)
	}
	loaded, err := svc.userRepo.FindById(users[0].ID)
	if err != nil || len(loaded.Roles) != 1 || len(loaded.Groups) != 1 || len(loaded.Depts) != 1 {
		t.Fatalf("unexpected associations after dept assign: %+v err=%v", loaded, err)
	}
}

func TestBatchAssignRolesOutboxFailureRollsBack(t *testing.T) {
	gdb := setupUserImportDB(t)
	if err := gdb.AutoMigrate(&model.UserRole{}); err != nil {
		t.Fatal(err)
	}
	baseBus := newTestEventBus(t, gdb)
	failBus := &failingEventBus{EventBus: baseBus, failAfter: 2}
	svc := newImportUserService(t, gdb, failBus)

	role := model.Role{Name: "审计", Code: "audit", Status: 1}
	gdb.Create(&role)
	u1 := model.User{Username: "rb1", Status: 1}
	u2 := model.User{Username: "rb2", Status: 1}
	u1.SetPassword("Passw0rd")
	u2.SetPassword("Passw0rd")
	gdb.Create(&u1)
	gdb.Create(&u2)

	err := svc.BatchAssignUserRoles(context.Background(), &BatchAssignUserRolesReq{
		BatchUserIDsReq: BatchUserIDsReq{IDs: []string{cast.ToString(u1.ID), cast.ToString(u2.ID)}},
		RoleIDs:         []string{cast.ToString(role.ID)},
	})
	if err == nil {
		t.Fatal("expected rollback error when 2nd outbox write fails")
	}

	var cnt int64
	gdb.Model(&model.UserRole{}).Count(&cnt)
	if cnt != 0 {
		t.Fatalf("expected 0 user_role rows after rollback, got %d", cnt)
	}
}

func TestUserGroupPartialUpdatePreservesOmittedMembersAndStatus(t *testing.T) {
	gdb := setupUserImportDB(t)
	if err := gdb.AutoMigrate(&model.UserGroupUser{}); err != nil {
		t.Fatal(err)
	}
	svc := NewUserGroupService(
		repository.NewUserGroupRepository(gdb),
		repository.NewUserRepository(gdb),
		gdb,
		testLockerFactory{},
		validator.New(),
	)

	u1 := model.User{Username: "ug1", Status: model.UserStatusEnabled}
	u1.SetPassword("Passw0rd")
	gdb.Create(&u1)

	if err := svc.CreateUserGroup(context.Background(), &CreateUserGroupReq{
		Name:    "原始组",
		Code:    "origgrp",
		UserIDs: []string{cast.ToString(u1.ID)},
	}); err != nil {
		t.Fatal(err)
	}
	var grp model.UserGroup
	gdb.Where("code = ?", "origgrp").First(&grp)

	// 省略 UserIDs 和 Status 时，已有成员和状态不应被清空或置零
	if err := svc.UpdateUserGroup(context.Background(), &UpdateUserGroupReq{
		ID: grp.ID,
		CreateUserGroupReq: CreateUserGroupReq{
			Name: "新名称",
			Code: "origgrp",
		},
	}); err != nil {
		t.Fatal(err)
	}

	ids, err := svc.GetUserIDsByGroupID(context.Background(), grp.ID)
	if err != nil || len(ids) != 1 {
		t.Fatalf("expected 1 preserved member, got %v err=%v", ids, err)
	}
	var updated model.UserGroup
	gdb.First(&updated, grp.ID)
	if updated.Status != 1 || updated.Name != "新名称" {
		t.Fatalf("unexpected group after partial update: %+v", updated)
	}

	// 显式传空数组应清空成员
	if err := svc.UpdateUserGroup(context.Background(), &UpdateUserGroupReq{
		ID: grp.ID,
		CreateUserGroupReq: CreateUserGroupReq{
			Name:    "新名称",
			Code:    "origgrp",
			UserIDs: []string{},
		},
	}); err != nil {
		t.Fatal(err)
	}
	ids, err = svc.GetUserIDsByGroupID(context.Background(), grp.ID)
	if err != nil || len(ids) != 0 {
		t.Fatalf("expected 0 members after explicit empty slice, got %v err=%v", ids, err)
	}
}

func TestDeptCycleDetectionAndTreeTraversal(t *testing.T) {
	gdb := setupUserImportDB(t)
	deptRepo := repository.NewDeptRepository(gdb)
	deptSvc := NewDeptService(deptRepo, testLockerFactory{}, validator.New())
	userSvc := newImportUserService(t, gdb, nil)

	d1 := model.Dept{Name: "总部", Status: 1}
	gdb.Create(&d1)
	d2 := model.Dept{Name: "研发", ParentId: int(d1.ID), Status: 1}
	gdb.Create(&d2)
	d3 := model.Dept{Name: "后端", ParentId: int(d2.ID), Status: 1}
	gdb.Create(&d3)

	// 把总部挂到后端下会形成 3 跳环
	err := deptSvc.UpdateDept(context.Background(), &UpdateDeptReq{
		ID: d1.ID,
		CreateDeptReq: CreateDeptReq{
			Name:     "总部",
			ParentId: int(d3.ID),
			Status:   1,
		},
	})
	if err == nil || !strings.Contains(err.Error(), "循环") {
		t.Fatalf("expected cycle error, got %v", err)
	}

	// 缺失的父部门返回 DeptNotFound
	err = deptSvc.UpdateDept(context.Background(), &UpdateDeptReq{
		ID: d2.ID,
		CreateDeptReq: CreateDeptReq{
			Name:     "研发",
			ParentId: 999999,
			Status:   1,
		},
	})
	if err == nil || !strings.Contains(err.Error(), "部门不存在") {
		t.Fatalf("expected DeptNotFound, got %v", err)
	}

	// 模拟历史环数据，getDescendantDeptIDs 与 buildDeptPathMaps 必须正常终止
	cyclic := []model.Dept{
		{BaseModel: db.BaseModel{ID: 10}, Name: "A", ParentId: 11},
		{BaseModel: db.BaseModel{ID: 11}, Name: "B", ParentId: 10},
	}
	_, paths := buildDeptPathMaps(cyclic)
	if len(paths) != 0 {
		t.Fatalf("expected cyclic paths rejected, got %v", paths)
	}

	gdb.Model(&model.Dept{}).Where("id = ?", d1.ID).Update("parent_id", d3.ID)
	desc := userSvc.getDescendantDeptIDs(context.Background(), d1.ID)
	if len(desc) != 3 {
		t.Fatalf("expected 3 unique dept IDs even with cycle, got %v", desc)
	}
}

func TestChangeUserStatusConcurrentRace(t *testing.T) {
	gdb := setupUserImportDB(t)
	svc := newImportUserService(t, gdb, nil)

	u1 := model.User{Username: "race1", Status: model.UserStatusEnabled}
	u2 := model.User{Username: "race2", Status: model.UserStatusEnabled}
	u1.SetPassword("Passw0rd")
	u2.SetPassword("Passw0rd")
	gdb.Create(&u1)
	gdb.Create(&u2)

	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		uid := u1.ID
		st := model.UserStatusDisabled
		if n%2 == 1 {
			uid = u2.ID
			st = model.UserStatusEnabled
		}
		wg.Add(1)
		go func(id uint, status int) {
			defer wg.Done()
			_ = svc.ChangeUserStatus(context.Background(), &db.ChangeStatus{ID: id, Status: status})
		}(uid, st)
	}
	wg.Wait()
}
