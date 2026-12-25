package v1

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"testing"

	"bit-labs.cn/owl-admin/app-sms/model"
	"bit-labs.cn/owl-admin/app-sms/repository"
	"bit-labs.cn/owl-admin/app-sms/service"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/utils"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-playground/validator/v10"
	"gorm.io/gorm"
)

type localLock struct{}

func (localLock) New() redis.Locker { return localLock{} }
func (localLock) Lock(string) error { return nil }
func (localLock) Unlock()           {}

func TestSMSLocalLifecycle(t *testing.T) {
	if err := utils.InitSnowFlakeWorker(1, 3); err != nil {
		t.Fatal(err)
	}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.Provider{}, &model.Channel{}, &model.Message{}, &model.Template{}); err != nil {
		t.Fatal(err)
	}
	validation := validator.New()
	providers := NewProviderHandle(service.NewProviderService(repository.NewProviderRepository(db), localLock{}, validation))
	channels := NewChannelHandle(service.NewChannelService(repository.NewChannelRepository(db), localLock{}, validation))
	records := repository.NewMessageRepository(db)
	// 不连接发送服务商。已投递记录的重发必须在调用通道前拒绝。
	sender := service.NewSendService(nil, nil, nil, records, nil, validation)
	messages := NewMessageHandle(service.NewMessageService(records, sender, validation))

	invoke := func(fn gin.HandlerFunc, method, path string, id uint, body any, want bool) json.RawMessage {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(w)
		ctx.Request = httptest.NewRequest(method, path, bytes.NewReader(data))
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Params = gin.Params{{Key: "id", Value: fmt.Sprint(id)}}
		fn(ctx)
		var result struct {
			Success *bool
			Data    json.RawMessage
			Msg     string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Success == nil || *result.Success != want || w.Code >= 500 {
			t.Fatalf("%s %s %d %s", method, path, w.Code, w.Body.String())
		}
		t.Logf("%s %s success=%t", method, path, want)
		return result.Data
	}
	create := func(fn gin.HandlerFunc, path string, body any) uint {
		t.Helper()
		var item struct{ ID uint }
		if err := json.Unmarshal(invoke(fn, "POST", path, 0, body, true), &item); err != nil || item.ID == 0 {
			t.Fatalf("missing id: %v", err)
		}
		return item.ID
	}
	const providerPath = "/sms/providers"
	const channelPath = "/sms/channels"
	const messagePath = "/sms/messages/:id"
	provider := service.CreateProviderReq{Name: "本地测试", Code: "ihuyi", ConfigJSON: `{"apiId":"fixture","apiKey":"fixture"}`}
	pid := create(providers.Create, providerPath, provider)
	invoke(providers.Create, "POST", providerPath, 0, provider, false)
	provider.Name = "本地测试修改"
	invoke(providers.Update, "PUT", providerPath+"/:id", pid, provider, true)
	var detail service.ProviderDetailResp
	if err := json.Unmarshal(invoke(providers.Detail, "GET", providerPath+"/:id", pid, nil, true), &detail); err != nil || detail.Name != provider.Name || detail.IsEnabled {
		t.Fatalf("provider update: %v", err)
	}

	channel := service.CreateChannelReq{Name: "本地通道", Strategy: model.ChannelStrategyPriority, ProviderIDs: fmt.Sprint(pid)}
	cid := create(channels.Create, channelPath, channel)
	channel.Name = "备用通道"
	channel.RetryCount = 2
	invoke(channels.Update, "PUT", channelPath+"/:id", cid, channel, true)
	var updated model.Channel
	if err := json.Unmarshal(invoke(channels.Detail, "GET", channelPath+"/:id", cid, nil, true), &updated); err != nil || updated.Name != channel.Name || updated.RetryCount != channel.RetryCount || updated.IsEnabled {
		t.Fatalf("channel update: %v", err)
	}

	msg := model.Message{Status: model.MessageStatusDelivered}
	if err := db.Create(&msg).Error; err != nil {
		t.Fatal(err)
	}
	var current model.Message
	if err := json.Unmarshal(invoke(messages.Detail, "GET", messagePath, msg.ID, nil, true), &current); err != nil || current.Status != model.MessageStatusDelivered {
		t.Fatalf("message: %v", err)
	}
	invoke(messages.Resend, "POST", messagePath+"/resend", msg.ID, nil, false)
	invoke(messages.Delete, "DELETE", messagePath, msg.ID, nil, true)
	invoke(channels.Delete, "DELETE", channelPath+"/:id", cid, nil, true)
	invoke(providers.Delete, "DELETE", providerPath+"/:id", pid, nil, true)
	for _, m := range []any{&model.Provider{}, &model.Channel{}, &model.Message{}} {
		var count int64
		if err := db.Model(m).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("%T left: %d %v", m, count, err)
		}
	}
}
