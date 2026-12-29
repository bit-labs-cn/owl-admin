// Package tenant implements tenant context and GORM query isolation.
package tenant

import (
	"context"
	"errors"

	"bit-labs.cn/owl/contract/tenantctx"
	"bit-labs.cn/owl/provider/db/sqlast"
)

// ErrMissingID indicates that a tenant-owned operation has no tenant context.
var ErrMissingID = errors.New("tenant context is required")

// ErrUnsupportedSQL indicates that the statement cannot be safely scoped.
var ErrUnsupportedSQL = sqlast.ErrUnsupportedSQL

// Owned embeds the tenant ownership column managed by GORM AutoMigrate.
// Models embedding Owned are automatically classified as tenant-owned tables.
type Owned struct {
	TenantID string `gorm:"column:tenant_id;size:64;not null;default:'';index" json:"-"`
}

// IsTenantOwned marks the embedding model as tenant-owned.
func (Owned) IsTenantOwned() bool { return true }

// WithID binds an authenticated or otherwise trusted tenant code/ID to ctx.
func WithID(ctx context.Context, id string) context.Context {
	return tenantctx.WithID(ctx, id)
}

// ID returns the validated non-empty tenant code/ID carried by ctx.
func ID(ctx context.Context) (string, bool) {
	return tenantctx.ID(ctx)
}

// WithPlatformAdmin marks ctx as an authenticated platform administrator session.
func WithPlatformAdmin(ctx context.Context) context.Context {
	return tenantctx.WithPlatformAdmin(ctx)
}

// IsPlatformAdmin reports whether ctx belongs to a platform administrator.
func IsPlatformAdmin(ctx context.Context) bool {
	return tenantctx.IsPlatformAdmin(ctx)
}

// WithGlobalUser marks ctx for global user identity lookups across tenants.
func WithGlobalUser(ctx context.Context) context.Context {
	return tenantctx.WithGlobalUser(ctx)
}

// IsGlobalUser reports whether ctx permits global user identity lookups.
func IsGlobalUser(ctx context.Context) bool {
	return tenantctx.IsGlobalUser(ctx)
}

// WithMigration marks ctx as executing schema migration or DDL operations.
func WithMigration(ctx context.Context) context.Context {
	return tenantctx.WithMigration(ctx)
}

// IsMigration reports whether ctx is executing schema migration or DDL operations.
func IsMigration(ctx context.Context) bool {
	return tenantctx.IsMigration(ctx)
}

// Key namespaces a cache or lock key by the current tenant.
func Key(ctx context.Context, key string) string {
	if id, ok := ID(ctx); ok {
		return "tenant:" + id + ":" + key
	}
	return key
}
