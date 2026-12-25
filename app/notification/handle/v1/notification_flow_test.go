package v1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"
	"time"

	admin "bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/notification/model"
	"bit-labs.cn/owl-admin/app/notification/repository"
	"bit-labs.cn/owl-admin/app/notification/service"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type notificationFixture struct {
	db  *gorm.DB
	svc *service.NotificationService
	hub *service.Hub
}

func setupNotificationFixture(t *testing.T) notificationFixture {
	t.Helper()
	if err := utils.InitSnowFlakeWorker(1, 3); err != nil {
		t.Fatal(err)
	}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent), DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(&admin.User{}, &model.NotifyType{}, &model.NotifyTemplate{}, &model.NotifyMessage{}, &model.NotifyRecipient{}, &model.NotifyDelivery{}, &model.NotifySchedule{}, &model.NotifyAnnouncement{}, &model.NotifyAnnouncementState{}); err != nil {
		t.Fatal(err)
	}
	user := admin.User{Username: "test", Status: admin.UserStatusEnabled}
	user.ID = 7
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	rw, err := tenant.NewRewriter("public", []string{"notification_message", "notification_recipient", "notification_delivery", "notification_schedule", "notification_announcement", "notification_announcement_state"}, []string{"admin_user", "notification_template", "notification_type"})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Use(tenant.NewPlugin(rw)); err != nil {
		t.Fatal(err)
	}
	hub := service.NewHub(nil)
	svc := service.NewNotificationService(db, nil, repository.NewMessageRepository(db), repository.NewAnnouncementRepository(db), repository.NewCatalogRepository(db), nil, hub, nil)
	return notificationFixture{db: db.WithContext(tenant.WithID(t.Context(), "qa")), svc: svc, hub: hub}
}

// 仅在内存中调用真实处理器，不接入外部队列或当前开发库。
func invokeNotification(t *testing.T, handler gin.HandlerFunc, method, path, body string, wantSuccess bool, params ...gin.Param) json.RawMessage {
	t.Helper()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequestWithContext(tenant.WithID(t.Context(), "qa"), method, path, bytes.NewBufferString(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = params
	ctx.Set("user_id", uint(7))
	handler(ctx)
	var result struct {
		Success *bool
		Data    json.RawMessage
		Msg     string
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil || recorder.Code >= 500 || result.Success == nil || *result.Success != wantSuccess {
		t.Fatalf("%s %s: HTTP %d, %s (%v)", method, path, recorder.Code, recorder.Body.String(), err)
	}
	t.Logf("%s %s success=%t", method, path, wantSuccess)
	return result.Data
}

func TestInboxExplicitSelection(t *testing.T) {
	f := setupNotificationFixture(t)
	h := NewMessageHandle(f.svc, f.hub)
	const first = 9007199254740993
	for i := range 3 {
		row := model.NotifyRecipient{UserID: 7, MessageID: uint(101 + i), ReadStatus: model.ReadStatusUnread}
		row.ID = first + uint(i)
		if i == 2 {
			row.UserID = 8
		}
		if err := f.db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	verify := func(want ...int) {
		t.Helper()
		var rows []model.NotifyRecipient
		if err := f.db.Order("id").Find(&rows).Error; err != nil || len(rows) != len(want) {
			t.Fatalf("rows: %v %d", err, len(rows))
		}
		for i, row := range rows {
			if row.ReadStatus != want[i] || (row.ReadAt != nil) != (want[i] == model.ReadStatusRead) {
				t.Fatalf("recipient %d state %d", i, row.ReadStatus)
			}
		}
	}
	const path = "/notify/my/inbox/read"
	const unread, read = model.ReadStatusUnread, model.ReadStatusRead
	for _, body := range []string{`{}`, `{"ids":null}`, `{"ids":[]}`, `{"ids":[0]}`, `{"ids":["bad"]}`, `{"ids":[1.5]}`, `{"ids":["9007199254740993",-1]}`} {
		invokeNotification(t, h.Read, "POST", path, body, false)
		verify(unread, unread, unread)
	}
	invokeNotification(t, h.Read, "POST", path, `{"ids":[9007199254740993,"9007199254740995"]}`, true)
	verify(read, unread, unread)
	invokeNotification(t, h.Read, "POST", path, `{"ids":["9007199254740993"]}`, true)
	verify(read, unread, unread)
	invokeNotification(t, h.ReadAll, "POST", path+"-all", "{}", true)
	verify(read, read, unread)
}

func TestTodoLifecycle(t *testing.T) {
	f := setupNotificationFixture(t)
	h := NewMessageHandle(f.svc, f.hub)
	msg := model.NotifyMessage{Kind: model.KindTodo, Title: "回归", BizKey: "qa.todo"}
	if err := repository.NewMessageRepository(f.db).CreateDirect(f.db.Statement.Context, nil, &msg, []uint{7}); err != nil {
		t.Fatal(err)
	}
	var row model.NotifyRecipient
	if err := f.db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	id := gin.Param{Key: "id", Value: fmt.Sprint(row.ID)}
	for _, step := range []struct {
		fn     gin.HandlerFunc
		action string
		status int
	}{{h.Done, "done", model.TodoStatusDone}, {h.Reopen, "reopen", model.TodoStatusPending}} {
		invokeNotification(t, step.fn, "POST", "/notify/my/todos/:id/"+step.action, "{}", true, id)
		var actual model.NotifyRecipient
		if err := f.db.First(&actual, row.ID).Error; err != nil || actual.TodoStatus != step.status {
			t.Fatalf("%s %v status=%d", step.action, err, actual.TodoStatus)
		}
	}
	invokeNotification(t, h.Complete, "POST", "/notify/my/todos/done", `{"bizKey":"qa.todo"}`, true)
	if err := f.db.First(&row, row.ID).Error; err != nil || row.TodoStatus != model.TodoStatusDone {
		t.Fatalf("complete %v", err)
	}
	invokeNotification(t, NewMessageAdminHandle(f.svc).Detail, "GET", "/notify/messages/:id", "", true, gin.Param{Key: "id", Value: fmt.Sprint(msg.ID)})
	invokeNotification(t, NewDeliveryHandle(f.svc).Detail, "GET", "/notify/deliveries/:messageId", "", true, gin.Param{Key: "messageId", Value: fmt.Sprint(msg.ID)})
	invokeNotification(t, h.Delete, "DELETE", "/notify/my/inbox/:id", "", true, id)
	var count int64
	if err := f.db.Model(&model.NotifyRecipient{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("delete %v count=%d", err, count)
	}
}

func TestAnnouncementLifecycle(t *testing.T) {
	f := setupNotificationFixture(t)
	h := NewAnnouncementHandle(f.svc)
	const path = "/notify/announcements"
	invokeNotification(t, h.Create, "POST", path, `{"title":"测试公告","content":"仅内存"}`, true)
	var ann model.NotifyAnnouncement
	if err := f.db.First(&ann).Error; err != nil {
		t.Fatal(err)
	}
	id := gin.Param{Key: "id", Value: fmt.Sprint(ann.ID)}
	ann.Title = "编辑公告"
	data, err := json.Marshal(ann)
	if err != nil {
		t.Fatal(err)
	}
	invokeNotification(t, h.Update, "PUT", path+"/:id", string(data), true, id)
	verify := func(status int) {
		t.Helper()
		var actual model.NotifyAnnouncement
		if err := json.Unmarshal(invokeNotification(t, h.Detail, "GET", path+"/:id", "", true, id), &actual); err != nil || actual.Title != ann.Title || actual.Status != status {
			t.Fatalf("detail %v, status=%d", err, actual.Status)
		}
	}
	invokeNotification(t, h.Offline, "POST", path+"/:id/offline", "{}", true, id)
	verify(model.AnnouncementStatusOffline)
	invokeNotification(t, h.Publish, "POST", path+"/:id/publish", "{}", true, id)
	verify(model.AnnouncementStatusPublished)
	invokeNotification(t, h.Dismiss, "POST", "/notify/my/announcements/:id/dismiss", "{}", true, id)
	var summary repository.AnnouncementReadView
	if err := json.Unmarshal(invokeNotification(t, h.ReadState, "GET", path+"/:id/read-state", "", true, id), &summary); err != nil || summary.ReadCount != 1 || summary.DismissedCount != 1 {
		t.Fatalf("read state %v %+v", err, summary)
	}
	invokeNotification(t, h.Delete, "DELETE", path+"/:id", "", true, id)
	var count int64
	if err := f.db.Model(&model.NotifyAnnouncement{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("delete %v count=%d", err, count)
	}
}

func TestScheduleCancellation(t *testing.T) {
	f := setupNotificationFixture(t)
	h := NewScheduleHandle(f.svc)
	payload := fmt.Sprintf(`{"planAt":%q,"title":"计划发送","content":"仅内存","channels":["inapp"],"userIds":["7"]}`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	invokeNotification(t, NewSendHandle(f.svc).Send, "POST", "/notify/messages", payload, true)
	var row model.NotifySchedule
	if err := f.db.First(&row).Error; err != nil || row.Status != model.ScheduleStatusPending {
		t.Fatalf("pending: %v", err)
	}
	id := gin.Param{Key: "id", Value: fmt.Sprint(row.ID)}
	const path = "/notify/schedules/:id/"
	invokeNotification(t, h.Cancel, "POST", path+"cancel", "{}", true, id)
	invokeNotification(t, h.Cancel, "POST", path+"cancel", "{}", false, id)
	invokeNotification(t, h.SendNow, "POST", path+"send-now", "{}", false, id)
	invokeNotification(t, h.Retry, "POST", path+"retry", "{}", false, id)
	if err := f.db.First(&row, row.ID).Error; err != nil || row.Status != model.ScheduleStatusCanceled {
		t.Fatalf("cancel %v", err)
	}
}

func TestDeliveredNotificationCannotRetry(t *testing.T) {
	f := setupNotificationFixture(t)
	item := model.NotifyDelivery{MessageID: 42, UserID: 7, Status: model.DeliveryStatusSuccess, Attempts: 1}
	if err := f.db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	invokeNotification(t, NewDeliveryHandle(f.svc).Retry, "POST", "/notify/deliveries/:id/retry", "{}", false, gin.Param{Key: "id", Value: fmt.Sprint(item.ID)})
	var got model.NotifyDelivery
	if err := f.db.First(&got, item.ID).Error; err != nil || got.Attempts != item.Attempts || got.Status != model.DeliveryStatusSuccess {
		t.Fatalf("unexpected delivery state after rejected retry: %v", err)
	}
}
