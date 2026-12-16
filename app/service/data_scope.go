package service

import (
	"context"
	"sort"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	errContract "bit-labs.cn/owl/contract/errors"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

const CodeDataScopeDenied = datascope.CodeDenied

// DataScopeDenied 返回数据范围外的业务错误。
func DataScopeDenied() *errContract.BizError {
	return datascope.Denied()
}

// DataScopeService 按角色上的数据范围解析当前用户能看到的部门或本人。
// 业务服务不再自己拼范围条件：范围在请求入口解析一次，写进上下文，由 GORM 插件统一注入 SQL。
type DataScopeService struct {
	db *gorm.DB
}

func NewDataScopeService(db *gorm.DB) *DataScopeService {
	return &DataScopeService{db: db}
}

// Resolve 从数据库读取用户的启用角色和部门，合并成数据范围。
// 多角色取并集：任一角色是全部数据则不限制；部门范围合并；仅本人与部门用 OR。
// 停用角色不参与。没有任何启用角色时只能看自己。
func (s *DataScopeService) Resolve(ctx context.Context, user *model.User) (datascope.Scope, error) {
	if s == nil || s.db == nil {
		scope := datascope.Scope{Unrestricted: true}
		if user != nil {
			scope.UserID = user.ID
		}
		return scope, nil
	}
	if user == nil || user.ID == 0 {
		return datascope.Scope{Unrestricted: true}, nil
	}
	if user.IsSuperAdmin || user.IsTenantAdmin {
		return datascope.Scope{Unrestricted: true, UserID: user.ID}, nil
	}

	// 解析范围自己的查询不能受范围过滤：请求上下文已带登录用户 ID，
	// 若不走 bypass，部门与自定义部门查询会被插件判为「有登录无范围」而拒绝，
	// 导致「本部门及下级」「自定义部门」解析成空范围。
	ctx = db.WithBypass(ctx)

	var roleIDs []uint
	if err := s.db.WithContext(ctx).
		Table("admin_user_role").
		Where("user_id = ?", user.ID).
		Pluck("role_id", &roleIDs).Error; err != nil {
		return datascope.Scope{}, err
	}

	var roles []model.Role
	if len(roleIDs) > 0 {
		if err := s.db.WithContext(ctx).
			Preload("ScopeDepts").
			Where("id IN ?", roleIDs).
			Find(&roles).Error; err != nil {
			return datascope.Scope{}, err
		}
	}

	var userDeptIDs []uint
	if err := s.db.WithContext(ctx).
		Table("admin_user_dept").
		Where("user_id = ?", user.ID).
		Pluck("dept_id", &userDeptIDs).Error; err != nil {
		return datascope.Scope{}, err
	}

	var depts []model.Dept
	if err := s.db.WithContext(ctx).Select("id", "parent_id").Find(&depts).Error; err != nil {
		return datascope.Scope{}, err
	}

	return mergeDataScope(user.ID, roles, userDeptIDs, depts), nil
}

// VisibleUserIDs 返回数据范围内的用户 ID 集合。
// 返回 nil 表示不限制（超管或全部数据范围），调用方应跳过过滤；
// 返回空 map 表示范围内没有任何用户，调用方应返回空列表。
// 只用于 Redis 会话这类内存数据，数据库查询交给插件过滤。
func (s *DataScopeService) VisibleUserIDs(ctx context.Context) (map[uint]struct{}, error) {
	scope, ok := datascope.ScopeFromContext(ctx)
	if !ok || scope.Unrestricted {
		return nil, nil
	}
	if s == nil || s.db == nil {
		return map[uint]struct{}{}, nil
	}

	var ids []uint
	if err := s.db.WithContext(ctx).Model(&model.User{}).Pluck("admin_user.id", &ids).Error; err != nil {
		return nil, err
	}

	out := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
	}
	return out, nil
}

func mergeDataScope(userID uint, roles []model.Role, userDeptIDs []uint, depts []model.Dept) datascope.Scope {
	enabled := 0
	scope := datascope.Scope{UserID: userID}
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
			return datascope.Scope{Unrestricted: true, UserID: userID}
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
		return datascope.Scope{UserID: userID, IncludeSelf: true, OwnDeptIDs: mapKeys(collectIDs(userDeptIDs))}
	}

	// 有部门范围时并入用户自己的部门，保证受限管理员至少能看到自己所属部门，
	// 否则新建用户后连自己创建的记录都看不到。
	if len(deptSet) > 0 {
		for _, id := range userDeptIDs {
			if id != 0 {
				deptSet[id] = struct{}{}
			}
		}
	}

	scope.OwnDeptIDs = mapKeys(collectIDs(userDeptIDs))
	scope.DeptIDs = mapKeys(deptSet)
	return scope
}

// collectIDs 把部门 ID 收进集合，过滤掉哨兵 0。
func collectIDs(ids []uint) map[uint]struct{} {
	set := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		if id != 0 {
			set[id] = struct{}{}
		}
	}
	return set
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
