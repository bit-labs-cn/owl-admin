// Package datascope 把 owl-admin 的数据权限做成 GORM 插件。
//
// 请求进入时解析一次数据范围放进上下文，插件在 Query / Row / Update / Delete
// 回调里往 clause 语法树补 WHERE，由 GORM 按方言生成最终 SQL。业务 service 只写业务
// 查询，不再自己拼数据范围条件；数据隔离不参与业务判断。
package datascope

import (
	"context"

	errContract "bit-labs.cn/owl/contract/errors"
	"bit-labs.cn/owl/provider/db"
)

// CodeDenied 是数据范围外的统一业务错误码。
const CodeDenied = "DATA_SCOPE_DENIED"

// Denied 返回数据范围外的业务错误。
func Denied() *errContract.BizError {
	return errContract.NewBizError(CodeDenied, "无权访问该数据")
}

// Scope 是当前登录用户解析后的数据范围。
type Scope struct {
	// Unrestricted 为 true 时不附加任何条件（超管或任一启用角色是全部数据）。
	Unrestricted bool
	// UserID 是当前用户，本人始终可见。
	UserID uint
	// DeptIDs 是可见部门，已去重并展开下级。
	DeptIDs []uint
	// OwnDeptIDs 是当前用户自己所属的部门。
	// 部门表用它兜底，保证「仅本人」范围的人也能看到自己的部门，不污染用户列表的可见范围。
	OwnDeptIDs []uint
	// IncludeSelf 表示范围里显式包含「仅本人」。
	IncludeSelf bool
}

// AllowsDept 判断部门是否在范围内。内存数据（Redis 会话等）用它做判断。
func (s Scope) AllowsDept(deptID uint) bool {
	if s.Unrestricted {
		return true
	}
	if deptID == 0 {
		return false
	}
	for _, id := range s.DeptIDs {
		if id == deptID {
			return true
		}
	}
	return false
}

// AllowsUser 判断目标用户是否在范围内：目标就是本人，或部门有交集。
// 本人始终可见，与 admin_user 策略保持一致。
func (s Scope) AllowsUser(userID uint, deptIDs []uint) bool {
	if s.Unrestricted {
		return true
	}
	if userID != 0 && userID == s.UserID {
		return true
	}

	allowed := make(map[uint]struct{}, len(s.DeptIDs))
	for _, id := range s.DeptIDs {
		allowed[id] = struct{}{}
	}
	for _, id := range deptIDs {
		if _, ok := allowed[id]; ok {
			return true
		}
	}
	return false
}

type scopeContextKey struct{}

// ContextKeyUserID 是登录用户 ID 在请求上下文里的键，由认证中间件写入。
const ContextKeyUserID = "user_id"

// IsAuthenticated 报告上下文是否属于已登录请求。
// PermissionCheck 认证通过后写入 user_id；后台任务、迁移、seeder 和单测没有这个键。
func IsAuthenticated(ctx context.Context) bool {
	if ctx == nil {
		return false
	}

	switch id := ctx.Value(ContextKeyUserID).(type) {
	case uint:
		return id != 0
	case int:
		return id != 0
	case uint64:
		return id != 0
	case string:
		return id != "" && id != "0"
	}
	return false
}

// WithScope 把解析好的数据范围放进上下文，插件据此过滤同一个请求里的查询。
func WithScope(ctx context.Context, scope Scope) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, scopeContextKey{}, scope)
}

// ScopeFromContext 取出当前请求的数据范围。没有解析过（登录、定时任务、迁移、单测）时 ok 为 false，插件不介入。
func ScopeFromContext(ctx context.Context) (Scope, bool) {
	if ctx == nil {
		return Scope{}, false
	}
	scope, ok := ctx.Value(scopeContextKey{}).(Scope)
	return scope, ok
}

// WithBypass 跳过数据范围。唯一性校验、身份查询这类必须看全量数据的地方使用。
func WithBypass(ctx context.Context) context.Context {
	return db.WithBypass(ctx)
}

// IsBypass 报告当前上下文是否要求跳过数据范围。
func IsBypass(ctx context.Context) bool {
	return db.IsBypass(ctx)
}
