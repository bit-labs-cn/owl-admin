package datascope

import (
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PluginName 是插件的注册名。
const PluginName = "owl_admin_datascope"

const callbackName = "owl_admin_datascope:filter"

// Plugin 是数据范围的 GORM 插件。
// 它只在主表命中策略、上下文里带数据范围时介入，其余情况完全不改动 SQL。
type Plugin struct {
	registry *Registry
}

// NewPlugin 创建数据范围插件。
func NewPlugin(registry *Registry) *Plugin {
	return &Plugin{registry: registry}
}

// Name 实现 gorm.Plugin。
func (p *Plugin) Name() string {
	return PluginName
}

// Initialize 把过滤回调挂在 SELECT / UPDATE / DELETE 之前。
// 在 gorm 构建 SQL 之前补 clause.Where，最终 SQL 由 dialector 按方言生成。
func (p *Plugin) Initialize(db *gorm.DB) error {
	if err := db.Callback().Query().Before("gorm:query").Register(callbackName, p.filter); err != nil {
		return err
	}

	// Row 回调覆盖 Rows / Scan / Row，它们不经过 Query 回调。
	if err := db.Callback().Row().Before("gorm:row").Register(callbackName, p.filter); err != nil {
		return err
	}

	if err := db.Callback().Update().Before("gorm:update").Register(callbackName, p.filter); err != nil {
		return err
	}

	if err := db.Callback().Delete().Before("gorm:delete").Register(callbackName, p.filter); err != nil {
		return err
	}

	return nil
}

func (p *Plugin) filter(tx *gorm.DB) {
	if tx.Error != nil || tx.Statement == nil {
		return
	}

	ctx := tx.Statement.Context
	if ctx == nil || IsBypass(ctx) {
		return
	}

	scope, scoped := ScopeFromContext(ctx)
	if scoped && scope.Unrestricted {
		return
	}

	table, ref, ok := tableRef(tx.Statement)
	if !ok {
		return
	}

	policy, ok := p.registry.Lookup(table)
	if !ok {
		return
	}

	var expr clause.Expression
	switch {
	case scoped:
		expr = policy(ref, scope)
	case IsAuthenticated(ctx):
		// 已登录但没有数据范围，说明 DataScope 中间件漏挂。
		// 保持 expr 为空，下面按拒绝处理：否则漏挂中间件就是静默查到全量数据。
	default:
		// 没有登录用户（登录流程、定时任务、迁移、seeder、单测），不介入。
		return
	}

	if expr == nil {
		expr = denyExpr()
	}

	tx.Statement.AddClause(clause.Where{Exprs: []clause.Expression{expr}})
}

// denyExpr 是范围为空时的恒假条件。宁可查不到，也不能退化成查全表。
func denyExpr() clause.Expression {
	return clause.Expr{SQL: "1 = 0"}
}

// tableRef 解析查询主表名与 WHERE 里应该使用的引用名（表名或别名）。
// 派生表 (?) as t、Raw SQL 无法判断真实主表，跳过不处理。
func tableRef(stmt *gorm.Statement) (table string, ref string, ok bool) {
	if stmt.TableExpr != nil {
		sql := strings.TrimSpace(stmt.TableExpr.SQL)
		if sql == "" || len(stmt.TableExpr.Vars) > 0 || strings.HasPrefix(sql, "(") {
			return "", "", false
		}

		table = baseTableName(sql)
		if table == "" {
			return "", "", false
		}

		ref = strings.TrimSpace(stmt.Table)
		if ref == "" {
			ref = table
		}
		return table, ref, true
	}

	if stmt.Table == "" {
		return "", "", false
	}
	return stmt.Table, stmt.Table, true
}

// baseTableName 从 "admin_legal_event AS e"、"public.admin_user" 这类写法里取出真实表名。
func baseTableName(sql string) string {
	fields := strings.Fields(sql)
	if len(fields) == 0 {
		return ""
	}

	name := fields[0]
	if strings.EqualFold(name, "AS") || strings.HasPrefix(name, "(") {
		return ""
	}

	if idx := strings.LastIndexByte(name, '.'); idx >= 0 {
		name = name[idx+1:]
	}
	return strings.Trim(name, "\"`[]")
}
