package tenant

import (
	"context"
	"fmt"
	"maps"
	"math"
	"slices"

	pg "github.com/pganalyze/pg_query_go/v6"
	pgquery "github.com/wasilibs/go-pgquery"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const tenantColumn = "tenant_id"

// Rewriter classifies relations in one PostgreSQL schema and scopes tenant tables.
type Rewriter struct {
	dialect              string
	schema               string
	tables               map[string]bool
	membershipTables     map[string]string
	globalReadableTables map[string]bool
	platformWritesDenied map[string]bool
	platformAuditTables  map[string]bool
}

// NewRewriter registers tenant-owned tables and platform tables in schema.
func NewRewriter(schema string, tenantTables, platformTables []string) (*Rewriter, error) {
	if schema == "" {
		return nil, fmt.Errorf("tenant schema is required")
	}
	tables := make(map[string]bool, len(tenantTables)+len(platformTables))
	for _, table := range platformTables {
		tables[table] = false
	}
	for _, table := range tenantTables {
		if owned, exists := tables[table]; exists && !owned {
			return nil, fmt.Errorf("table %q is both tenant-owned and platform-owned", table)
		}
		tables[table] = true
	}
	return &Rewriter{schema: schema, tables: tables}, nil
}

// IsOwnedTable reports whether table is registered as tenant-owned.
func (r *Rewriter) IsOwnedTable(table string) bool {
	return r != nil && r.tables[table]
}

// Rewrite scopes a single GORM statement and binds the tenant as a new parameter.
func (r *Rewriter) Rewrite(ctx context.Context, sql string, args []any) (string, []any, error) {
	if r.dialect == "mysql" || r.dialect == "sqlite" {
		return r.rewriteAnonymous(ctx, sql, args)
	}
	query, params, _, err := r.rewriteSQL(ctx, sql, args)
	return query, params, err
}

// rewriteSQL also returns the INSERT target for dialect-specific upserts.
func (r *Rewriter) rewriteSQL(ctx context.Context, sql string, args []any) (string, []any, string, error) {
	if len(args) >= math.MaxInt32 {
		return "", nil, "", fmt.Errorf("%w: too many parameters", ErrUnsupportedSQL)
	}
	tree, err := pgquery.Parse(sql)
	if err != nil {
		return "", nil, "", fmt.Errorf("%w: parse PostgreSQL statement: %v", ErrUnsupportedSQL, err)
	}
	if len(tree.Stmts) != 1 {
		return "", nil, "", fmt.Errorf("%w: expected one statement", ErrUnsupportedSQL)
	}
	id, _ := ID(ctx)
	rw := rewrite{
		registry:      r,
		oauthLookup:   ctx != nil && ctx.Value(oauthLookupKey{}) == true,
		parameter:     int32(len(args) + 1),
		tenantID:      id,
		platformAdmin: IsPlatformAdmin(ctx),
		globalUser:    IsGlobalUser(ctx),
	}
	if err := rw.statement(tree.Stmts[0].Stmt, nil); err != nil {
		return "", nil, "", err
	}
	sql, err = pgquery.Deparse(tree)
	if err != nil {
		return "", nil, "", fmt.Errorf("%w: deparse PostgreSQL statement: %v", ErrUnsupportedSQL, err)
	}
	if rw.bound {
		args = append(slices.Clone(args), id)
	}
	target := tree.Stmts[0].Stmt.GetInsertStmt().GetRelation().GetRelname()
	return sql, args, target, nil
}

type oauthLookupKey struct{}

// WithOAuthClientLookup 供协议端点根据全局唯一的 client_id 解析所属租户。
func WithOAuthClientLookup(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauthLookupKey{}, true)
}

type rewrite struct {
	oauthLookup   bool
	registry      *Rewriter
	parameter     int32
	tenantID      string
	platformAdmin bool
	globalUser    bool
	bound         bool
}

// statement rewrites one query block and its nested statements in lexical scope.
func (rw *rewrite) statement(node *pg.Node, ctes map[string]bool) error {
	switch {
	case node.GetSelectStmt() != nil:
		return rw.selectStmt(node.GetSelectStmt(), ctes)
	case node.GetUpdateStmt() != nil:
		stmt := node.GetUpdateStmt()
		scope, err := rw.with(stmt.WithClause, ctes)
		if err != nil {
			return err
		}
		owned, err := rw.writeRelation(stmt.Relation)
		if err != nil {
			return err
		}
		if owned {
			for _, target := range stmt.TargetList {
				if target.GetResTarget().GetName() == tenantColumn {
					return fmt.Errorf("%w: cannot update tenant ownership", ErrUnsupportedSQL)
				}
			}
		}
		if err := rw.walk(stmt, scope, "from_clause", "relation", "with_clause"); err != nil {
			return err
		}
		stmt.WhereClause, err = rw.whereWrite(stmt.WhereClause, stmt.Relation, owned, stmt.FromClause, scope)
		return err
	case node.GetDeleteStmt() != nil:
		stmt := node.GetDeleteStmt()
		scope, err := rw.with(stmt.WithClause, ctes)
		if err != nil {
			return err
		}
		owned, err := rw.writeRelation(stmt.Relation)
		if err != nil {
			return err
		}
		if err := rw.walk(stmt, scope, "using_clause", "relation", "with_clause"); err != nil {
			return err
		}
		stmt.WhereClause, err = rw.whereWrite(stmt.WhereClause, stmt.Relation, owned, stmt.UsingClause, scope)
		return err
	case node.GetInsertStmt() != nil:
		return rw.insert(node.GetInsertStmt(), ctes)
	case node.GetTransactionStmt() != nil:
		switch node.GetTransactionStmt().Kind {
		case pg.TransactionStmtKind_TRANS_STMT_SAVEPOINT,
			pg.TransactionStmtKind_TRANS_STMT_ROLLBACK_TO,
			pg.TransactionStmtKind_TRANS_STMT_RELEASE:
			return nil
		default:
			return fmt.Errorf("%w: transaction command", ErrUnsupportedSQL)
		}
	default:
		return fmt.Errorf("%w: statement %T", ErrUnsupportedSQL, node.GetNode())
	}
}

func (rw *rewrite) selectStmt(stmt *pg.SelectStmt, ctes map[string]bool) error {
	if stmt.IntoClause != nil {
		return fmt.Errorf("%w: SELECT INTO", ErrUnsupportedSQL)
	}
	scope, err := rw.with(stmt.WithClause, ctes)
	if err != nil {
		return err
	}
	for _, child := range []*pg.SelectStmt{stmt.Larg, stmt.Rarg} {
		if child != nil {
			if err := rw.selectStmt(child, scope); err != nil {
				return err
			}
		}
	}
	if err := rw.walk(stmt, scope, "with_clause", "from_clause", "larg", "rarg"); err != nil {
		return err
	}
	stmt.WhereClause, err = rw.where(stmt.WhereClause, nil, false, stmt.FromClause, scope)
	return err
}

func (rw *rewrite) insert(stmt *pg.InsertStmt, ctes map[string]bool) error {
	scope, err := rw.with(stmt.WithClause, ctes)
	if err != nil {
		return err
	}
	owned, err := rw.writeRelation(stmt.Relation)
	if err != nil {
		return err
	}
	if !owned {
		return rw.walk(stmt, scope, "relation", "with_clause")
	}

	values := stmt.SelectStmt.GetSelectStmt()
	if values == nil || len(stmt.Cols) == 0 {
		return fmt.Errorf("%w: tenant INSERT requires explicit columns", ErrUnsupportedSQL)
	}
	for _, column := range stmt.Cols {
		if column.GetResTarget().GetName() == tenantColumn {
			return fmt.Errorf("%w: tenant INSERT cannot supply tenant_id", ErrUnsupportedSQL)
		}
	}
	if stmt.OnConflictClause.GetAction() == pg.OnConflictAction_ONCONFLICT_UPDATE {
		for _, target := range stmt.OnConflictClause.TargetList {
			if target.GetResTarget().GetName() == tenantColumn {
				return fmt.Errorf("%w: cannot update tenant ownership", ErrUnsupportedSQL)
			}
		}
		filter, err := rw.filter(stmt.Relation)
		if err != nil {
			return err
		}
		stmt.OnConflictClause.WhereClause = and(stmt.OnConflictClause.WhereClause, []*pg.Node{filter})
	}

	parameter, err := rw.paramForTable(stmt.Relation.GetRelname())
	if err != nil {
		return err
	}
	colsCount := len(stmt.Cols)
	if len(values.ValuesLists) > 0 {
		for _, row := range values.ValuesLists {
			list := row.GetList()
			if list == nil || len(list.Items) != colsCount {
				return fmt.Errorf("%w: INSERT column/value count mismatch", ErrUnsupportedSQL)
			}
			list.Items = append(list.Items, parameter)
		}
		stmt.Cols = append(stmt.Cols, &pg.Node{Node: &pg.Node_ResTarget{ResTarget: &pg.ResTarget{Name: tenantColumn}}})
		return rw.walk(stmt, scope, "relation", "with_clause")
	}

	// INSERT INTO ... SELECT ...: 先按词法作用域重写 SELECT，再为所有查询分支补齐 tenant_id 投影。
	if err := rw.selectStmt(values, scope); err != nil {
		return err
	}
	if err := appendInsertSelectParam(values, colsCount, parameter); err != nil {
		return err
	}
	stmt.Cols = append(stmt.Cols, &pg.Node{Node: &pg.Node_ResTarget{ResTarget: &pg.ResTarget{Name: tenantColumn}}})
	return rw.walk(stmt, scope, "relation", "with_clause", "select_stmt")
}

func appendInsertSelectParam(stmt *pg.SelectStmt, colsCount int, param *pg.Node) error {
	if stmt == nil {
		return fmt.Errorf("%w: empty INSERT SELECT", ErrUnsupportedSQL)
	}
	if stmt.Op != pg.SetOperation_SETOP_NONE || stmt.Larg != nil || stmt.Rarg != nil {
		if err := appendInsertSelectParam(stmt.Larg, colsCount, param); err != nil {
			return err
		}
		return appendInsertSelectParam(stmt.Rarg, colsCount, param)
	}
	if len(stmt.TargetList) != colsCount {
		return fmt.Errorf("%w: INSERT SELECT column/target count mismatch", ErrUnsupportedSQL)
	}
	stmt.TargetList = append(stmt.TargetList, &pg.Node{
		Node: &pg.Node_ResTarget{ResTarget: &pg.ResTarget{Val: param}},
	})
	return nil
}

// with registers a CTE only in the scopes where PostgreSQL resolves its name.
func (rw *rewrite) with(clause *pg.WithClause, inherited map[string]bool) (map[string]bool, error) {
	if clause == nil {
		return inherited, nil
	}
	scope := make(map[string]bool, len(inherited)+len(clause.Ctes))
	maps.Copy(scope, inherited)
	if clause.Recursive {
		for _, node := range clause.Ctes {
			scope[node.GetCommonTableExpr().Ctename] = true
		}
	}
	for _, node := range clause.Ctes {
		cte := node.GetCommonTableExpr()
		if err := rw.statement(cte.Ctequery, scope); err != nil {
			return nil, err
		}
		scope[cte.Ctename] = true
	}
	return scope, nil
}

func (rw *rewrite) where(existing *pg.Node, target *pg.RangeVar, owned bool, sources []*pg.Node, ctes map[string]bool) (*pg.Node, error) {
	var filters []*pg.Node
	if owned {
		filter, err := rw.filter(target)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}
	for _, source := range sources {
		conditions, err := rw.source(source, ctes)
		if err != nil {
			return nil, err
		}
		filters = append(filters, conditions...)
	}
	return and(existing, filters), nil
}

func (rw *rewrite) whereWrite(existing *pg.Node, target *pg.RangeVar, owned bool, sources []*pg.Node, ctes map[string]bool) (*pg.Node, error) {
	var filters []*pg.Node
	if owned {
		filter, err := rw.filter(target)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	} else if joinTable, isMember := rw.registry.membershipTables[target.GetRelname()]; isMember && !rw.globalUser {
		filter, err := rw.membershipFilter(target, joinTable)
		if err != nil {
			return nil, err
		}
		filters = append(filters, filter)
	}
	for _, source := range sources {
		conditions, err := rw.source(source, ctes)
		if err != nil {
			return nil, err
		}
		filters = append(filters, conditions...)
	}
	return and(existing, filters), nil
}

// source returns predicates that must still be placed outside this FROM item.
func (rw *rewrite) source(node *pg.Node, ctes map[string]bool) ([]*pg.Node, error) {
	switch {
	case node.GetRangeVar() != nil:
		ref := node.GetRangeVar()
		// 放行 PostgreSQL 只读系统目录视图查询（如 GORM Migrator、元数据自省）。
		if ref.Catalogname == "" && (ref.Schemaname == "information_schema" || ref.Schemaname == "pg_catalog") {
			return nil, nil
		}
		owned, err := rw.relation(ref, ctes)
		if err != nil {
			return nil, err
		}
		if joinTable, isMember := rw.registry.membershipTables[ref.Relname]; isMember {
			if rw.globalUser {
				return nil, nil
			}
			filter, err := rw.membershipFilter(ref, joinTable)
			if err != nil {
				return nil, err
			}
			return []*pg.Node{filter}, nil
		}
		if !owned {
			return nil, nil
		}
		if rw.oauthLookup && rw.tenantID == "" && ref.Relname == "admin_oauth_client" {
			return nil, nil
		}
		if rw.globalUser && rw.tenantID == "" && rw.registry.globalReadableTables[ref.Relname] {
			return nil, nil
		}
		if rw.platformAdmin && rw.tenantID == "" && rw.registry.platformAuditTables[ref.Relname] {
			return nil, nil
		}
		filter, err := rw.filter(ref)
		if err != nil {
			return nil, err
		}
		return []*pg.Node{filter}, nil
	case node.GetRangeSubselect() != nil:
		return nil, rw.statement(node.GetRangeSubselect().Subquery, ctes)
	case node.GetJoinExpr() != nil:
		return rw.join(node.GetJoinExpr(), ctes)
	default:
		return nil, fmt.Errorf("%w: FROM item %T", ErrUnsupportedSQL, node.GetNode())
	}
}

// join places predicates from the nullable side in ON to preserve unmatched rows.
func (rw *rewrite) join(join *pg.JoinExpr, ctes map[string]bool) ([]*pg.Node, error) {
	left, err := rw.source(join.Larg, ctes)
	if err != nil {
		return nil, err
	}
	right, err := rw.source(join.Rarg, ctes)
	if err != nil {
		return nil, err
	}
	if err := rw.walk(join.Quals, ctes); err != nil {
		return nil, err
	}
	if len(left)+len(right) == 0 {
		return nil, nil
	}
	if join.Alias != nil {
		return nil, fmt.Errorf("%w: aliased join over a tenant table", ErrUnsupportedSQL)
	}
	switch join.Jointype {
	case pg.JoinType_JOIN_INNER:
		return append(left, right...), nil
	case pg.JoinType_JOIN_RIGHT:
		left, right = right, left
	case pg.JoinType_JOIN_LEFT:
	default:
		return nil, fmt.Errorf("%w: join type %s over a tenant table", ErrUnsupportedSQL, join.Jointype)
	}
	if len(right) != 0 && (join.IsNatural || len(join.UsingClause) != 0 || join.Quals == nil) {
		return nil, fmt.Errorf("%w: outer join requires ON for the tenant table", ErrUnsupportedSQL)
	}
	join.Quals = and(join.Quals, right)
	return left, nil
}

// relation resolves CTE references and pins registered physical tables to their schema.
func (rw *rewrite) relation(ref *pg.RangeVar, ctes map[string]bool) (bool, error) {
	if ref == nil || ref.Catalogname != "" || ref.Schemaname != "" && ref.Schemaname != rw.registry.schema {
		return false, fmt.Errorf("%w: relation outside the registered schema", ErrUnsupportedSQL)
	}
	if ref.Schemaname == "" && ctes[ref.Relname] {
		return false, nil
	}
	owned, exists := rw.registry.tables[ref.Relname]
	if !exists {
		return false, fmt.Errorf("%w: table %q is not registered", ErrUnsupportedSQL, ref.Relname)
	}
	ref.Schemaname = rw.registry.schema
	return owned, nil
}

func (rw *rewrite) writeRelation(ref *pg.RangeVar) (bool, error) {
	owned, err := rw.relation(ref, nil)
	if err != nil {
		return false, err
	}
	if rw.tenantID != "" && !rw.platformAdmin && rw.registry.platformWritesDenied[ref.Relname] {
		return false, fmt.Errorf("%w: tenant cannot modify platform table %q", ErrUnsupportedSQL, ref.Relname)
	}
	return owned, nil
}

func (rw *rewrite) param() (*pg.Node, error) {
	if rw.tenantID == "" {
		return nil, ErrMissingID
	}
	rw.bound = true
	return &pg.Node{Node: &pg.Node_ParamRef{ParamRef: &pg.ParamRef{Number: rw.parameter}}}, nil
}

func (rw *rewrite) paramForTable(table string) (*pg.Node, error) {
	if rw.tenantID == "" && !(rw.platformAdmin && rw.tenantID == "" && rw.registry.platformAuditTables[table]) {
		return nil, ErrMissingID
	}
	rw.bound = true
	return &pg.Node{Node: &pg.Node_ParamRef{ParamRef: &pg.ParamRef{Number: rw.parameter}}}, nil
}

func (rw *rewrite) filter(ref *pg.RangeVar) (*pg.Node, error) {
	table := ref.Relname
	if ref.Alias != nil {
		if len(ref.Alias.Colnames) != 0 {
			return nil, fmt.Errorf("%w: tenant table with column aliases", ErrUnsupportedSQL)
		}
		table = ref.Alias.Aliasname
	}
	parameter, err := rw.param()
	if err != nil {
		return nil, err
	}
	return &pg.Node{Node: &pg.Node_AExpr{AExpr: &pg.A_Expr{
		Kind: pg.A_Expr_Kind_AEXPR_OP,
		Name: []*pg.Node{stringNode("=")},
		Lexpr: &pg.Node{Node: &pg.Node_ColumnRef{ColumnRef: &pg.ColumnRef{
			Fields: []*pg.Node{stringNode(table), stringNode(tenantColumn)},
		}}},
		Rexpr: parameter,
	}}}, nil
}

func stringNode(value string) *pg.Node {
	return &pg.Node{Node: &pg.Node_String_{String_: &pg.String{Sval: value}}}
}

func intNode(value int32) *pg.Node {
	return &pg.Node{Node: &pg.Node_AConst{AConst: &pg.A_Const{
		Val: &pg.A_Const_Ival{Ival: &pg.Integer{Ival: value}},
	}}}
}

func colRef(table, column string) *pg.Node {
	return &pg.Node{Node: &pg.Node_ColumnRef{ColumnRef: &pg.ColumnRef{
		Fields: []*pg.Node{stringNode(table), stringNode(column)},
	}}}
}

func eqExpr(left, right *pg.Node) *pg.Node {
	return &pg.Node{Node: &pg.Node_AExpr{AExpr: &pg.A_Expr{
		Kind:  pg.A_Expr_Kind_AEXPR_OP,
		Name:  []*pg.Node{stringNode("=")},
		Lexpr: left,
		Rexpr: right,
	}}}
}

func (rw *rewrite) membershipFilter(ref *pg.RangeVar, joinTable string) (*pg.Node, error) {
	table := ref.Relname
	if ref.Alias != nil {
		if len(ref.Alias.Colnames) != 0 {
			return nil, fmt.Errorf("%w: tenant table with column aliases", ErrUnsupportedSQL)
		}
		table = ref.Alias.Aliasname
	}
	parameter, err := rw.param()
	if err != nil {
		return nil, err
	}
	const alias = "_owl_tu"
	whereNode := and(nil, []*pg.Node{
		eqExpr(colRef(alias, "user_id"), colRef(table, "id")),
		eqExpr(colRef(alias, tenantColumn), parameter),
		eqExpr(colRef(alias, "status"), intNode(1)),
		{Node: &pg.Node_NullTest{NullTest: &pg.NullTest{
			Arg:          colRef(alias, "deleted_at"),
			Nulltesttype: pg.NullTestType_IS_NULL,
		}}},
	})
	subquery := &pg.SelectStmt{
		TargetList: []*pg.Node{
			{Node: &pg.Node_ResTarget{ResTarget: &pg.ResTarget{Val: intNode(1)}}},
		},
		FromClause: []*pg.Node{
			{Node: &pg.Node_RangeVar{RangeVar: &pg.RangeVar{
				Schemaname: rw.registry.schema,
				Relname:    joinTable,
				Inh:        true,
				Alias:      &pg.Alias{Aliasname: alias},
			}}},
		},
		WhereClause: whereNode,
	}
	return &pg.Node{Node: &pg.Node_SubLink{SubLink: &pg.SubLink{
		SubLinkType: pg.SubLinkType_EXISTS_SUBLINK,
		Subselect:   &pg.Node{Node: &pg.Node_SelectStmt{SelectStmt: subquery}},
	}}}, nil
}

func and(existing *pg.Node, predicates []*pg.Node) *pg.Node {
	if len(predicates) == 0 {
		return existing
	}
	if existing != nil {
		predicates = append([]*pg.Node{existing}, predicates...)
	}
	if len(predicates) == 1 {
		return predicates[0]
	}
	return &pg.Node{Node: &pg.Node_BoolExpr{BoolExpr: &pg.BoolExpr{
		Boolop: pg.BoolExprType_AND_EXPR,
		Args:   predicates,
	}}}
}

// walk discovers subqueries in arbitrary expression positions.
func (rw *rewrite) walk(message protoreflect.ProtoMessage, ctes map[string]bool, skip ...string) error {
	ref := message.ProtoReflect()
	if !ref.IsValid() {
		return nil
	}
	if node, ok := message.(*pg.Node); ok && node.GetSelectStmt() != nil {
		return rw.selectStmt(node.GetSelectStmt(), ctes)
	}
	var err error
	ref.Range(func(field protoreflect.FieldDescriptor, value protoreflect.Value) bool {
		if field.Kind() != protoreflect.MessageKind || slices.Contains(skip, string(field.Name())) {
			return true
		}
		if !field.IsList() {
			err = rw.walk(value.Message().Interface(), ctes)
			return err == nil
		}
		list := value.List()
		for i := 0; i < list.Len(); i++ {
			if err = rw.walk(list.Get(i).Message().Interface(), ctes); err != nil {
				return false
			}
		}
		return true
	})
	return err
}
