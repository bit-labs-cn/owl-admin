package service

import (
	"context"
	"sort"
	"strings"

	"bit-labs.cn/owl-admin/app/model"
	errContract "bit-labs.cn/owl/contract/errors"
	"gorm.io/gorm"
)

const CodeDataScopeDenied = "DATA_SCOPE_DENIED"

func DataScopeDenied() *errContract.BizError {
	return errContract.NewBizError(CodeDataScopeDenied, "无权访问该数据")
}

type actorContextKey struct{}

// WithActor 把当前登录用户放进上下文。数据范围按这次请求的用户解析，不读 JWT 里的角色快照。
func WithActor(ctx context.Context, user *model.User) context.Context {
	if user == nil {
		return ctx
	}
	return context.WithValue(ctx, actorContextKey{}, user)
}

// ActorFromContext 取出当前登录用户。没有用户时表示内部调用或测试，不套数据范围。
func ActorFromContext(ctx context.Context) (*model.User, bool) {
	user, ok := ctx.Value(actorContextKey{}).(*model.User)
	if !ok || user == nil || user.ID == 0 {
		return nil, false
	}
	return user, true
}

// DataScope 是当前用户解析后的数据范围。
// 其他子系统调用 Resolve 得到它，再用 Apply 拼进自己的查询。
type DataScope struct {
	// Unrestricted 为 true 时不附加条件。超管，或任一启用角色是全部数据、未指定时如此。
	Unrestricted bool
	// UserID 是当前用户。IncludeSelf 为 true 时，本人的记录可见。
	UserID uint
	// DeptIDs 是可见部门，已去重。自定义部门不展开下级；本部门及下级已经展开。
	DeptIDs []uint
	// IncludeSelf 表示范围里包含「仅本人」，可以和部门范围同时成立。
	IncludeSelf bool
}

// DataScopeService 按角色上的数据范围解析当前用户能看到的部门或本人。
type DataScopeService struct {
	db *gorm.DB
}

func NewDataScopeService(db *gorm.DB) *DataScopeService {
	return &DataScopeService{db: db}
}

// Resolve 从数据库读取用户的启用角色和部门，合并成数据范围。
// 多角色取并集：任一角色是全部数据则不限制；部门范围合并；仅本人与部门用 OR。
// 停用角色不参与。没有任何启用角色时只能看自己。
func (s *DataScopeService) Resolve(ctx context.Context, user *model.User) (DataScope, error) {
	if user == nil || user.ID == 0 {
		return DataScope{}, nil
	}
	if user.IsSuperAdmin {
		return DataScope{Unrestricted: true, UserID: user.ID}, nil
	}

	var roleIDs []uint
	if err := s.db.WithContext(ctx).
		Table("admin_user_role").
		Where("user_id = ?", user.ID).
		Pluck("role_id", &roleIDs).Error; err != nil {
		return DataScope{}, err
	}

	var roles []model.Role
	if len(roleIDs) > 0 {
		if err := s.db.WithContext(ctx).
			Preload("ScopeDepts").
			Where("id IN ?", roleIDs).
			Find(&roles).Error; err != nil {
			return DataScope{}, err
		}
	}

	var userDeptIDs []uint
	if err := s.db.WithContext(ctx).
		Table("admin_user_dept").
		Where("user_id = ?", user.ID).
		Pluck("dept_id", &userDeptIDs).Error; err != nil {
		return DataScope{}, err
	}

	var depts []model.Dept
	if err := s.db.WithContext(ctx).Select("id", "parent_id").Find(&depts).Error; err != nil {
		return DataScope{}, err
	}

	return mergeDataScope(user.ID, roles, userDeptIDs, depts), nil
}

// ResolveActor 解析当前登录用户的数据范围。没有登录用户（内部调用或测试）时 ok 为 false。
// 业务服务统一用这个方法取范围，不要各自读 JWT 里的角色快照。
func (s *DataScopeService) ResolveActor(ctx context.Context) (DataScope, bool, error) {
	actor, ok := ActorFromContext(ctx)
	if !ok || s == nil || s.db == nil {
		return DataScope{}, false, nil
	}
	scope, err := s.Resolve(ctx, actor)
	if err != nil {
		return DataScope{}, false, err
	}
	return scope, true, nil
}

// VisibleUserIDs 返回数据范围内的用户 ID 集合。
// 返回 nil 表示不限制（超管或全部数据范围），调用方应跳过过滤；
// 返回空 map 表示范围内没有任何用户，调用方应返回空列表。
func (s *DataScopeService) VisibleUserIDs(ctx context.Context, scope DataScope) (map[uint]struct{}, error) {
	if scope.Unrestricted {
		return nil, nil
	}
	if s == nil || s.db == nil {
		return map[uint]struct{}{}, nil
	}

	var ids []uint
	q := s.db.WithContext(ctx).Model(&model.User{}).Select("admin_user.id")
	if err := scope.ApplyUsers(q).Pluck("admin_user.id", &ids).Error; err != nil {
		return nil, err
	}

	out := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
	}
	return out, nil
}

// Apply 把数据范围拼进查询。
// deptColumn、ownerColumn 由调用方传入列名，不能来自请求参数。
// 两者都用不上，且范围不是全部数据时，查询结果为空。
func (s DataScope) Apply(tx *gorm.DB, deptColumn, ownerColumn string) *gorm.DB {
	if s.Unrestricted {
		return tx
	}

	var conds []string
	var args []any
	if deptColumn != "" && len(s.DeptIDs) > 0 {
		conds = append(conds, deptColumn+" IN ?")
		args = append(args, s.DeptIDs)
	}
	if s.IncludeSelf && ownerColumn != "" && s.UserID != 0 {
		conds = append(conds, ownerColumn+" = ?")
		args = append(args, s.UserID)
	}
	if len(conds) == 0 {
		return tx.Where("1 = 0")
	}
	return tx.Where(strings.Join(conds, " OR "), args...)
}

// ApplyUserColumn 按记录上的用户列套数据范围。
// 部门范围用 admin_user_dept 子查询匹配记录所属用户；仅本人用等值匹配；两者取 OR。
// 没有部门列的表（日志、授权、通知等）都用这个，不能直接拿用户 ID 当部门比较。
func (s DataScope) ApplyUserColumn(tx *gorm.DB, column string) *gorm.DB {
	if s.Unrestricted || tx == nil {
		return tx
	}
	if column == "" {
		return tx.Where("1 = 0")
	}

	var conds []string
	var args []any
	if len(s.DeptIDs) > 0 {
		conds = append(conds, column+" IN (SELECT user_id FROM admin_user_dept WHERE dept_id IN ?)")
		args = append(args, s.DeptIDs)
	}
	if s.IncludeSelf && s.UserID != 0 {
		conds = append(conds, column+" = ?")
		args = append(args, s.UserID)
	}
	if len(conds) == 0 {
		return tx.Where("1 = 0")
	}
	return tx.Where(strings.Join(conds, " OR "), args...)
}

// AllowsDept 判断部门是否在数据范围内。写操作校验归属部门时使用。
func (s DataScope) AllowsDept(deptID uint) bool {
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

// ApplyUsers 按部门成员或本人过滤用户表。用户部门在 admin_user_dept，不在用户表的一列上。
func (s DataScope) ApplyUsers(tx *gorm.DB) *gorm.DB {
	if s.Unrestricted {
		return tx
	}

	hasDept := len(s.DeptIDs) > 0
	if hasDept && s.IncludeSelf {
		return tx.Where(
			"admin_user.id = ? OR admin_user.id IN (SELECT user_id FROM admin_user_dept WHERE dept_id IN ?)",
			s.UserID, s.DeptIDs,
		)
	}
	if hasDept {
		return tx.Where(
			"admin_user.id IN (SELECT user_id FROM admin_user_dept WHERE dept_id IN ?)",
			s.DeptIDs,
		)
	}
	if s.IncludeSelf {
		return tx.Where("admin_user.id = ?", s.UserID)
	}
	return tx.Where("1 = 0")
}

// AllowsUser 判断目标用户是否落在范围内。部门有交集，或目标就是本人且范围包含仅本人时允许。
func (s DataScope) AllowsUser(userID uint, deptIDs []uint) bool {
	if s.Unrestricted {
		return true
	}
	if s.IncludeSelf && userID == s.UserID && userID != 0 {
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

func mergeDataScope(userID uint, roles []model.Role, userDeptIDs []uint, depts []model.Dept) DataScope {
	enabled := 0
	scope := DataScope{UserID: userID}
	deptSet := map[uint]struct{}{}

	for _, role := range roles {
		if role.Status != model.RoleStatusEnabled {
			continue
		}
		enabled++

		dataScope := role.DataScope
		if dataScope == model.DataScopeUnspecified {
			dataScope = model.DataScopeAll
		}

		switch dataScope {
		case model.DataScopeAll:
			return DataScope{Unrestricted: true, UserID: userID}
		case model.DataScopeCustom:
			for _, dept := range role.ScopeDepts {
				if dept.ID != 0 {
					deptSet[dept.ID] = struct{}{}
				}
			}
		case model.DataScopeDept:
			for _, id := range userDeptIDs {
				if id != 0 {
					deptSet[id] = struct{}{}
				}
			}
		case model.DataScopeDeptAndChild:
			for _, id := range expandDeptIDs(depts, userDeptIDs) {
				deptSet[id] = struct{}{}
			}
		case model.DataScopeSelf:
			scope.IncludeSelf = true
		}
	}

	if enabled == 0 {
		return DataScope{UserID: userID, IncludeSelf: true}
	}

	scope.DeptIDs = mapKeys(deptSet)
	return scope
}

func expandDeptIDs(depts []model.Dept, roots []uint) []uint {
	children := make(map[uint][]uint, len(depts))
	for _, dept := range depts {
		parentID := uint(dept.ParentId)
		children[parentID] = append(children[parentID], dept.ID)
	}

	seen := map[uint]struct{}{}
	var out []uint
	var walk func(id uint)
	walk = func(id uint) {
		if id == 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
		for _, childID := range children[id] {
			walk(childID)
		}
	}
	for _, root := range roots {
		walk(root)
	}
	return out
}

func mapKeys(set map[uint]struct{}) []uint {
	if len(set) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(set))
	for id := range set {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
