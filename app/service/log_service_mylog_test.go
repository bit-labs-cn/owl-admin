package service

import (
	"context"
	"testing"
	"time"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"github.com/glebarez/sqlite"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

func TestListMyLoginLogsOnlyReturnsCurrentUser(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := gdb.AutoMigrate(&model.LoginLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	repo := repository.NewLogRepository(gdb)
	now := time.Now()
	earlier := now.Add(-time.Hour)
	rows := []model.LoginLog{
		{UserId: 7, UserName: "me", Ip: "10.0.0.1", UserAgent: "Chrome", LoginTime: "2026-12-02 10:00:00", CreatedAt: &now},
		{UserId: 8, UserName: "other", Ip: "10.0.0.2", UserAgent: "Edge", LoginTime: "2026-12-02 09:00:00", CreatedAt: &earlier},
	}
	for i := range rows {
		if err := repo.SaveLoginLog(&rows[i]); err != nil {
			t.Fatalf("save log: %v", err)
		}
	}

	count, list, err := NewLogService(repo, nil, validatorv10.New()).ListMyLoginLogs(context.Background(), 7, 1, 20)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if count != 1 || len(list) != 1 {
		t.Fatalf("count=%d len=%d, want 1", count, len(list))
	}
	if list[0].UserId != 7 || list[0].Ip != "10.0.0.1" {
		t.Fatalf("unexpected row: %+v", list[0])
	}
}
