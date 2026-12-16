package repository

import (
	"context"
	"testing"

	"bit-labs.cn/owl-admin/app/notification/model"
	"bit-labs.cn/owl-admin/app/tenant"
)

func TestDismissAnnouncementIsIdempotent(t *testing.T) {
	db := setupDeliveryDB(t)
	if err := db.AutoMigrate(&model.NotifyAnnouncementState{}); err != nil {
		t.Fatal(err)
	}
	rw, err := tenant.NewAdminRewriter("main", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Use(tenant.NewPlugin(rw)); err != nil {
		t.Fatal(err)
	}
	repo := NewAnnouncementRepository(db)
	for _, code := range []string{"first", "second", "first"} {
		ctx := tenant.WithID(context.Background(), code)
		if err := repo.Dismiss(ctx, 10, 20); err != nil {
			t.Fatal(err)
		}
		var states []model.NotifyAnnouncementState
		if err := db.WithContext(ctx).Find(&states).Error; err != nil {
			t.Fatal(err)
		}
		if len(states) != 1 || states[0].TenantID != code || states[0].IsDismissed != 1 || states[0].ReadAt == nil {
			t.Fatalf("Dismiss(%q) states = %+v, want one dismissed state", code, states)
		}
	}
}
