package service

import (
	"context"
	"errors"

	"bit-labs.cn/owl-admin/app/datascope"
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
	deptRepo repository.DeptRepositoryInterface
	locker   redis.LockerFactory
	validate *validatorv10.Validate
}

func NewDeptService(
	deptRepo repository.DeptRepositoryInterface,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
) *DeptService {
	return &DeptService{
		deptRepo: deptRepo,
		locker:   locker,
		validate: validate,
	}
}

// validateParentChain 校验目标父部门存在且可见，并沿着祖先链检测环路。
func (i DeptService) validateParentChain(ctx context.Context, deptID, parentID uint) error {
	seen := map[uint]bool{deptID: true}
	repo := i.deptRepo.WithContext(ctx)
	for parent := parentID; parent != 0; {
		if seen[parent] {
			return errContract.NewBizError("DEPT_CYCLE", "父部门关系形成循环")
		}
		seen[parent] = true
		dept, err := repo.Detail(parent)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return DeptNotFound()
			}
			return err
		}
		if dept.ParentId <= 0 {
			break
		}
		parent = uint(dept.ParentId)
	}
	return nil
}

// requireDeptVisible 用一次普通查询确认部门存在且对当前用户可见。
// 数据范围由 GORM 插件过滤，查不到就是不可见。
func (i DeptService) requireDeptVisible(ctx context.Context, deptID uint) error {
	if deptID == 0 {
		return DeptNotFound()
	}
	if _, err := i.deptRepo.WithContext(ctx).Detail(deptID); err != nil {
		return DeptNotFound()
	}
	return nil
}

// requireRootAllowed 受限用户不能新建根部门，否则新部门落在范围外，建完自己也看不到。
func (i DeptService) requireRootAllowed(ctx context.Context) error {
	scope, ok := datascope.ScopeFromContext(ctx)
	if ok && !scope.Unrestricted {
		return DataScopeDenied()
	}
	return nil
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

	// 新建时父部门必须存在且在数据范围内；受限用户不能建范围外的根部门。
	if req.ParentId > 0 {
		if err := i.requireDeptVisible(ctx, uint(req.ParentId)); err != nil {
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
	if err := l.Lock("dept:update-parent"); err != nil {
		return err
	}
	defer l.Unlock()

	// 目标部门与新的父部门都必须可见，避免把部门挪到范围外。
	if err := i.requireDeptVisible(ctx, req.ID); err != nil {
		return err
	}
	if req.ParentId > 0 {
		if err := i.validateParentChain(ctx, req.ID, uint(req.ParentId)); err != nil {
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
	if err := i.requireDeptVisible(ctx, id); err != nil {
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

	count, list, err = i.deptRepo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Order("sort asc, id asc")
	})
	if err != nil {
		return 0, nil, err
	}

	// 数据范围由插件过滤。父节点被过滤掉时把节点挂到根，前端 handleTree 才能正常渲染成多棵树。
	// 超管看到的是全量分页，父节点可能只是不在本页，不能重挂。
	if scope, ok := datascope.ScopeFromContext(ctx); ok && !scope.Unrestricted {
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
