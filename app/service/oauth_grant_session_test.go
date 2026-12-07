package service

import (
	"context"
	"testing"
	"time"
)

func TestMySSOSessionOwnership(t *testing.T) {
	store := NewMemoryOAuthStore()
	svc := NewOAuthGrantService(nil, nil, nil, nil, store)
	ctx := context.Background()
	exp := time.Now().Add(time.Hour)
	now := time.Now()

	for _, item := range []*SSOSessionData{
		{SessionID: "mine", UserID: 1, IP: "1.1.1.1", UserAgent: "Mine", CreatedAt: now, ExpiresAt: exp},
		{SessionID: "mine-2", UserID: 1, IP: "1.1.1.2", UserAgent: "Mine2", CreatedAt: now.Add(-time.Minute), ExpiresAt: exp},
		{SessionID: "other", UserID: 2, IP: "2.2.2.2", UserAgent: "Other", CreatedAt: now, ExpiresAt: exp},
	} {
		if err := store.SaveSSOSession(ctx, item, time.Hour); err != nil {
			t.Fatalf("save session %s: %v", item.SessionID, err)
		}
	}

	if err := svc.RevokeMySSOSession(ctx, 1, "other"); err == nil {
		t.Fatal("expected rejecting another user's session")
	}
	if _, err := store.GetSSOSession(ctx, "other"); err != nil {
		t.Fatalf("other user's session should stay: %v", err)
	}

	list, err := svc.ListMySSOSessions(ctx, 1, "mine")
	if err != nil {
		t.Fatalf("list mine: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("mine session count = %d, want 2", len(list))
	}
	current := 0
	for _, item := range list {
		if item.UserID != 1 {
			t.Fatalf("listed foreign session %s", item.SessionID)
		}
		if item.Current {
			current++
			if item.SessionID != "mine" {
				t.Fatalf("current session = %s", item.SessionID)
			}
		}
	}
	if current != 1 {
		t.Fatalf("current flags = %d, want 1", current)
	}

	revoked, err := svc.RevokeOtherSSOSessions(ctx, 1, "mine")
	if err != nil {
		t.Fatalf("revoke others: %v", err)
	}
	if revoked != 1 {
		t.Fatalf("revoked = %d, want 1", revoked)
	}
	if _, err := store.GetSSOSession(ctx, "mine"); err != nil {
		t.Fatalf("current session should stay: %v", err)
	}
	if _, err := store.GetSSOSession(ctx, "mine-2"); err == nil {
		t.Fatal("other device of the same user should be gone")
	}
	if _, err := store.GetSSOSession(ctx, "other"); err != nil {
		t.Fatalf("foreign session should stay after revoke-others: %v", err)
	}
}
