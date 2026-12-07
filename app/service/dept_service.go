package service

import (
	"context"

	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	errContract "bit-labs.cn/owl/contract/errors"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/jinzhu/copier"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

const (
	CodeDeptExists   = "DEPT_EXISTS"
	CodeDeptNotFound = "DEPT_NOT_FOUND"
)

func DeptExists() *errContract.BizError {
	return errContract.NewBizError(CodeDeptExists, "部门已存在")
}

func DeptNotFound() *errContract.BizError {
	return errContract.NewBizError(CodeDeptNotFound, "部门不存在")
}

type DeptService struct {
	deptRepo  repository.DeptRepositoryInterface
	dataScope *DataScopeService
	locker    redis.LockerFactory
	validate  *validatorv10.Validate
}

func NewDeptService(
	deptRepo repository.DeptRepositoryInterface,
	dataScope *DataScopeService,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
) *DeptService {
	return &DeptService{
		deptRepo:  deptRepo,
		dataScope: dataScope,
		locker:    locker,
		validate:  validate,
	}
}

// requireDeptInScope 校验目标部门在当前登录用户的数据范围内。没有登录用户时不限制。
func (i *DeptService) requireDeptInScope(ctx context.Context, deptID uint) error {
	if i.dataScope == nil {
		return nil
	}
	scope, ok, err := i.dataScope.ResolveActor(ctx)
	if err != nil || !ok || scope.Unrestricted {
		return err
	}
	if !scope.AllowsDept(deptID) {
		return DataScopeDenied()
	}
	return nil
}

// requireRootAllowed 受限用户不能新建根部门，否则新部门落在范围外，建完自己也看不到。
func (i *DeptService) requireRootAllowed(ctx context.Context) error {
	if i.dataScope == nil {
		return nil
	}
	scope, ok, err := i.dataScope.ResolveActor(ctx)
	if err != nil || !ok || scope.Unrestricted {
		return err
	}
	return DataScopeDenied()
}

type CreateDeptReq struct {
	Name        string `gorm:"comment:部门名称" json:"name" validate:"required,max=64" label:"部门名称"`                                  // 部门名称
	ParentId    int    `gorm:"comment:父级部门" json:"parentId,string" validate:"omitempty"`                                          // 父级部门
	Level       uint   `gorm:"comment:部门层级" json:"level" validate:"omitempty"`                                                    // 部门层级
	Sort        uint   `gorm:"comment:排序" json:"sort" validate:"omitempty"`                                                       // 排序
	Status      uint   `gorm:"comment:状态" json:"status" validate:"omitempty,oneof=1 2" label:"状态"`                                // 状态(1启用,2禁用)
	Description string `gorm:"comment:描述" json:"description" binding:"omitempty,max=255" validate:"omitempty,max=255" label:"描述"` // 描述
}

type UpdateDeptReq struct {
	ID uint `json:"id,string,omitempty"` // 部门ID
	CreateDeptReq
}

type RetrieveDeptReq struct {
	router.PageReq
	NameLike string `json:"name" form:"name" validate:"omitempty,max=64" label:"部门名称"`      // 部门名称模糊搜索
	Status   uint   `json:"status" form:"status" validate:"omitempty,oneof=1 2" label:"状态"` // 状态(1启用,2禁用)
}

// CreateDept 创建部门
// 就算 CreateDeptReq 直接使用了 model.Dept 作为了结构体，但是也要单独声明 CreateDeptReq 来接收参数，因为这样可扩展性更高
func (i DeptService) CreateDept(ctx context.Context, req *CreateDeptReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("dept:create"); err != nil {
		return err
	}
	defer l.Unlock()

	// 新建时父部门必须在数据范围内；受限用户不能建范围外的根部门。
	if req.ParentId > 0 {
		if err := i.requireDeptInScope(ctx, uint(req.ParentId)); err != nil {
			return err
		}
	} else if err := i.requireRootAllowed(ctx); err != nil {
		return err
	}

	// 创建前唯一性校验：parent_id + name 不能重复。
	if i.deptRepo.WithContext(ctx).Unique(0, req.ParentId, req.Name) {
		return DeptExists()
	}

	var dept model.Dept
	err := copier.Copy(&dept, req)
	if err != nil {
		return err
	}

	return i.deptRepo.WithContext(ctx).Create(&dept)
}

func (i DeptService) UpdateDept(ctx context.Context, req *UpdateDeptReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("dept:update:" + cast.ToString(req.ID)); err != nil {
		return err
	}
	defer l.Unlock()

	// 目标部门与新的父部门都必须在范围内，避免把部门挪到范围外。
	if err := i.requireDeptInScope(ctx, req.ID); err != nil {
		return err
	}
	if req.ParentId > 0 {
		if err := i.requireDeptInScope(ctx, uint(req.ParentId)); err != nil {
			return err
		}
	} else if err := i.requireRootAllowed(ctx); err != nil {
		return err
	}

	// 更新前唯一性校验：排除自身记录后，parent_id + name 不能重复。
	if i.deptRepo.WithContext(ctx).Unique(req.ID, req.ParentId, req.Name) {
		return DeptExists()
	}

	var dept model.Dept
	err := copier.Copy(&dept, req)
	if err != nil {
		return err
	}

	return i.deptRepo.WithContext(ctx).Update(&dept)
}
func (i DeptService) DeleteDept(ctx context.Context, id uint) error {
	if err := i.requireDeptInScope(ctx, id); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("dept:delete:" + cast.ToString(id)); err != nil {
		return err
	}
	defer l.Unlock()

	return i.deptRepo.WithContext(ctx).Delete(id)
}

func (i DeptService) RetrieveDepts(ctx context.Context, req *RetrieveDeptReq) (count int64, list []model.Dept, err error) {
	if err := i.validate.Struct(req); err != nil {
		return 0, nil, err
	}

	scope, scoped, err := i.scopeFor(ctx)
	if err != nil {
		return 0, nil, err
	}

	count, list, err = i.deptRepo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Order("sort asc, id asc")
		if scoped && !scope.Unrestricted {
			if len(scope.DeptIDs) == 0 {
				tx.Where("1 = 0")
				return
			}
			tx.Where("admin_dept.id IN ?", scope.DeptIDs)
		}
	})
	if err != nil {
		return 0, nil, err
	}
	// 父节点被过滤掉时把节点挂到根，前端 handleTree 才能正常渲染成多棵树。
	if scoped && !scope.Unrestricted {
		visible := make(map[uint]struct{}, len(list))
		for _, dept := range list {
			visible[dept.ID] = struct{}{}
		}
		for n := range list {
			if list[n].ParentId == 0 {
				continue
			}
			if _, ok := visible[uint(list[n].ParentId)]; !ok {
				list[n].ParentId = 0
			}
		}
	}
	return count, list, err
}

// scopeFor 解析当前登录用户的数据范围。没有登录用户时返回 ok=false，不套范围。
func (i DeptService) scopeFor(ctx context.Context) (DataScope, bool, error) {
	if i.dataScope == nil {
		return DataScope{}, false, nil
	}
	return i.dataScope.ResolveActor(ctx)
}
