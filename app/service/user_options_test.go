package service

import (
	"context"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestListUserOptionsTenantAndStatus(t *testing.T) {
	if err := utils.InitSnowFlakeWorker(1, 1); err != nil {
		t.Fatal(err)
	}
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	rw, err := tenant.NewAdminRewriter("public", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := gdb.Use(tenant.NewPlugin(rw)); err != nil {
		t.Fatal(err)
	}
	maintDB := tenant.Maintenance(gdb)
	if err := maintDB.AutoMigrate(&model.User{}, &model.TenantUser{}); err != nil {
		t.Fatal(err)
	}
	u1 := model.User{Username: "alice", Nickname: "爱丽丝", Status: model.UserStatusEnabled}
	u2 := model.User{Username: "bob", Nickname: "鲍勃", Status: model.UserStatusDisabled}
	u3 := model.User{Username: "carol", Nickname: "卡罗尔", Status: model.UserStatusEnabled}
	for _, u := range []*model.User{&u1, &u2, &u3} {
		if err := maintDB.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}
	links := []model.TenantUser{
		{TenantID: "t1", UserID: u1.ID, Status: 1},
		{TenantID: "t1", UserID: u2.ID, Status: 1},
		{TenantID: "t2", UserID: u3.ID, Status: 1},
	}
	for i := range links {
		if err := maintDB.Create(&links[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	svc := &UserService{db: gdb}
	opts, err := svc.ListUserOptions(tenant.WithID(context.Background(), "t1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(opts) != 1 || opts[0].ID != u1.ID || opts[0].Username != "alice" || opts[0].Nickname != "爱丽丝" {
		t.Fatalf("expected only enabled tenant t1 user alice, got %+v", opts)
	}
}
