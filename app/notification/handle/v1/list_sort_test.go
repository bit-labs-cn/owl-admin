package v1

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	"bit-labs.cn/owl-admin/app/internal/sorttest"
	"bit-labs.cn/owl-admin/app/notification/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/db/sortplugin"
	"github.com/gin-gonic/gin"
)

func TestNotificationPageSorting(t *testing.T) {
	f := setupNotificationFixture(t)
	if err := f.db.Use(sortplugin.Plugin{}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"a", "b"} {
		msg := model.NotifyMessage{Title: key, TypeCode: key, SenderID: 7}
		msg.ID = uint(i + 1)
		for _, row := range []any{
			&model.NotifyType{Code: key, Name: key},
			&model.NotifyTemplate{TypeCode: key, Title: key},
			&model.NotifyAnnouncement{Title: key},
			&model.NotifySchedule{Title: key},
			&msg,
			&model.NotifyRecipient{MessageID: msg.ID, UserID: 7},
			&model.NotifyDelivery{MessageID: msg.ID, Channel: key},
		} {
			if err := f.db.Create(row).Error; err != nil {
				t.Fatalf("%T: %v", row, err)
			}
		}
	}
	if err := f.db.Create(&model.NotifyDelivery{MessageID: 1, Channel: "other"}).Error; err != nil {
		t.Fatal(err)
	}
	sorttest.Check(t, f.db, map[string]gin.HandlerFunc{
		"announcements": NewAnnouncementHandle(f.svc).Retrieve,
		"types":         NewTypeHandle(f.svc).Retrieve,
		"templates":     NewTemplateHandle(f.svc).Retrieve,
		"delivery":      NewDeliveryHandle(f.svc).Retrieve,
		"schedule":      NewScheduleHandle(f.svc).Retrieve,
		"messages":      NewMessageAdminHandle(f.svc).Retrieve,
		"myInbox":       NewMessageHandle(f.svc, f.hub).Retrieve,
	})
}

func TestEmptyDeliverySortMetadata(t *testing.T) {
	f := setupNotificationFixture(t)
	out := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(out)
	ctx.Request = httptest.NewRequestWithContext(tenant.WithID(t.Context(), "qa"), "GET", "/?sortField=channelCount&sortOrder=desc", nil)
	NewDeliveryHandle(f.svc).Retrieve(ctx)
	var result struct {
		Success        bool
		Total          int
		SortableFields []string
	}
	if err := json.Unmarshal(out.Body.Bytes(), &result); err != nil || !result.Success || result.Total != 0 || !slices.Equal(result.SortableFields, deliveriesOrder.Fields()) {
		t.Fatalf("empty delivery metadata = %s, %v", out.Body.String(), err)
	}
}
