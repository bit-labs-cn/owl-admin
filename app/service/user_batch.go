package service

import (
	"context"

	"bit-labs.cn/owl-admin/app/event"
	"bit-labs.cn/owl-admin/app/repository"
	errContract "bit-labs.cn/owl/contract/errors"
	contractEvent "bit-labs.cn/owl/contract/event"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

const (
	UserBatchMaxIDs = 100

	CodeUserBatchEmpty   = "USER_BATCH_EMPTY"
	CodeUserBatchTooMany = "USER_BATCH_TOO_MANY"
)

func UserBatchEmpty() *errContract.BizError {
	return errContract.NewBizError(CodeUserBatchEmpty, "请选择要操作的用户")
}

func UserBatchTooMany() *errContract.BizError {
	return errContract.NewBizError(CodeUserBatchTooMany, "单次最多操作 100 个用户")
}

// BatchUserIDsReq 批量操作用户 ID 列表
type BatchUserIDsReq struct {
	IDs []string `json:"ids" validate:"required,min=1,max=100,dive,required" label:"用户ID列表"`
}

// BatchChangeUserStatusReq 批量修改用户状态
type BatchChangeUserStatusReq struct {
	BatchUserIDsReq
	Status int `json:"status" validate:"oneof=1 2" label:"状态"`
}

// BatchAssignUserRolesReq 批量分配角色（覆盖原有角色）
type BatchAssignUserRolesReq struct {
	BatchUserIDsReq
	RoleIDs []string `json:"roleIDs" validate:"omitempty,dive,required" label:"角色ID列表"`
}

// BatchAssignUserDeptReq 批量设置归属部门；parentId 为空表示清空部门
type BatchAssignUserDeptReq struct {
	BatchUserIDsReq
	DeptID string `json:"parentId" validate:"omitempty" label:"归属部门"`
}

func normalizeBatchUserIDs(ids []string) ([]uint, error) {
	if len(ids) == 0 {
		return nil, UserBatchEmpty()
	}
	if len(ids) > UserBatchMaxIDs {
		return nil, UserBatchTooMany()
	}
	out := make([]uint, 0, len(ids))
	seen := map[uint]struct{}{}
	for _, raw := range ids {
		id := cast.ToUint(raw)
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, UserBatchEmpty()
	}
	if len(out) > UserBatchMaxIDs {
		return nil, UserBatchTooMany()
	}
	return out, nil
}

// BatchDeleteUsers 批量删除用户
func (i *UserService) BatchDeleteUsers(ctx context.Context, req *BatchUserIDsReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	ids, err := normalizeBatchUserIDs(req.IDs)
	if err != nil {
		return err
	}
	if err := i.ensureUsersNotSuperAdmin(ctx, ids...); err != nil {
		return err
	}
	if err := i.ensureUsersNotTenantAdmin(ctx, ids...); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:batch-delete"); err != nil {
		return err
	}
	defer l.Unlock()

	anyIDs := make([]any, len(ids))
	for n, id := range ids {
		anyIDs[n] = id
	}

	return i.userRepo.WithContext(ctx).Delete(anyIDs...)
}

// BatchChangeUserStatus 批量启用/停用用户
func (i *UserService) BatchChangeUserStatus(ctx context.Context, req *BatchChangeUserStatusReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	ids, err := normalizeBatchUserIDs(req.IDs)
	if err != nil {
		return err
	}
	if err := i.ensureUsersNotSuperAdmin(ctx, ids...); err != nil {
		return err
	}
	if err := i.ensureUsersNotTenantAdmin(ctx, ids...); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:batch-status"); err != nil {
		return err
	}
	defer l.Unlock()

	return i.userRepo.WithContext(ctx).UpdateStatusByIDs(ids, req.Status)
}

// BatchAssignUserRoles 批量覆盖分配角色
func (i *UserService) BatchAssignUserRoles(ctx context.Context, req *BatchAssignUserRolesReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	ids, err := normalizeBatchUserIDs(req.IDs)
	if err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:batch-roles"); err != nil {
		return err
	}
	defer l.Unlock()

	roleUintIDs, roleStrIDs := normalizeBatchRoleIDs(req.RoleIDs)

	return i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repo := repository.NewUserRepository(tx).WithContext(ctx)
		visibleIDs, err := repo.FindVisibleIDs(ids)
		if err != nil {
			return err
		}
		if len(visibleIDs) != len(ids) {
			return UserNotFound()
		}
		if err := repo.ReplaceRoles(ids, roleUintIDs); err != nil {
			return err
		}
		for _, uid := range ids {
			if err := i.publishAssignedRoles(ctx, tx, uid, roleStrIDs); err != nil {
				return err
			}
		}
		return nil
	})
}

func normalizeBatchRoleIDs(raw []string) ([]uint, []string) {
	if len(raw) == 0 {
		return nil, []string{}
	}
	uintIDs := make([]uint, 0, len(raw))
	strIDs := make([]string, 0, len(raw))
	seen := make(map[uint]struct{}, len(raw))
	for _, s := range raw {
		id := cast.ToUint(s)
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		uintIDs = append(uintIDs, id)
		strIDs = append(strIDs, cast.ToString(id))
	}
	return uintIDs, strIDs
}

func (i *UserService) publishAssignedRoles(ctx context.Context, tx *gorm.DB, userID uint, roleIDs []string) error {
	evt, err := contractEvent.NewEvent(event.AssignRoleToUser, &AssignRoleToUser{UserID: userID, RoleIDs: roleIDs}, contractEvent.WithPriority(contractEvent.PriorityHigh))
	if err != nil {
		return err
	}
	return i.eventBus.PublishTx(ctx, tx, evt)
}

// BatchAssignUserDept 批量设置归属部门
func (i *UserService) BatchAssignUserDept(ctx context.Context, req *BatchAssignUserDeptReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}
	ids, err := normalizeBatchUserIDs(req.IDs)
	if err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("user:batch-dept"); err != nil {
		return err
	}
	defer l.Unlock()

	var deptID uint
	if req.DeptID != "" {
		deptID = cast.ToUint(req.DeptID)
		if deptID == 0 {
			return DeptNotFound()
		}
		// 校验部门真实存在且对当前用户可见
		if _, err := i.deptRepo.WithContext(ctx).Detail(deptID); err != nil {
			return DeptNotFound()
		}
	}

	return i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		repo := repository.NewUserRepository(tx).WithContext(ctx)
		visibleIDs, err := repo.FindVisibleIDs(ids)
		if err != nil {
			return err
		}
		if len(visibleIDs) != len(ids) {
			return UserNotFound()
		}
		return repo.ReplaceDept(ids, deptID)
	})
}
