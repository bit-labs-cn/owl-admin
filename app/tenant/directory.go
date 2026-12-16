package tenant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Resolve finds an enabled tenant by its public code and returns that code.
func Resolve(ctx context.Context, db *gorm.DB, code string) (string, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", ErrMissingID
	}
	var row struct{ Code string }
	err := db.WithContext(ctx).Table("admin_tenant").Select("code").
		Where("code = ? AND status = ? AND deleted_at IS NULL", code, 1).Take(&row).Error
	return row.Code, err
}

// Active checks whether code belongs to an enabled tenant.
func Active(ctx context.Context, db *gorm.DB, code string) (bool, error) {
	active, _, err := LookupActive(ctx, db, code)
	return active, err
}

// LookupActive checks whether code belongs to an enabled tenant and whether it is the platform tenant.
func LookupActive(ctx context.Context, db *gorm.DB, code string) (active bool, isPlatform bool, err error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return false, false, nil
	}
	var row struct {
		Code       string
		IsPlatform bool
	}
	err = db.WithContext(ctx).Table("admin_tenant").Select("code, is_platform").
		Where("code = ? AND status = ? AND deleted_at IS NULL", code, 1).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, row.IsPlatform, nil
}

// UserTenantInfo 描述用户可切换登录的已启用租户信息。
type UserTenantInfo struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	IsPlatform  bool   `json:"isPlatform"`
	IsAdmin     bool   `json:"isAdmin"`
	IsDelegated bool   `json:"isDelegated,omitempty"`
}

// LookupMembership checks whether userID is an active member of tenantCode and whether they are a tenant admin.
func LookupMembership(ctx context.Context, db *gorm.DB, tenantCode string, userID uint) (active bool, isAdmin bool, err error) {
	tenantCode = strings.TrimSpace(tenantCode)
	if tenantCode == "" || userID == 0 {
		return false, false, nil
	}
	var row struct {
		IsAdmin bool
	}
	err = db.WithContext(WithGlobalUser(WithID(ctx, ""))).Table("admin_tenant_user").Select("is_admin").
		Where("tenant_id = ? AND user_id = ? AND status = ? AND deleted_at IS NULL", tenantCode, userID, 1).
		Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, row.IsAdmin, nil
}

// LookupDelegatedManager checks whether userID has an active cross-tenant manager grant for tenantCode.
func LookupDelegatedManager(ctx context.Context, db *gorm.DB, tenantCode string, userID uint) (bool, error) {
	tenantCode = strings.TrimSpace(tenantCode)
	if tenantCode == "" || userID == 0 {
		return false, nil
	}
	var count int64
	err := db.WithContext(WithGlobalUser(WithID(ctx, ""))).Table("admin_tenant_manager").
		Where("tenant_code = ? AND user_id = ? AND status = ? AND deleted_at IS NULL", tenantCode, userID, 1).
		Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// ResolveTenantAccess resolves effective access and role flags for userID in tenantCode,
// combining direct membership (admin_tenant_user) and platform org delegation (admin_tenant_manager).
func ResolveTenantAccess(ctx context.Context, db *gorm.DB, tenantCode string, userID uint) (active, isAdmin, isDelegated bool, err error) {
	memberActive, memberAdmin, err := LookupMembership(ctx, db, tenantCode, userID)
	if err != nil {
		return false, false, false, err
	}
	delegated, err := LookupDelegatedManager(ctx, db, tenantCode, userID)
	if err != nil {
		return false, false, false, err
	}
	return memberActive || delegated, memberAdmin || delegated, delegated, nil
}

// ListUserTenants returns all enabled tenants that userID is an active member of.
func ListUserTenants(ctx context.Context, db *gorm.DB, userID uint) ([]UserTenantInfo, error) {
	if userID == 0 {
		return nil, nil
	}
	var rows []UserTenantInfo
	err := db.WithContext(WithGlobalUser(WithID(ctx, ""))).
		Table("admin_tenant_user tu").
		Select("t.code, t.name, t.is_platform, tu.is_admin, false AS is_delegated").
		Joins("JOIN admin_tenant t ON t.code = tu.tenant_id").
		Where("tu.user_id = ? AND tu.status = ? AND tu.deleted_at IS NULL AND t.status = ? AND t.deleted_at IS NULL", userID, 1, 1).
		Order("t.code ASC").
		Scan(&rows).Error
	return rows, err
}

// ListDelegatedTenants returns all enabled tenants that userID is authorized to manage as a delegated super admin.
func ListDelegatedTenants(ctx context.Context, db *gorm.DB, userID uint) ([]UserTenantInfo, error) {
	if userID == 0 {
		return nil, nil
	}
	var rows []UserTenantInfo
	err := db.WithContext(WithGlobalUser(WithID(ctx, ""))).
		Table("admin_tenant_manager tm").
		Select("t.code, t.name, t.is_platform, true AS is_admin, true AS is_delegated").
		Joins("JOIN admin_tenant t ON t.code = tm.tenant_code").
		Where("tm.user_id = ? AND tm.status = ? AND tm.deleted_at IS NULL AND t.status = ? AND t.deleted_at IS NULL", userID, 1, 1).
		Order("t.code ASC").
		Scan(&rows).Error
	return rows, err
}

// ListUserAccessibleTenants merges direct memberships and delegated organizations for userID, deduplicated by tenant code.
func ListUserAccessibleTenants(ctx context.Context, db *gorm.DB, userID uint) ([]UserTenantInfo, error) {
	members, err := ListUserTenants(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	delegated, err := ListDelegatedTenants(ctx, db, userID)
	if err != nil {
		return nil, err
	}
	if len(delegated) == 0 {
		return members, nil
	}
	byCode := make(map[string]int, len(members)+len(delegated))
	merged := make([]UserTenantInfo, 0, len(members)+len(delegated))
	for _, item := range members {
		byCode[item.Code] = len(merged)
		merged = append(merged, item)
	}
	for _, item := range delegated {
		if idx, exists := byCode[item.Code]; exists {
			merged[idx].IsAdmin = true
			merged[idx].IsDelegated = true
			continue
		}
		byCode[item.Code] = len(merged)
		merged = append(merged, item)
	}
	return merged, nil
}

// ListAllActiveTenants returns all enabled tenants for the built-in platform administrator.
func ListAllActiveTenants(ctx context.Context, db *gorm.DB) ([]UserTenantInfo, error) {
	var rows []UserTenantInfo
	err := db.WithContext(WithGlobalUser(WithID(ctx, ""))).
		Table("admin_tenant").
		Select("code, name, is_platform, false AS is_admin").
		Where("status = ? AND deleted_at IS NULL", 1).
		Order("is_platform DESC, code ASC").
		Scan(&rows).Error
	return rows, err
}

// EnsureDefault idempotently ensures the target platform tenant exists (creating or restoring it even if other tenants exist) and returns its code.
func EnsureDefault(ctx context.Context, db *gorm.DB, code, name string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	code = strings.TrimSpace(code)
	if code == "" {
		code = "default"
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "默认租户"
	}
	var existing struct{ Code string }
	err := db.WithContext(ctx).Table("admin_tenant").Select("code").
		Where("code = ? AND deleted_at IS NULL", code).Take(&existing).Error
	if err == nil && existing.Code != "" {
		return existing.Code, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", err
	}
	adminCtx := WithPlatformAdmin(ctx)
	conflict := "ON CONFLICT (code) DO UPDATE SET "
	if db.Dialector.Name() == "mysql" {
		conflict = "ON DUPLICATE KEY UPDATE "
	}
	if err := db.WithContext(adminCtx).Exec(
		"INSERT INTO admin_tenant (code, name, status, is_platform, created_at, updated_at) "+
			"VALUES (?, ?, 1, true, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP) "+
			conflict+"status = 1, is_platform = true, deleted_at = NULL, updated_at = CURRENT_TIMESTAMP",
		code, name,
	).Error; err != nil {
		return "", err
	}
	var row struct{ Code string }
	if err := db.WithContext(ctx).Table("admin_tenant").Select("code").
		Where("code = ? AND deleted_at IS NULL", code).Take(&row).Error; err != nil {
		return "", err
	}
	return row.Code, nil
}

// Each runs work once per enabled tenant.
func Each(ctx context.Context, db *gorm.DB, work func(context.Context) error) error {
	if _, ok := ID(ctx); ok {
		return work(ctx)
	}
	var codes []string
	if err := db.WithContext(ctx).Table("admin_tenant").
		Where("status = ? AND deleted_at IS NULL", 1).Order("code").Pluck("code", &codes).Error; err != nil {
		return err
	}
	var errs []error
	for _, code := range codes {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			break
		}
		if err := work(WithID(ctx, code)); err != nil {
			errs = append(errs, fmt.Errorf("tenant %s: %w", code, err))
		}
	}
	return errors.Join(errs...)
}
