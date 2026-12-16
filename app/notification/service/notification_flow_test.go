package service

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	adminmodel "bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/notification/contract"
	"bit-labs.cn/owl-admin/app/notification/model"
	"bit-labs.cn/owl-admin/app/notification/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	eventProvider "bit-labs.cn/owl/provider/event"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func setupNotifyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	_ = utils.InitSnowFlakeWorker(1, 3)
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger:                                   logger.Default.LogMode(logger.Silent),
		DisableForeignKeyConstraintWhenMigrating: true,
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := gdb.AutoMigrate(
		&adminmodel.User{},
		&model.NotifyType{},
		&model.NotifyTemplate{},
		&model.NotifyMessage{},
		&model.NotifyRecipient{},
		&model.NotifyDelivery{},
		&model.NotifySchedule{},
		&model.NotifyAnnouncement{},
		&eventProvider.OutboxEvent{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	rw, err := tenant.NewRewriter("public", []string{
		"notification_message",
		"notification_recipient",
		"notification_delivery",
		"notification_schedule",
		"notification_type",
		"notification_template",
		"notification_announcement",
	}, []string{"admin_user", "owl_outbox_events"})
	if err != nil {
		t.Fatalf("new rewriter: %v", err)
	}
	if err := gdb.Use(tenant.NewPlugin(rw)); err != nil {
		t.Fatalf("register tenant plugin: %v", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	return gdb
}

func newTestNotificationService(t *testing.T, gdb *gorm.DB) *NotificationService {
	t.Helper()
	driver := eventProvider.NewMemoryDriver()
	relay := eventProvider.NewRelay(gdb, driver, nil)
	bus := eventProvider.NewBus(gdb, driver, relay, "test", nil)
	hub := NewHub(nil)
	return NewNotificationService(
		gdb,
		bus,
		repository.NewMessageRepository(gdb),
		repository.NewAnnouncementRepository(gdb),
		repository.NewCatalogRepository(gdb),
		nil,
		hub,
		nil,
	)
}

type stubChannelSender struct {
	code  string
	calls atomic.Int32
}

func (s *stubChannelSender) ChannelCode() string { return s.code }
func (s *stubChannelSender) Send(_ context.Context, _ *contract.ChannelRequest) error {
	s.calls.Add(1)
	return nil
}

func TestSendDirectDedupByBizKeyEmptyKeyAndTenantScope(t *testing.T) {
	gdb := setupNotifyTestDB(t)
	svc := newTestNotificationService(t, gdb)

	t1 := tenant.WithID(context.Background(), "t1")
	t2 := tenant.WithID(context.Background(), "t2")

	// 1) 同租户并发同 bizKey 只能落库 1 条
	var wg sync.WaitGroup
	for n := 0; n < 4; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := svc.SendDirect(t1, &contract.DirectMessage{
				Kind:    model.KindNotice,
				Title:   "重复测试",
				Content: "hello",
				BizKey:  "order:100",
				UserIDs: []uint{1},
			})
			if err != nil {
				t.Errorf("SendDirect concurrent err: %v", err)
			}
		}()
	}
	wg.Wait()

	var t1Count int64
	gdb.WithContext(t1).Model(&model.NotifyMessage{}).Where("biz_key = ?", "order:100").Count(&t1Count)
	if t1Count != 1 {
		t.Fatalf("t1 count = %d; want 1", t1Count)
	}

	// 2) 不同租户使用相同 bizKey 各自允许发送 1 条
	if err := svc.SendDirect(t2, &contract.DirectMessage{
		Kind:    model.KindNotice,
		Title:   "跨租户同键",
		Content: "hello",
		BizKey:  "order:100",
		UserIDs: []uint{2},
	}); err != nil {
		t.Fatal(err)
	}
	var t2Count int64
	gdb.WithContext(t2).Model(&model.NotifyMessage{}).Where("biz_key = ?", "order:100").Count(&t2Count)
	if t2Count != 1 {
		t.Fatalf("t2 count = %d; want 1", t2Count)
	}

	// 3) 空 bizKey 允许发送多条普通通知
	for n := 0; n < 2; n++ {
		if err := svc.SendDirect(t1, &contract.DirectMessage{
			Kind:    model.KindNotice,
			Title:   "普通通知",
			Content: "hi",
			UserIDs: []uint{1},
		}); err != nil {
			t.Fatal(err)
		}
	}
	var emptyKeyCount int64
	gdb.WithContext(t1).Model(&model.NotifyMessage{}).Where("biz_key = ''").Count(&emptyKeyCount)
	if emptyKeyCount != 2 {
		t.Fatalf("empty bizKey count = %d; want 2", emptyKeyCount)
	}
}

func TestRegisteredCustomChannelFlowsThroughPlanAndDelivery(t *testing.T) {
	gdb := setupNotifyTestDB(t)
	svc := newTestNotificationService(t, gdb)
	sender := &stubChannelSender{code: model.ChannelSMS}
	svc.RegisterChannel(sender)

	ctx := tenant.WithID(context.Background(), "t1")
	caps := svc.ChannelCapabilities(ctx)
	var smsConnected bool
	for _, c := range caps {
		if c.Code == model.ChannelSMS {
			smsConnected = c.Connected && c.Enabled
		}
	}
	if !smsConnected {
		t.Fatalf("expected sms channel connected in capabilities: %+v", caps)
	}

	if err := svc.SendDirect(ctx, &contract.DirectMessage{
		Kind:     model.KindNotice,
		Title:    "短信渠道验证",
		Content:  "内容",
		Channels: []string{model.ChannelSMS},
		UserIDs:  []uint{1},
	}); err != nil {
		t.Fatal(err)
	}
	var del model.NotifyDelivery
	if err := gdb.WithContext(ctx).Where("channel = ?", model.ChannelSMS).First(&del).Error; err != nil {
		t.Fatal(err)
	}
	if del.Status != model.DeliveryStatusPending {
		t.Fatalf("expected pending delivery for registered sms sender, got %d (%s)", del.Status, del.LastError)
	}
	if err := svc.DeliverChannel(ctx, del.ID); err != nil {
		t.Fatal(err)
	}
	if sender.calls.Load() != 1 {
		t.Fatalf("expected 1 sender call, got %d", sender.calls.Load())
	}
}

func TestWorkerStartStopIdempotentAndWaitsExit(t *testing.T) {
	gdb := setupNotifyTestDB(t)
	svc := newTestNotificationService(t, gdb)
	w := NewWorker(svc)
	w.Start()
	w.Start() // 幂等
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := w.StopWithContext(ctx); err != nil {
		t.Fatalf("StopWithContext err = %v", err)
	}
	// Stop 后允许再次启动并停止
	w.Start()
	w.Stop()
}
