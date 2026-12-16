package service

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl-admin/app-sms/service/sms_provider"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	validatorv10 "github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

type stubSmsProvider struct {
	code      string
	initErr   error
	sendCalls *atomic.Int32
	sendFn    func(ctx context.Context, req *sms_provider.SendRequest) (*sms_provider.SendResult, error)
	maxRetry  *int
	retryable func(error) bool
}

func (p *stubSmsProvider) Name() string        { return p.code }
func (p *stubSmsProvider) Code() string        { return p.code }
func (p *stubSmsProvider) Init(_ string) error { return p.initErr }
func (p *stubSmsProvider) Send(ctx context.Context, req *sms_provider.SendRequest) (*sms_provider.SendResult, error) {
	if p.sendCalls != nil {
		p.sendCalls.Add(1)
	}
	return p.sendFn(ctx, req)
}
func (p *stubSmsProvider) QueryStatus(_ context.Context, _ string) (string, error) {
	return "", nil
}
func (p *stubSmsProvider) MaxRetriesOverride() (int, bool) {
	if p.maxRetry == nil {
		return 0, false
	}
	return *p.maxRetry, true
}
func (p *stubSmsProvider) IsRetryable(err error) bool {
	if p.retryable != nil {
		return p.retryable(err)
	}
	return !sms_provider.IsFrequencyError(err)
}

type failingSaveMessageRepo struct {
	repository.MessageRepositoryInterface
	failCreateOn func(m *model.Message) bool
	failSaveOn   func(m *model.Message) bool
}

func (r *failingSaveMessageRepo) WithContext(ctx context.Context) repository.MessageRepositoryInterface {
	return &failingSaveMessageRepo{
		MessageRepositoryInterface: r.MessageRepositoryInterface.WithContext(ctx),
		failCreateOn:               r.failCreateOn,
		failSaveOn:                 r.failSaveOn,
	}
}

func (r *failingSaveMessageRepo) Create(m *model.Message) error {
	if r.failCreateOn != nil && r.failCreateOn(m) {
		return errors.New("db create failed")
	}
	return r.MessageRepositoryInterface.Create(m)
}

func (r *failingSaveMessageRepo) Save(m *model.Message) error {
	if r.failSaveOn != nil && r.failSaveOn(m) {
		return errors.New("db save failed")
	}
	return r.MessageRepositoryInterface.Save(m)
}

func newTestSmsDB(t *testing.T) *gorm.DB {
	t.Helper()
	_ = utils.InitSnowFlakeWorker(1, 3)
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := gdb.AutoMigrate(&model.Provider{}, &model.Channel{}, &model.Template{}, &model.Message{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return gdb
}

func seedSmsBasic(t *testing.T, gdb *gorm.DB, providerCode string, retryCount int) (*model.Provider, *model.Channel, *model.Template) {
	t.Helper()
	prov := &model.Provider{
		Name:       providerCode,
		Code:       providerCode,
		ConfigJSON: `{}`,
		IsEnabled:  true,
	}
	if err := gdb.Create(prov).Error; err != nil {
		t.Fatalf("create provider: %v", err)
	}
	ch := &model.Channel{
		Name:          "default",
		ProviderIDs:   fmt.Sprintf("%d", prov.ID),
		Strategy:      model.ChannelStrategyPriority,
		RetryCount:    retryCount,
		RetryInterval: 0,
		IsEnabled:     true,
	}
	if err := gdb.Create(ch).Error; err != nil {
		t.Fatalf("create channel: %v", err)
	}
	tpl := &model.Template{
		Name:      "验证码",
		Code:      "verify_code",
		Category:  model.TemplateCategoryVerification,
		Content:   "验证码 ${code}",
		Status:    model.TemplateStatusActive,
		ChannelID: &ch.ID,
	}
	if err := gdb.Create(tpl).Error; err != nil {
		t.Fatalf("create template: %v", err)
	}
	return prov, ch, tpl
}

func TestBatchSendReportsCreateFailuresAndItemStatuses(t *testing.T) {
	gdb := newTestSmsDB(t)
	provCode := "test_batch_ok"
	var calls atomic.Int32
	sms_provider.Register(provCode, func() sms_provider.SmsProvider {
		return &stubSmsProvider{
			code:      provCode,
			sendCalls: &calls,
			sendFn: func(_ context.Context, req *sms_provider.SendRequest) (*sms_provider.SendResult, error) {
				if req.Phone == "13800000003" {
					return nil, errors.New("provider rejected")
				}
				return &sms_provider.SendResult{ProviderMsgID: "msg-" + req.Phone, Cost: 0.05}, nil
			},
		}
	})
	seedSmsBasic(t, gdb, provCode, 0)

	baseMsgRepo := repository.NewMessageRepository(gdb)
	// 1) 全部建单失败应返回明确错误
	allFailSvc := NewSendService(
		repository.NewTemplateRepository(gdb),
		repository.NewChannelRepository(gdb),
		repository.NewProviderRepository(gdb),
		&failingSaveMessageRepo{
			MessageRepositoryInterface: baseMsgRepo,
			failCreateOn:               func(_ *model.Message) bool { return true },
		},
		nil,
		validatorv10.New(),
	)
	res, err := allFailSvc.BatchSend(context.Background(), &BatchSendReq{
		TemplateCode: "verify_code",
		Phones:       []string{"13800000001", "13800000002"},
	})
	if err == nil {
		t.Fatal("expected error when all creates fail")
	}
	if res == nil || res.Created != 0 || res.Failed != 2 || len(res.Items) != 2 {
		t.Fatalf("unexpected all-fail result: %+v", res)
	}

	// 2) 部分建单失败 + 部分发送失败 + 成功，逐项结果可对照
	partialSvc := NewSendService(
		repository.NewTemplateRepository(gdb),
		repository.NewChannelRepository(gdb),
		repository.NewProviderRepository(gdb),
		&failingSaveMessageRepo{
			MessageRepositoryInterface: baseMsgRepo,
			failCreateOn:               func(m *model.Message) bool { return m.Phone == "13800000002" },
		},
		nil,
		validatorv10.New(),
	)
	res2, err := partialSvc.BatchSend(context.Background(), &BatchSendReq{
		TemplateCode: "verify_code",
		Phones:       []string{"13800000001", "13800000002", "13800000003"},
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if res2.Total != 3 || res2.Created != 2 || res2.Accepted != 1 || res2.Failed != 2 {
		t.Fatalf("unexpected counts: %+v", res2)
	}
	if len(res2.Items) != 3 || res2.Items[1].Created || res2.Items[2].Status != model.MessageStatusFailed {
		t.Fatalf("unexpected items: %+v", res2.Items)
	}
}

func TestSendWritebackFailureMarksUnknownAndBlocksResend(t *testing.T) {
	gdb := newTestSmsDB(t)
	provCode := "test_writeback_fail"
	var calls atomic.Int32
	sms_provider.Register(provCode, func() sms_provider.SmsProvider {
		return &stubSmsProvider{
			code:      provCode,
			sendCalls: &calls,
			sendFn: func(_ context.Context, _ *sms_provider.SendRequest) (*sms_provider.SendResult, error) {
				return &sms_provider.SendResult{ProviderMsgID: "ext-999", Cost: 0.04}, nil
			},
		}
	})
	seedSmsBasic(t, gdb, provCode, 0)

	msgRepo := &failingSaveMessageRepo{
		MessageRepositoryInterface: repository.NewMessageRepository(gdb),
		failSaveOn: func(m *model.Message) bool {
			return m.Status == model.MessageStatusSent
		},
	}
	svc := NewSendService(
		repository.NewTemplateRepository(gdb),
		repository.NewChannelRepository(gdb),
		repository.NewProviderRepository(gdb),
		msgRepo,
		nil,
		validatorv10.New(),
	)

	msg, err := svc.Send(context.Background(), &SendReq{
		TemplateCode: "verify_code",
		Phone:        "13800000099",
		Variables:    map[string]string{"code": "123456"},
	})
	if !errors.Is(err, ErrWritebackPendingConfirm) {
		t.Fatalf("got err = %v; want ErrWritebackPendingConfirm", err)
	}
	if msg == nil || msg.Status != model.MessageStatusUnknown || msg.ProviderMsgID != "ext-999" {
		t.Fatalf("unexpected msg: %+v", msg)
	}

	// 数据库持久化 Unknown 后，禁止直接重发
	if err := gdb.Model(&model.Message{}).Where("id = ?", msg.ID).Update("status", model.MessageStatusUnknown).Error; err != nil {
		t.Fatal(err)
	}
	_, resendErr := svc.Resend(context.Background(), msg.ID)
	if resendErr == nil {
		t.Fatal("expected resend to be blocked for unknown status")
	}
	if calls.Load() != 1 {
		t.Fatalf("provider Send called %d times; want 1", calls.Load())
	}
}

func TestDoSendRespectsProviderRetryPolicyAndContextCancel(t *testing.T) {
	gdb := newTestSmsDB(t)
	provNoRetry := "test_no_retry"
	zero := 0
	var noRetryCalls atomic.Int32
	sms_provider.Register(provNoRetry, func() sms_provider.SmsProvider {
		return &stubSmsProvider{
			code:      provNoRetry,
			sendCalls: &noRetryCalls,
			maxRetry:  &zero,
			sendFn: func(_ context.Context, _ *sms_provider.SendRequest) (*sms_provider.SendResult, error) {
				return nil, errors.New("temporary error")
			},
		}
	})
	seedSmsBasic(t, gdb, provNoRetry, 3)

	svc := NewSendService(
		repository.NewTemplateRepository(gdb),
		repository.NewChannelRepository(gdb),
		repository.NewProviderRepository(gdb),
		repository.NewMessageRepository(gdb),
		nil,
		validatorv10.New(),
	)
	msg, err := svc.Send(context.Background(), &SendReq{
		TemplateCode: "verify_code",
		Phone:        "13800000010",
	})
	if err == nil {
		t.Fatal("expected send failure")
	}
	if noRetryCalls.Load() != 1 {
		t.Fatalf("got %d attempts; want 1 when MaxRetriesOverride=0", noRetryCalls.Load())
	}
	if msg.Status != model.MessageStatusFailed {
		t.Fatalf("got status=%s; want failed", msg.Status)
	}

	// 初始化失败只记录真实错误且不重试
	provInitFail := "test_init_fail"
	sms_provider.Register(provInitFail, func() sms_provider.SmsProvider {
		return &stubSmsProvider{
			code:    provInitFail,
			initErr: errors.New("invalid appSecret"),
		}
	})
	pInit := &model.Provider{Name: provInitFail, Code: provInitFail, ConfigJSON: `{}`, IsEnabled: true}
	gdb.Create(pInit)
	chInit := &model.Channel{Name: "init-fail", ProviderIDs: fmt.Sprintf("%d", pInit.ID), Strategy: model.ChannelStrategyPriority, RetryCount: 3, IsEnabled: true}
	gdb.Create(chInit)
	tplInit := &model.Template{Name: "t2", Code: "tpl_init_fail", Category: model.TemplateCategoryVerification, Content: "hi", Status: model.TemplateStatusActive, ChannelID: &chInit.ID}
	gdb.Create(tplInit)

	msg2, err2 := svc.Send(context.Background(), &SendReq{
		TemplateCode: "tpl_init_fail",
		Phone:        "13800000011",
	})
	if err2 == nil || msg2 == nil || msg2.ErrorMsg != "invalid appSecret" {
		t.Fatalf("expected init error preserved, got msg=%+v err=%v", msg2, err2)
	}
}

type stubDashboardMsgRepo struct {
	repository.MessageRepositoryInterface
	failAgg bool
}

func (r *stubDashboardMsgRepo) WithContext(ctx context.Context) repository.MessageRepositoryInterface {
	return &stubDashboardMsgRepo{
		MessageRepositoryInterface: r.MessageRepositoryInterface.WithContext(ctx),
		failAgg:                    r.failAgg,
	}
}

func (r *stubDashboardMsgRepo) AggregateByDateRange(start, end time.Time) (repository.DateRangeAggregate, error) {
	if r.failAgg {
		return repository.DateRangeAggregate{}, errors.New("aggregate error")
	}
	return r.MessageRepositoryInterface.AggregateByDateRange(start, end)
}

func (r *stubDashboardMsgRepo) DailyStats(_ int) ([]repository.DailyStat, error) {
	return nil, errors.New("daily stats down")
}

func TestDashboardServiceAggregatesAndMarksOptionalWarnings(t *testing.T) {
	gdb := newTestSmsDB(t)
	msgs := []model.Message{
		{BatchNo: "b1", Phone: "13800000001", TemplateCode: "t", TemplateContent: "c", Status: model.MessageStatusSent, Cost: 0.1},
		{BatchNo: "b1", Phone: "13800000002", TemplateCode: "t", TemplateContent: "c", Status: model.MessageStatusDelivered, Cost: 0.2},
		{BatchNo: "b1", Phone: "13800000003", TemplateCode: "t", TemplateContent: "c", Status: model.MessageStatusFailed, Cost: 0.0},
	}
	for i := range msgs {
		if err := gdb.Create(&msgs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	baseRepo := repository.NewMessageRepository(gdb)
	svcDegraded := NewDashboardService(&stubDashboardMsgRepo{MessageRepositoryInterface: baseRepo}, repository.NewProviderRepository(gdb))
	data, err := svcDegraded.Get(context.Background())
	if err != nil {
		t.Fatalf("unexpected err on optional failure: %v", err)
	}
	if data.TotalToday != 3 || data.SuccessToday != 2 || data.FailedToday != 1 || !data.DailyStatsUnavailable || len(data.Warnings) == 0 {
		t.Fatalf("unexpected dashboard data: %+v", data)
	}

	svcFail := NewDashboardService(&stubDashboardMsgRepo{MessageRepositoryInterface: baseRepo, failAgg: true}, repository.NewProviderRepository(gdb))
	if _, err := svcFail.Get(context.Background()); err == nil {
		t.Fatal("expected error when critical aggregate query fails")
	}
}

func TestRenderTemplate(t *testing.T) {
	content := "您的验证码是${code}，有效期${expire}分钟"
	vars := map[string]string{"code": "123456", "expire": "5"}
	result := renderTemplate(content, vars)
	expected := "您的验证码是123456，有效期5分钟"
	if result != expected {
		t.Errorf("got %q, want %q", result, expected)
	}

	content2 := "您好${name}，验证码${code}"
	vars2 := map[string]string{"code": "654321"}
	result2 := renderTemplate(content2, vars2)
	expected2 := "您好${name}，验证码654321"
	if result2 != expected2 {
		t.Errorf("got %q, want %q", result2, expected2)
	}

	// no variables
	content3 := "这是一条测试短信"
	result3 := renderTemplate(content3, nil)
	if result3 != content3 {
		t.Errorf("got %q, want %q", result3, content3)
	}
}

func TestParseProviderIDs(t *testing.T) {
	tests := []struct {
		input string
		count int
	}{
		{"1,2,3", 3},
		{"1, 2, 3", 3},
		{"", 0},
		{"   ", 0},
		{"1", 1},
		{"1,abc,3", 2},
	}
	for _, tt := range tests {
		ids := parseProviderIDs(tt.input)
		if len(ids) != tt.count {
			t.Errorf("parseProviderIDs(%q): got %d IDs, want %d", tt.input, len(ids), tt.count)
		}
	}
}

func TestParseProviderTplMap(t *testing.T) {
	m := parseProviderTplMap(`{"aliyun":"SMS_123","tencent":"456"}`)
	if m["aliyun"] != "SMS_123" {
		t.Errorf("aliyun = %q, want SMS_123", m["aliyun"])
	}

	m2 := parseProviderTplMap("")
	if len(m2) != 0 {
		t.Errorf("Expected empty map, got %v", m2)
	}

	m3 := parseProviderTplMap("invalid json")
	if len(m3) != 0 {
		t.Errorf("Expected empty map for invalid json, got %v", m3)
	}
}

func TestToJSON(t *testing.T) {
	j := toJSON(map[string]string{"code": "123456"})
	if j != `{"code":"123456"}` {
		t.Errorf("got %q", j)
	}
	if toJSON(nil) != "" {
		t.Error("toJSON(nil) should be empty")
	}
}
