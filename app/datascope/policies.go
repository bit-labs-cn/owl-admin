package datascope

import (
	"gorm.io/gorm/clause"
)

// TableUser 是用户表，本人始终可见。
const TableUser = "admin_user"

// TableDept 是部门表，只返回范围内部门。
const TableDept = "admin_dept"

// PolicyFunc 按主表引用名生成数据范围条件。ref 是查询里引用主表的名称（表名或别名）。
// 返回 nil 表示没有任何可用条件，插件会注入恒假条件，不会退化成全量。
type PolicyFunc func(ref string, scope Scope) clause.Expression

// Registry 保存「主表 → 数据范围条件」的映射。
// 插件只按主表查策略：joined 表、子查询、派生表和 Raw SQL 不自动处理。
type Registry struct {
	policies map[string]PolicyFunc
}

// NewRegistry 创建策略表并装入 owl-admin 内置表的策略。
func NewRegistry() *Registry {
	registry := &Registry{policies: make(map[string]PolicyFunc)}
	registerBuiltinPolicies(registry)
	return registry
}

// Register 登记或覆盖一张表的数据范围策略。子系统需要隔离自己的业务表时调用。
func (r *Registry) Register(table string, policy PolicyFunc) {
	if r == nil || table == "" || policy == nil {
		return
	}
	r.policies[table] = policy
}

// Lookup 返回表对应的策略。
func (r *Registry) Lookup(table string) (PolicyFunc, bool) {
	if r == nil {
		return nil, false
	}
	policy, ok := r.policies[table]
	return policy, ok
}

// registerBuiltinPolicies 登记 admin 与通知中心的表。
// 平台配置（菜单、接口、字典、角色、用户组、OAuth 客户端、定时任务等）没有部门归属，不在这里登记。
func registerBuiltinPolicies(r *Registry) {
	// 用户表：本人 ∪ 范围内部门的成员。
	r.Register(TableUser, func(ref string, scope Scope) clause.Expression {
		return userInScopeCond(ref, "id", scope)
	})

	// 部门表：只返回范围内部门，外加用户自己的部门（「仅本人」范围也要能看到自己的归属）。
	r.Register(TableDept, func(ref string, scope Scope) clause.Expression {
		ids := append(make([]uint, 0, len(scope.DeptIDs)+len(scope.OwnDeptIDs)), scope.DeptIDs...)
		ids = append(ids, scope.OwnDeptIDs...)
		if len(ids) == 0 {
			return nil
		}
		return clause.IN{Column: columnRef(ref, "id"), Values: uintValues(uniqueIDs(ids))}
	})

	// 记录上直接带用户列的表：本人 ∪ 范围内部门的成员。
	for _, table := range []string{
		"admin_login_log",
		"admin_operation_log",
		"admin_oauth_grant",
		"admin_legal_event",
		"notification_recipient",
		"notification_delivery",
	} {
		r.Register(table, userColumnPolicy("user_id"))
	}
	r.Register("notification_schedule", userColumnPolicy("sender_id"))

	// 消息：发送人在范围内，或接收人在范围内。
	// 只按发送人过滤会让收件人看不到自己收到的通知，只按接收人过滤会让发送人看不到自己发的通知。
	r.Register("notification_message", messagePolicy)
}

// userColumnPolicy 生成按记录上的用户列过滤的策略。
func userColumnPolicy(column string) PolicyFunc {
	return func(ref string, scope Scope) clause.Expression {
		return userInScopeCond(ref, column, scope)
	}
}

// userInScopeCond 生成「列值属于可见用户」的条件。
// 可见用户 = 本人 ∪ 范围内部门的成员，与 admin_user 的策略保持一致：
// 用户部门在 admin_user_dept，不能直接拿用户 ID 当部门比较。
func userInScopeCond(ref string, column string, scope Scope) clause.Expression {
	col := columnRef(ref, column)

	exprs := make([]clause.Expression, 0, 2)
	if scope.UserID != 0 {
		exprs = append(exprs, clause.Eq{Column: col, Value: scope.UserID})
	}
	if len(scope.DeptIDs) > 0 {
		exprs = append(exprs, clause.Expr{
			SQL:  "? IN (SELECT user_id FROM admin_user_dept WHERE dept_id IN ?)",
			Vars: []interface{}{col, scope.DeptIDs},
		})
	}
	if len(exprs) == 0 {
		return nil
	}
	return orExpr(exprs)
}

// messagePolicy 让一条消息在「我发的」或「发给范围内的人」时可见。
func messagePolicy(ref string, scope Scope) clause.Expression {
	sender := columnRef(ref, "sender_id")
	messageID := columnRef(ref, "id")

	exprs := make([]clause.Expression, 0, 4)
	if scope.UserID != 0 {
		exprs = append(exprs,
			clause.Eq{Column: sender, Value: scope.UserID},
			clause.Expr{
				SQL:  "EXISTS (SELECT 1 FROM notification_recipient nr WHERE nr.message_id = ? AND nr.deleted_at IS NULL AND nr.user_id = ?)",
				Vars: []interface{}{messageID, scope.UserID},
			},
		)
	}
	if len(scope.DeptIDs) > 0 {
		exprs = append(exprs,
			clause.Expr{
				SQL:  "? IN (SELECT user_id FROM admin_user_dept WHERE dept_id IN ?)",
				Vars: []interface{}{sender, scope.DeptIDs},
			},
			clause.Expr{
				SQL:  "EXISTS (SELECT 1 FROM notification_recipient nr WHERE nr.message_id = ? AND nr.deleted_at IS NULL AND nr.user_id IN (SELECT user_id FROM admin_user_dept WHERE dept_id IN ?))",
				Vars: []interface{}{messageID, scope.DeptIDs},
			},
		)
	}
	if len(exprs) == 0 {
		return nil
	}
	return orExpr(exprs)
}

// columnRef 用 clause.Column 引用列，让 GORM 按方言加引号，避免手写别名拼接。
func columnRef(ref string, name string) clause.Column {
	return clause.Column{Table: ref, Name: name}
}

func uintValues(ids []uint) []interface{} {
	values := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		values = append(values, id)
	}
	return values
}

// uniqueIDs 去重并保持顺序，避免策略里重复绑定同一个部门。
func uniqueIDs(ids []uint) []uint {
	seen := make(map[uint]struct{}, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func orExpr(exprs []clause.Expression) clause.Expression {
	if len(exprs) == 1 {
		return exprs[0]
	}
	return clause.Or(exprs...)
}
