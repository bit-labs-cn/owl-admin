package repository

import (
	"context"
	"reflect"
	"testing"

	"bit-labs.cn/owl-admin/app/notification/model"
	"gorm.io/gorm"
)

func setupMessageAdminDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb := setupNotifyDB(t)
	if err := gdb.AutoMigrate(&model.NotifyType{}); err != nil {
		t.Fatalf("migrate notify type: %v", err)
	}
	// 消息列表会关联 admin_user 取发送人和接收人名称，这里建最小结构即可。
	if err := gdb.Exec(`CREATE TABLE IF NOT EXISTS admin_user (
		id integer PRIMARY KEY,
		nickname text,
		username text,
		deleted_at datetime
	)`).Error; err != nil {
		t.Fatalf("create admin_user: %v", err)
	}
	return gdb
}

func TestListMessagesIncludesRecipientNames(t *testing.T) {
	gdb := setupMessageAdminDB(t)
	repo := NewCatalogRepository(gdb)
	ctx := context.Background()

	users := []struct {
		id       uint
		nickname string
		username string
	}{
		{id: 1, nickname: "张三", username: "zhangsan"},
		{id: 2, nickname: "", username: "lisi"},
	}
	for _, u := range users {
		if err := gdb.Exec(
			"INSERT INTO admin_user (id, nickname, username, deleted_at) VALUES (?, ?, ?, NULL)",
			u.id, u.nickname, u.username,
		).Error; err != nil {
			t.Fatalf("create user %d: %v", u.id, err)
		}
	}

	msg := model.NotifyMessage{Kind: model.KindNotice, Title: "测试通知"}
	msg.ID = 700
	if err := gdb.Create(&msg).Error; err != nil {
		t.Fatalf("create message: %v", err)
	}
	rows := []model.NotifyRecipient{
		{MessageID: 700, UserID: 1, ReadStatus: model.ReadStatusUnread},
		{MessageID: 700, UserID: 2, ReadStatus: model.ReadStatusUnread},
		{MessageID: 700, UserID: 99, ReadStatus: model.ReadStatusUnread},
	}
	rows[0].ID = 2001
	rows[1].ID = 2002
	rows[2].ID = 2003
	if err := gdb.Create(&rows).Error; err != nil {
		t.Fatalf("create recipients: %v", err)
	}

	total, list, err := repo.ListMessages(ctx, MessageQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("total=%d len=%d; want 1 message", total, len(list))
	}
	want := []string{"张三", "lisi", "未知用户(99)"}
	if !reflect.DeepEqual(list[0].RecipientNames, want) {
		t.Fatalf("recipient names = %v; want %v", list[0].RecipientNames, want)
	}
}

func TestRetrieveUserMessagesIncludesRecipientNames(t *testing.T) {
	gdb := setupMessageAdminDB(t)
	repo := NewMessageRepository(gdb)
	ctx := context.Background()

	users := []struct {
		id       uint
		nickname string
		username string
	}{
		{id: 1, nickname: "张三", username: "zhangsan"},
		{id: 2, nickname: "", username: "lisi"},
	}
	for _, u := range users {
		if err := gdb.Exec(
			"INSERT INTO admin_user (id, nickname, username, deleted_at) VALUES (?, ?, ?, NULL)",
			u.id, u.nickname, u.username,
		).Error; err != nil {
			t.Fatalf("create user %d: %v", u.id, err)
		}
	}

	msg := model.NotifyMessage{Kind: model.KindNotice, Title: "我的消息测试"}
	msg.ID = 701
	if err := gdb.Create(&msg).Error; err != nil {
		t.Fatalf("create message: %v", err)
	}
	rows := []model.NotifyRecipient{
		{MessageID: 701, UserID: 1, ReadStatus: model.ReadStatusUnread},
		{MessageID: 701, UserID: 2, ReadStatus: model.ReadStatusUnread},
	}
	rows[0].ID = 2101
	rows[1].ID = 2102
	if err := gdb.Create(&rows).Error; err != nil {
		t.Fatalf("create recipients: %v", err)
	}

	total, list, err := repo.RetrieveUserMessages(ctx, 1, 0, nil, "", 1, 10)
	if err != nil {
		t.Fatalf("retrieve user messages: %v", err)
	}
	if total != 1 || len(list) != 1 {
		t.Fatalf("total=%d len=%d; want 1 message", total, len(list))
	}
	want := []string{"张三", "lisi"}
	if !reflect.DeepEqual(list[0].RecipientNames, want) {
		t.Fatalf("recipient names = %v; want %v", list[0].RecipientNames, want)
	}
}
