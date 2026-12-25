package service

import (
	"context"
	"errors"
	"testing"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/utils"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestClearRevokedGrants(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(utils.InitSnowFlakeWorker(1, 1))
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	check(err)
	check(db.AutoMigrate(&model.User{}, &model.TenantUser{}, &model.OAuthClient{}, &model.OAuthGrant{}))
	rw, err := tenant.NewAdminRewriter("main", nil, nil)
	check(err)
	check(db.Use(tenant.NewPlugin(rw)))
	check(db.Use(datascope.NewPlugin(datascope.NewRegistry())))
	a := tenant.WithID(t.Context(), "a")
	b := tenant.WithID(t.Context(), "b")
	self := datascope.WithScope(a, datascope.Scope{UserID: 42, IncludeSelf: true})
	svc := NewOAuthGrantService(repository.NewOAuthGrantRepository(db), repository.NewOAuthClientRepository(db), repository.NewUserRepository(db), nil, nil)
	create := func(ctx context.Context, user uint, client string, revoked bool) uint {
		t.Helper()
		grant, err := svc.RecordAuthorization(ctx, user, client, "openid", "", "", "")
		check(err)
		if revoked {
			check(svc.RevokeGrant(ctx, grant.ID, user, "test"))
		}
		return grant.ID
	}
	old := create(a, 42, "first", true)
	active := create(a, 42, "first", false)
	otherApp := create(a, 42, "second", true)
	otherUser := create(a, 43, "first", true)
	otherTenant := create(b, 42, "first", true)
	if _, err := svc.ClearRevoked(t.Context(), "", ""); !errors.Is(err, tenant.ErrMissingID) {
		t.Fatalf("missing tenant: %v", err)
	}
	for _, tt := range []struct {
		keyword, client string
		want            int64
	}{
		{"no-match", "", 0}, {"", "first", 1}, {"", "first", 0}, {"", "", 1},
	} {
		n, err := svc.ClearRevoked(self, tt.keyword, tt.client)
		check(err)
		if n != tt.want {
			t.Fatalf("clear(%q,%q) = %d; want %d", tt.keyword, tt.client, n, tt.want)
		}
	}
	for _, tt := range []struct {
		ctx  context.Context
		id   uint
		want int64
	}{
		{a, old, 0}, {a, otherApp, 0}, {a, active, 1}, {a, otherUser, 1}, {b, otherTenant, 1},
	} {
		var n int64
		check(db.WithContext(tt.ctx).Unscoped().Model(&model.OAuthGrant{}).Where("id = ?", tt.id).Count(&n).Error)
		if n != tt.want {
			t.Fatalf("physical rows for grant %d = %d; want %d", tt.id, n, tt.want)
		}
	}
}
