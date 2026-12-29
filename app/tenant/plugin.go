package tenant

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bit-labs.cn/owl/provider/db/sqlast"
	"gorm.io/gorm"
)

var _ gorm.Plugin = (*Plugin)(nil)

const pluginName = "owl_admin_tenant"

type maintenanceKey struct{}

// Enabled reports whether the runtime database enforces tenant isolation.
func Enabled(db *gorm.DB) bool {
	if db == nil {
		return false
	}
	_, ok := db.Config.Plugins[pluginName].(*Plugin)
	return ok
}

// Maintenance returns a handle for trusted schema operations.
func Maintenance(db *gorm.DB) *gorm.DB {
	ctx := db.Statement.Context
	if ctx == nil {
		ctx = context.Background()
	}
	return db.WithContext(context.WithValue(ctx, maintenanceKey{}, true))
}

func isMaintenance(db *gorm.DB) bool {
	if db.Statement == nil || db.Statement.Context == nil {
		return false
	}
	return db.Statement.Context.Value(maintenanceKey{}) == true
}

func shouldSkip(db *gorm.DB) bool {
	if db.Error != nil || db.DryRun {
		return true
	}
	if db.Statement == nil {
		return false
	}
	return isMaintenance(db) || IsMigration(db.Statement.Context)
}

// Plugin intercepts statements immediately before GORM executes them.
type Plugin struct {
	rewriter *Rewriter
}

// NewPlugin creates a tenant isolation plugin for runtime database operations.
func NewPlugin(rewriter *Rewriter) *Plugin {
	return &Plugin{rewriter: rewriter}
}

// Name returns the GORM registration name.
func (p *Plugin) Name() string { return pluginName }

// Initialize wraps the core callbacks while preserving the transaction and hooks.
func (p *Plugin) Initialize(db *gorm.DB) error {
	if p.rewriter == nil {
		return errors.New("tenant plugin requires a rewriter")
	}
	// 每个连接使用独立的方言配置，避免复用插件时修改其他连接的回调。
	rw := *p.rewriter
	rw.dialect = db.Dialector.Name()
	switch rw.dialect {
	case "postgres":
	case "sqlite", "mysql":
		rw.schema = ""
	default:
		return fmt.Errorf("unsupported tenant dialect %q", rw.dialect)
	}

	return sqlast.Register(db, sqlast.Policy{
		Transform: func(tx *gorm.DB) sqlast.Transform {
			if shouldSkip(tx) {
				return nil
			}
			return rw.scope
		},
		OmitOnWrite: func(stmt *gorm.Statement) string {
			if shouldOmitTenantColumn(stmt, &rw) {
				return tenantColumn
			}
			return ""
		},
		Duplicate: rw.duplicate,
	})
}

// shouldOmitTenantColumn 仅对租户表的常规结构体 Create/Save/Updates 省略 tenant_id，
// 避免 default:0 或 Save 的 Select("*") 携带零值/旧值触发 AST 拦截，同时保留对显式写 tenant_id 的拦截。
func shouldOmitTenantColumn(stmt *gorm.Statement, rewriter *Rewriter) bool {
	if stmt == nil || rewriter == nil || stmt.SQL.Len() > 0 {
		return false
	}
	if !rewriter.IsOwnedTable(statementTable(stmt)) {
		return false
	}
	return !explicitTenantSelect(stmt) && !explicitTenantMap(stmt)
}

func statementTable(stmt *gorm.Statement) string {
	table := stmt.Table
	if table == "" && stmt.Schema != nil {
		table = stmt.Schema.Table
	}
	if idx := strings.LastIndex(table, "."); idx >= 0 {
		table = table[idx+1:]
	}
	return strings.Trim(table, `"`)
}

func explicitTenantSelect(stmt *gorm.Statement) bool {
	for _, sel := range stmt.Selects {
		if sel == "*" {
			continue
		}
		if strings.EqualFold(sel, tenantColumn) {
			return true
		}
		if stmt.Schema != nil {
			if field := stmt.Schema.LookUpField(sel); field != nil && field.DBName == tenantColumn {
				return true
			}
		}
	}
	return false
}

func explicitTenantMap(stmt *gorm.Statement) bool {
	switch dest := stmt.Dest.(type) {
	case map[string]any:
		return mapHasTenantKey(stmt, dest)
	case *map[string]any:
		return dest != nil && mapHasTenantKey(stmt, *dest)
	case []map[string]any:
		for _, m := range dest {
			if mapHasTenantKey(stmt, m) {
				return true
			}
		}
	case *[]map[string]any:
		if dest != nil {
			for _, m := range *dest {
				if mapHasTenantKey(stmt, m) {
					return true
				}
			}
		}
	}
	return false
}

func mapHasTenantKey(stmt *gorm.Statement, m map[string]any) bool {
	for k := range m {
		if strings.EqualFold(k, tenantColumn) {
			return true
		}
		if stmt.Schema != nil {
			if field := stmt.Schema.LookUpField(k); field != nil && field.DBName == tenantColumn {
				return true
			}
		}
	}
	return false
}
