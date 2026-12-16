package tenant

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/callbacks"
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
	local := *p
	rw := *p.rewriter
	rw.dialect = db.Dialector.Name()
	switch rw.dialect {
	case "postgres":
	case "sqlite", "mysql":
		rw.schema = ""
	default:
		return fmt.Errorf("unsupported tenant dialect %q", rw.dialect)
	}
	local.rewriter = &rw
	p = &local

	cb := db.Callback()
	for _, entry := range []struct {
		name            string
		get             func(string) func(*gorm.DB)
		replace         func(string, func(*gorm.DB)) error
		row             bool
		omitTenantWrite bool
	}{
		{"gorm:query", cb.Query().Get, cb.Query().Replace, false, false},
		{"gorm:create", cb.Create().Get, cb.Create().Replace, false, true},
		{"gorm:update", cb.Update().Get, cb.Update().Replace, false, true},
		{"gorm:delete", cb.Delete().Get, cb.Delete().Replace, false, false},
		{"gorm:raw", cb.Raw().Get, cb.Raw().Replace, false, false},
		{"gorm:row", cb.Row().Get, cb.Row().Replace, true, false},
	} {
		original := entry.get(entry.name)
		if original == nil {
			return fmt.Errorf("tenant plugin requires callback %s", entry.name)
		}
		wrapped := p.wrap(original, entry.omitTenantWrite)
		if entry.row {
			wrapped = p.wrapRow(original)
		}
		if err := entry.replace(entry.name, wrapped); err != nil {
			return fmt.Errorf("wrap %s for tenant isolation: %w", entry.name, err)
		}
	}
	return nil
}

func (p *Plugin) wrap(original func(*gorm.DB), omitTenantWrite bool) func(*gorm.DB) {
	return func(db *gorm.DB) {
		if shouldSkip(db) {
			original(db)
			return
		}
		stmt := db.Statement
		if omitTenantWrite && shouldOmitTenantColumn(stmt, p.rewriter) {
			origOmits := stmt.Omits
			stmt.Omits = append(slices.Clone(origOmits), tenantColumn)
			defer func() { stmt.Omits = origOmits }()
		}
		pool := stmt.ConnPool
		stmt.ConnPool = &scopedPool{ConnPool: pool, statement: stmt, rewriter: p.rewriter}
		defer func() { stmt.ConnPool = pool }()
		original(db)
	}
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

// wrapRow rewrites before QueryRowContext, whose interface cannot return an error.
func (p *Plugin) wrapRow(original func(*gorm.DB)) func(*gorm.DB) {
	return func(db *gorm.DB) {
		if shouldSkip(db) {
			original(db)
			return
		}
		callbacks.BuildQuerySQL(db)
		if db.Error != nil {
			return
		}
		stmt := db.Statement
		query, args, err := p.rewriter.Rewrite(stmt.Context, stmt.SQL.String(), stmt.Vars)
		if err != nil {
			db.AddError(err)
			if rows, _ := db.Get("rows"); rows == false {
				stmt.Dest = rejectedRow(stmt.Context, db, err)
			}
			return
		}
		setSQL(stmt, query, args)
		original(db)
	}
}

// rejectedRow makes Row().Scan return the policy error without using the database.
func rejectedRow(ctx context.Context, db *gorm.DB, err error) *sql.Row {
	if ctx == nil {
		ctx = context.Background()
	}
	pool := sql.OpenDB(rejectedConnection{err: err})
	row := pool.QueryRowContext(context.WithoutCancel(ctx), "")
	if closeErr := pool.Close(); closeErr != nil && db != nil {
		db.AddError(errors.Join(err, closeErr))
	}
	return row
}

type rejectedConnection struct{ err error }

func (c rejectedConnection) Connect(context.Context) (driver.Conn, error) { return nil, c.err }
func (c rejectedConnection) Driver() driver.Driver                        { return c }
func (c rejectedConnection) Open(string) (driver.Conn, error)             { return nil, c.err }

type scopedPool struct {
	gorm.ConnPool
	statement *gorm.Statement
	rewriter  *Rewriter
}

func (p *scopedPool) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	query, args, err := p.rewriter.Rewrite(ctx, query, args)
	if err != nil {
		return nil, err
	}
	setSQL(p.statement, query, args)
	return p.ConnPool.ExecContext(ctx, query, args...)
}

func (p *scopedPool) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	query, args, err := p.rewriter.Rewrite(ctx, query, args)
	if err != nil {
		return nil, err
	}
	setSQL(p.statement, query, args)
	return p.ConnPool.QueryContext(ctx, query, args...)
}

func (p *scopedPool) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	query, args, err := p.rewriter.Rewrite(ctx, query, args)
	if err != nil {
		if p.statement != nil && p.statement.DB != nil {
			p.statement.DB.AddError(err)
			return rejectedRow(ctx, p.statement.DB, err)
		}
		return rejectedRow(ctx, nil, err)
	}
	setSQL(p.statement, query, args)
	return p.ConnPool.QueryRowContext(ctx, query, args...)
}

func setSQL(stmt *gorm.Statement, query string, args []any) {
	if stmt == nil {
		return
	}
	stmt.SQL.Reset()
	stmt.SQL.WriteString(query)
	stmt.Vars = args
}
