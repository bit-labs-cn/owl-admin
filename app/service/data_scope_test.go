package service

import (
	"context"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func roleGrant(status, dataScope int, deptIDs ...uint) model.Role {
	role := model.Role{Status: status, DataScope: dataScope}
	for _, id := range deptIDs {
		role.ScopeDepts = append(role.ScopeDepts, model.Dept{BaseModel: db.BaseModel{ID: id}})
	}
	return role
}

func deptNode(id, parent uint) model.Dept {
	return model.Dept{BaseModel: db.BaseModel{ID: id}, ParentId: int(parent)}
}

func TestMergeDataScope(t *testing.T) {
	tree := []model.Dept{deptNode(1, 0), deptNode(2, 1), deptNode(3, 2)}

	cases := []struct {
		name        string
		userID      uint
		roles       []model.Role
		userDepts   []uint
		wantAll     bool
		wantSelf    bool
		wantDeptIDs []uint
	}{
		{
			name:     "没有角色只能看自己",
			userID:   9,
			wantSelf: true,
		},
		{
			name:     "未指定按全部数据",
			userID:   9,
			roles:    []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeUnspecified)},
			wantAll:  true,
			wantSelf: false,
		},
		{
			name:    "全部数据不限制",
			userID:  9,
			roles:   []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeAll)},
			wantAll: true,
		},
		{
			name:        "自定义部门不带下级",
			userID:      9,
			roles:       []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeCustom, 1)},
			wantDeptIDs: []uint{1},
		},
		{
			name:        "自定义部门一个都没勾则看不到",
			userID:      9,
			roles:       []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeCustom)},
			wantDeptIDs: nil,
		},
		{
			name:        "本部门不含下级",
			userID:      9,
			roles:       []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeDept)},
			userDepts:   []uint{2},
			wantDeptIDs: []uint{2},
		},
		{
			name:        "本部门及下级",
			userID:      9,
			roles:       []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeDeptAndChild)},
			userDepts:   []uint{2},
			wantDeptIDs: []uint{2, 3},
		},
		{
			name:     "仅本人",
			userID:   9,
			roles:    []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeSelf)},
			wantSelf: true,
		},
		{
			name:        "部门与仅本人取并集",
			userID:      9,
			roles:       []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeDept), roleGrant(model.RoleStatusEnabled, model.DataScopeSelf)},
			userDepts:   []uint{2},
			wantSelf:    true,
			wantDeptIDs: []uint{2},
		},
		{
			name:     "停用的全部数据不参与，只剩仅本人",
			userID:   9,
			roles:    []model.Role{roleGrant(0, model.DataScopeAll), roleGrant(model.RoleStatusEnabled, model.DataScopeSelf)},
			wantSelf: true,
			wantAll:  false,
		},
		{
			name:    "任一启用角色是全部数据则不限制",
			userID:  9,
			roles:   []model.Role{roleGrant(model.RoleStatusEnabled, model.DataScopeSelf), roleGrant(model.RoleStatusEnabled, model.DataScopeAll)},
			wantAll: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mergeDataScope(tc.userID, tc.roles, tc.userDepts, tree)
			if got.Unrestricted != tc.wantAll {
				t.Fatalf("unrestricted=%v want %v", got.Unrestricted, tc.wantAll)
			}
			if got.IncludeSelf != tc.wantSelf {
				t.Fatalf("includeSelf=%v want %v", got.IncludeSelf, tc.wantSelf)
			}
			if len(got.DeptIDs) != len(tc.wantDeptIDs) {
				t.Fatalf("depts=%v want %v", got.DeptIDs, tc.wantDeptIDs)
			}
			for i := range tc.wantDeptIDs {
				if got.DeptIDs[i] != tc.wantDeptIDs[i] {
					t.Fatalf("depts=%v want %v", got.DeptIDs, tc.wantDeptIDs)
				}
			}
		})
	}
}

func TestResolveSuperAdmin(t *testing.T) {
	scope, err := NewDataScopeService(nil).Resolve(context.Background(), &model.User{
		BaseModel:    db.BaseModel{ID: 1},
		IsSuperAdmin: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !scope.Unrestricted || scope.UserID != 1 {
		t.Fatalf("scope=%+v", scope)
	}
}

func TestDataScopeAllowsDept(t *testing.T) {
	scope := DataScope{UserID: 9, DeptIDs: []uint{2, 5}, IncludeSelf: true}
	if !scope.AllowsDept(2) || !scope.AllowsDept(5) {
		t.Fatal("范围内部门应允许")
	}
	if scope.AllowsDept(7) {
		t.Fatal("范围外部门应拒绝")
	}
	if scope.AllowsDept(0) {
		t.Fatal("空部门应拒绝")
	}
	if !(DataScope{Unrestricted: true}).AllowsDept(0) {
		t.Fatal("不限制时应允许任意部门")
	}
}

func TestApplyUserColumn(t *testing.T) {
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
	if err := gdb.AutoMigrate(&model.User{}, &model.Dept{}, &model.LoginLog{}); err != nil {
		t.Fatal(err)
	}

	dept := model.Dept{Name: "运营"}
	if err := gdb.Create(&dept).Error; err != nil {
		t.Fatal(err)
	}
	inDept := model.User{Username: "in", Depts: []model.Dept{dept}}
	self := model.User{Username: "self"}
	other := model.User{Username: "other"}
	for _, user := range []*model.User{&inDept, &self, &other} {
		if err := gdb.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}

	logs := []model.LoginLog{
		{Ip: "1.1.1.1", UserId: int(inDept.ID), UserName: "in"},
		{Ip: "2.2.2.2", UserId: int(self.ID), UserName: "self"},
		{Ip: "3.3.3.3", UserId: int(other.ID), UserName: "other"},
	}
	for n := range logs {
		if err := gdb.Create(&logs[n]).Error; err != nil {
			t.Fatal(err)
		}
	}

	scope := DataScope{UserID: self.ID, DeptIDs: []uint{dept.ID}, IncludeSelf: true}
	var list []model.LoginLog
	if err := scope.ApplyUserColumn(gdb.Model(&model.LoginLog{}), "user_id").Order("ip asc").Find(&list).Error; err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %d logs, want dept member and self", len(list))
	}

	selfOnly := DataScope{UserID: self.ID, IncludeSelf: true}
	var mine []model.LoginLog
	if err := selfOnly.ApplyUserColumn(gdb.Model(&model.LoginLog{}), "user_id").Find(&mine).Error; err != nil {
		t.Fatal(err)
	}
	if len(mine) != 1 || mine[0].UserId != int(self.ID) {
		t.Fatalf("self scope got %+v", mine)
	}

	var none []model.LoginLog
	if err := (DataScope{}).ApplyUserColumn(gdb.Model(&model.LoginLog{}), "user_id").Find(&none).Error; err != nil {
		t.Fatal(err)
	}
	if len(none) != 0 {
		t.Fatalf("empty scope returned %d", len(none))
	}

	var all []model.LoginLog
	if err := (DataScope{Unrestricted: true}).ApplyUserColumn(gdb.Model(&model.LoginLog{}), "user_id").Find(&all).Error; err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("unrestricted returned %d", len(all))
	}
}

func TestVisibleUserIDs(t *testing.T) {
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
	if err := gdb.AutoMigrate(&model.User{}, &model.Dept{}); err != nil {
		t.Fatal(err)
	}

	dept := model.Dept{Name: "客服"}
	if err := gdb.Create(&dept).Error; err != nil {
		t.Fatal(err)
	}
	inDept := model.User{Username: "in", Depts: []model.Dept{dept}}
	other := model.User{Username: "other"}
	for _, user := range []*model.User{&inDept, &other} {
		if err := gdb.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}

	svc := NewDataScopeService(gdb)
	ids, err := svc.VisibleUserIDs(context.Background(), DataScope{UserID: 99, DeptIDs: []uint{dept.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ids[inDept.ID]; !ok || len(ids) != 1 {
		t.Fatalf("ids=%v want only in-dept user", ids)
	}

	unrestricted, err := svc.VisibleUserIDs(context.Background(), DataScope{Unrestricted: true})
	if err != nil {
		t.Fatal(err)
	}
	if unrestricted != nil {
		t.Fatal("unrestricted should return nil map")
	}
}

func TestDataScopeAllowsUser(t *testing.T) {
	scope := DataScope{UserID: 9, DeptIDs: []uint{2}, IncludeSelf: true}
	if !scope.AllowsUser(9, nil) {
		t.Fatal("本人应可见")
	}
	if !scope.AllowsUser(3, []uint{2, 8}) {
		t.Fatal("部门有交集应可见")
	}
	if scope.AllowsUser(3, []uint{8}) {
		t.Fatal("部门无交集且不是本人应拒绝")
	}

	empty := DataScope{UserID: 9}
	if empty.AllowsUser(9, nil) {
		t.Fatal("空自定义范围连本人也不该看见")
	}
}

func TestApplyUsers(t *testing.T) {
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
	if err := gdb.AutoMigrate(&model.User{}, &model.Dept{}); err != nil {
		t.Fatal(err)
	}

	dept := model.Dept{Name: "研发"}
	if err := gdb.Create(&dept).Error; err != nil {
		t.Fatal(err)
	}
	inDept := model.User{Username: "in", Depts: []model.Dept{dept}}
	self := model.User{Username: "self"}
	other := model.User{Username: "other"}
	for _, user := range []*model.User{&inDept, &self, &other} {
		if err := gdb.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}

	scope := DataScope{UserID: self.ID, DeptIDs: []uint{dept.ID}, IncludeSelf: true}
	var list []model.User
	if err := scope.ApplyUsers(gdb.Model(&model.User{})).Order("id asc").Find(&list).Error; err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %d users, want in-dept and self", len(list))
	}

	var none []model.User
	if err := (DataScope{}).ApplyUsers(gdb.Model(&model.User{})).Find(&none).Error; err != nil {
		t.Fatal(err)
	}
	if len(none) != 0 {
		t.Fatalf("empty scope returned %d", len(none))
	}
}
