package tenant

import (
	"fmt"
	"slices"
	"sync"

	"gorm.io/gorm/schema"
)

// coreTenantTables contains the built-in organization, membership and authorization tables.
var coreTenantTables = []string{
	"admin_tenant_user", "admin_dept", "admin_position", "admin_role", "admin_user_group",
	"admin_user_role", "admin_user_dept", "admin_user_menu", "admin_user_group_user",
	"admin_role_menu", "admin_role_dept",
	"admin_login_log", "admin_operation_log", "admin_legal_event",
	"notification_message", "notification_recipient", "notification_delivery", "notification_schedule",
	"notification_announcement", "notification_announcement_state",
}

var corePlatformTables = []string{
	"admin_tenant", "admin_tenant_manager", "admin_user", "admin_user_identity", "admin_trusted_device", "admin_oauth_grant",
	"admin_api", "admin_menu", "admin_area", "admin_dict", "admin_dict_item",
	"admin_setting", "admin_app_version",
	"admin_legal_document", "admin_legal_version", "admin_legal_scene", "admin_legal_scene_item",
	"admin_oauth_client", "notification_type", "notification_template", "casbin_rule",
	"owl_outbox_events", "owl_inbox_events", "owl_scheduler_jobs", "owl_scheduler_runs",
}

var defaultPlatformWritesDenied = map[string]bool{
	"admin_tenant": true, "admin_tenant_manager": true, "admin_api": true, "admin_menu": true,
	"admin_area": true, "admin_dict": true, "admin_dict_item": true,
	"admin_setting": true, "admin_app_version": true, "admin_oauth_client": true,
	"admin_legal_document": true, "admin_legal_version": true, "admin_legal_scene": true,
	"admin_legal_scene_item": true, "notification_type": true, "notification_template": true,
}

type ownedMarker interface {
	IsTenantOwned() bool
}

// NewRewriterFromModels builds a Rewriter by inspecting registered GORM models.
// Models embedding Owned or defining a tenant_id column (plus their many2many join tables)
// are classified as tenant-owned; all other registered models are classified as platform tables.
func NewRewriterFromModels(schemaName string, models []any, extraTenantTables, extraPlatformTables []string) (*Rewriter, error) {
	tenantSet := make(map[string]struct{})
	platformSet := make(map[string]struct{})
	for _, t := range coreTenantTables {
		tenantSet[t] = struct{}{}
	}
	for _, t := range corePlatformTables {
		platformSet[t] = struct{}{}
	}
	for _, t := range extraTenantTables {
		tenantSet[t] = struct{}{}
	}
	for _, t := range extraPlatformTables {
		platformSet[t] = struct{}{}
	}

	cache := &sync.Map{}
	naming := schema.NamingStrategy{SingularTable: true}
	for _, m := range models {
		if m == nil {
			continue
		}
		parsed, err := schema.Parse(m, cache, naming)
		if err != nil {
			return nil, fmt.Errorf("parse model %T for tenant classification: %w", m, err)
		}
		if isModelTenantOwned(m, parsed) {
			delete(platformSet, parsed.Table)
			tenantSet[parsed.Table] = struct{}{}
			for _, rel := range parsed.Relationships.Many2Many {
				if rel.JoinTable != nil && rel.JoinTable.Table != "" {
					delete(platformSet, rel.JoinTable.Table)
					tenantSet[rel.JoinTable.Table] = struct{}{}
				}
			}
		} else if _, alreadyTenant := tenantSet[parsed.Table]; !alreadyTenant {
			platformSet[parsed.Table] = struct{}{}
		}
	}

	tenantList := make([]string, 0, len(tenantSet))
	for t := range tenantSet {
		tenantList = append(tenantList, t)
	}
	platformList := make([]string, 0, len(platformSet))
	for t := range platformSet {
		if _, ok := tenantSet[t]; !ok {
			platformList = append(platformList, t)
		}
	}

	rewriter, err := NewRewriter(schemaName, tenantList, platformList)
	if err != nil {
		return nil, err
	}
	configureAdminRewriter(rewriter)
	return rewriter, nil
}

// NewAdminRewriter registers the core admin tables and the caller's business tables.
func NewAdminRewriter(schemaName string, tenantTables, platformTables []string) (*Rewriter, error) {
	rewriter, err := NewRewriter(schemaName,
		append(slices.Clone(coreTenantTables), tenantTables...),
		append(slices.Clone(corePlatformTables), platformTables...),
	)
	if err != nil {
		return nil, err
	}
	configureAdminRewriter(rewriter)
	return rewriter, nil
}

func configureAdminRewriter(rewriter *Rewriter) {
	rewriter.platformWritesDenied = mapsClone(defaultPlatformWritesDenied)
	rewriter.membershipTables = map[string]string{
		"admin_user": "admin_tenant_user",
	}
	rewriter.globalReadableTables = map[string]bool{
		"admin_tenant_user":    true,
		"admin_tenant_manager": true,
	}
	rewriter.platformAuditTables = map[string]bool{
		"admin_login_log":     true,
		"admin_operation_log": true,
	}
}

func isModelTenantOwned(m any, parsed *schema.Schema) bool {
	if marker, ok := m.(ownedMarker); ok && marker.IsTenantOwned() {
		return true
	}
	return parsed != nil && parsed.FieldsByDBName[tenantColumn] != nil
}

func mapsClone(src map[string]bool) map[string]bool {
	dst := make(map[string]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
