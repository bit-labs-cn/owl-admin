package service

import (
	"context"
	"errors"
	"testing"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/utils"
	"github.com/alicebob/miniredis/v2"
	"github.com/glebarez/sqlite"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

func TestIdentityTenantIsolation(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(utils.InitSnowFlakeWorker(1, 1))
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	check(err)
	check(db.AutoMigrate(&model.User{}, &model.OAuthClient{}, &model.OAuthGrant{}, &model.TenantUser{}))
	rw, err := tenant.NewAdminRewriter("main", nil, nil)
	check(err)
	check(db.Use(tenant.NewPlugin(rw)))
	a := tenant.WithID(tenant.WithPlatformAdmin(t.Context()), "a")
	b := tenant.WithID(t.Context(), "b")
	repo := repository.NewOAuthClientRepository(db)
	clients := NewOAuthClientService(repo)
	cache := miniredis.RunT(t)
	rc := redis.NewClient(&redis.Options{Addr: cache.Addr()})
	t.Cleanup(func() { _ = rc.Close() })
	store := NewRedisOAuthStore(rc)
	users := repository.NewUserRepository(db)
	grants := NewOAuthGrantService(repository.NewOAuthGrantRepository(db), repo, users, nil, store)
	server := NewOAuthServerService(repo, clients, users, store, nil)
	clients.SetGrantService(grants)
	create := func(ctx context.Context) (*model.OAuthClient, *model.OAuthGrant, string) {
		t.Helper()
		client, _, err := clients.Create(ctx, &CreateOAuthClientReq{Name: "应用", RedirectURIs: []string{"https://app.example/callback"}})
		check(err)
		grant, err := grants.RecordAuthorization(ctx, 42, client.ClientID, "openid", "", "", "")
		check(err)
		sid, err := server.CreateSSOSession(ctx, 42, "", "")
		check(err)
		return client, grant, sid
	}
	ca, _, sa := create(a)
	cb, gb, sb := create(b)
	if _, _, err := clients.Retrieve(tenant.WithPlatformAdmin(t.Context()), 1, 10, ""); !errors.Is(err, tenant.ErrMissingID) {
		t.Fatalf("global query: %v", err)
	}
	public, err := repo.WithContext(t.Context()).FindByClientID(cb.ClientID)
	check(err)
	if public.TenantID != "b" {
		t.Fatal("client lookup lost tenant")
	}
	n, list, err := clients.RetrieveWithStats(a, 1, 10, "")
	check(err)
	if n != 1 || len(list) != 1 || list[0].ID != ca.ID || list[0].ActiveGrantCount != 1 {
		t.Fatal("incorrect client scope")
	}
	if _, err := clients.ResetSecret(a, cb.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("foreign reset: %v", err)
	}
	check(clients.Delete(a, cb.ID))
	_, err = clients.FindByID(b, cb.ID)
	check(err)
	if err := grants.RevokeGrant(a, gb.ID, 1, ""); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("foreign grant: %v", err)
	}
	if !grants.IsGrantActive(b, gb.ID) {
		t.Fatal("foreign grant revoked")
	}
	sessions, err := grants.ListSSOSessions(a, 0)
	check(err)
	if len(sessions) != 1 || sessions[0].SessionID != sa {
		t.Fatal("incorrect session scope")
	}
	if err := grants.RevokeSSOSession(a, sb); err == nil {
		t.Fatal("foreign session accepted")
	}
	count, err := grants.RevokeAllSSOSessions(a, "")
	check(err)
	if count != 1 {
		t.Fatalf("revoked %d sessions", count)
	}
	_, err = store.GetSSOSession(b, sb)
	check(err)
}
