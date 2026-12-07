package service

import (
	"context"

	"bit-labs.cn/owl-admin/app/event"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/repository"
	errContract "bit-labs.cn/owl/contract/errors"
	contractEvent "bit-labs.cn/owl/contract/event"
	"bit-labs.cn/owl/contract/log"
	"bit-labs.cn/owl/provider/db"
	"bit-labs.cn/owl/provider/redis"
	"bit-labs.cn/owl/provider/router"
	validatorv10 "github.com/go-playground/validator/v10"
	"github.com/jinzhu/copier"
	"github.com/spf13/cast"
	"gorm.io/gorm"
)

const (
	CodeRoleExists   = "ROLE_EXISTS"
	CodeRoleNotFound = "ROLE_NOT_FOUND"
)

func RoleExists() *errContract.BizError {
	return errContract.NewBizError(CodeRoleExists, "角色已存在")
}

func RoleNotFound() *errContract.BizError {
	return errContract.NewBizError(CodeRoleNotFound, "角色不存在")
}

// CreateRoleReq 创建角色
type CreateRoleReq struct {
	Name   string `json:"name" validate:"required,min=2,max=32" label:"角色名称"`          // 角色名称
	Code   string `json:"code" validate:"required,alphanum,min=2,max=32" label:"角色编码"` // 角色编码
	Status int    `json:"status" validate:"omitempty,oneof=1 2" label:"状态"`            // 状态(1启用,2禁用)
	Remark string `json:"remark" validate:"omitempty,max=255" label:"备注"`              // 备注
}

// SaveRoleDataScopeReq 保存角色数据权限。新增角色时不带范围，在权限面板里点选后再保存。
type SaveRoleDataScopeReq struct {
	RoleID    uint     `json:"-" validate:"required" label:"角色ID"`
	DataScope int      `json:"dataScope" validate:"required,oneof=1 2 3 4 5" label:"数据范围"`
	DeptIDs   []string `json:"deptIds" validate:"omitempty,dive,numeric" label:"自定义部门"`
}

// UpdateRoleReq 更新角色
type UpdateRoleReq struct {
	ID uint `json:"id,string" validate:"required" label:"角色ID"` // 角色ID
	CreateRoleReq
}

// AssignMenuToRole 分配菜单给角色, 菜单和按钮权限
type AssignMenuToRole struct {
	RoleID  uint     `json:"roleID,string" validate:"required" label:"角色ID"` // 角色ID
	MenuIDs []string `json:"menuIds" validate:"required" label:"菜单ID列表"`     // 菜单ID列表
}

// AssignRoleToUser 分配角色给用户
type AssignRoleToUser struct {
	UserID  uint     `json:"userID,string" validate:"required" label:"用户ID"` // 用户ID
	RoleIDs []string `json:"roleIDs" validate:"required" label:"角色ID列表"`     // 角色ID列表
}

type RetrieveRoleReq struct {
	router.PageReq
	NameLike string `json:"name" form:"name" validate:"omitempty,max=32" label:"角色名称"`          // 名称模糊搜索
	CodeLike string `json:"code" form:"code" validate:"omitempty,alphanum,max=32" label:"角色编码"` // 角色编码
	Status   uint8  `json:"status" form:"status" validate:"omitempty,oneof=1 2" label:"状态"`     // 状态(1启用,2禁用)
}

// RoleService 角色服务
type RoleService struct {
	db.BaseRepository[model.Role]
	ctx      context.Context
	log      log.Logger
	validate *validatorv10.Validate

	roleRepo repository.RoleRepositoryInterface
	menuRepo *router.MenuRepository
	eventbus contractEvent.EventBus
	locker   redis.LockerFactory
	gormDB   *gorm.DB
}

func NewRoleService(
	menuManager *router.MenuRepository,
	roleRepo repository.RoleRepositoryInterface,
	bus contractEvent.EventBus,
	locker redis.LockerFactory,
	validate *validatorv10.Validate,
	gdb *gorm.DB,
) *RoleService {
	return &RoleService{
		menuRepo:       menuManager,
		roleRepo:       roleRepo,
		eventbus:       bus,
		locker:         locker,
		validate:       validate,
		BaseRepository: db.NewBaseRepository[model.Role](gdb),
		gormDB:         gdb,
	}
}
func (i *RoleService) WithContext(ctx context.Context) *RoleService {
	i.ctx = ctx
	return i
}
func (i *RoleService) CreateRole(ctx context.Context, req *CreateRoleReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("role:create"); err != nil {
		return err
	}
	defer l.Unlock()

	// 创建前唯一性校验：name 或 code 不能重复。
	if _, exists := i.roleRepo.WithContext(ctx).Unique(0, req.Name, req.Code); exists {
		return RoleExists()
	}

	var role model.Role
	err := copier.Copy(&role, req)
	if err != nil {
		return err
	}

	role.DataScope = model.DataScopeUnspecified
	role.ScopeDepts = []model.Dept{}
	role.Enable()

	return i.roleRepo.WithContext(ctx).Save(&role)
}

func (i *RoleService) UpdateRole(ctx context.Context, req *UpdateRoleReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("role:update:" + cast.ToString(req.ID)); err != nil {
		return err
	}
	defer l.Unlock()

	// 更新前唯一性校验：排除自身记录后，name 或 code 不能重复。
	if _, exists := i.roleRepo.WithContext(ctx).Unique(req.ID, req.Name, req.Code); exists {
		return RoleExists()
	}

	role, err := i.roleRepo.WithContext(ctx).Detail(req.ID)
	if err != nil {
		return err
	}

	err = copier.Copy(&role, req)
	if err != nil {
		return err
	}

	return i.roleRepo.WithContext(ctx).Save(role)
}

// SaveDataScope 保存角色数据权限。只改范围和自定义部门，不动菜单。
// Detail 读取单个角色，用于管理端编辑前回填。
func (i *RoleService) Detail(ctx context.Context, id uint) (*model.Role, error) {
	role, err := i.roleRepo.WithContext(ctx).Detail(id)
	if err != nil {
		return nil, err
	}
	role.DataScopeName = model.DataScopeLabel(role.DataScope)
	return role, nil
}

func (i *RoleService) SaveDataScope(ctx context.Context, req *SaveRoleDataScopeReq) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("role:data-scope:" + cast.ToString(req.RoleID)); err != nil {
		return err
	}
	defer l.Unlock()

	role, err := i.roleRepo.WithContext(ctx).Detail(req.RoleID)
	if err != nil {
		return err
	}

	depts, err := i.bindScopeDepts(ctx, req.DataScope, req.DeptIDs)
	if err != nil {
		return err
	}
	role.DataScope = req.DataScope
	role.ScopeDepts = depts

	return i.roleRepo.WithContext(ctx).Save(role)
}

// ChangeStatus 修改角色状态
func (i *RoleService) ChangeStatus(ctx context.Context, req *db.ChangeStatus) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("role:status:" + cast.ToString(req.ID)); err != nil {
		return err
	}
	defer l.Unlock()

	return i.BaseRepository.ChangeStatus(req)
}

func (i *RoleService) Options(ctx context.Context) (list []repository.RoleItem, err error) {
	return i.roleRepo.WithContext(ctx).Options()
}

// DeleteRole 删除角色
func (i *RoleService) DeleteRole(ctx context.Context, id uint) error {

	l := i.locker.New()
	if err := l.Lock("role:delete:" + cast.ToString(id)); err != nil {
		return err
	}
	defer l.Unlock()

	return i.BaseRepository.Delete(id)
}

func (i *RoleService) RetrieveRoles(ctx context.Context, req *RetrieveRoleReq) (count int64, list []model.Role, err error) {
	if err := i.validate.Struct(req); err != nil {
		return 0, nil, err
	}

	count, list, err = i.roleRepo.WithContext(ctx).Retrieve(req.Page, req.PageSize, func(tx *gorm.DB) {
		db.AppendWhereFromStruct(tx, req)
		tx.Preload("ScopeDepts")
		tx.Order("created_at desc")
	})
	if err != nil {
		return 0, nil, err
	}
	for n := range list {
		list[n].DataScopeName = model.DataScopeLabel(list[n].DataScope)
	}
	return count, list, nil
}

// bindScopeDepts 只有自定义部门才保留勾选部门，其它档位清空关联。
// 返回的切片非 nil，保存时会覆盖旧的部门关联。
func (i *RoleService) bindScopeDepts(ctx context.Context, dataScope int, deptIDs []string) ([]model.Dept, error) {
	if dataScope != model.DataScopeCustom {
		return []model.Dept{}, nil
	}

	ids := uniqueUintIDs(deptIDs)
	if len(ids) == 0 {
		return []model.Dept{}, nil
	}

	var count int64
	if err := i.gormDB.WithContext(ctx).Model(&model.Dept{}).Where("id IN ?", ids).Count(&count).Error; err != nil {
		return nil, err
	}
	if int(count) != len(ids) {
		return nil, DeptNotFound()
	}

	depts := make([]model.Dept, 0, len(ids))
	for _, id := range ids {
		depts = append(depts, model.Dept{BaseModel: db.BaseModel{ID: id}})
	}
	return depts, nil
}

func uniqueUintIDs(raw []string) []uint {
	seen := map[uint]struct{}{}
	ids := make([]uint, 0, len(raw))
	for _, item := range raw {
		id := cast.ToUint(item)
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

func (i *RoleService) AssignMenusToRole(ctx context.Context, req *AssignMenuToRole) error {
	if err := i.validate.Struct(req); err != nil {
		return err
	}

	l := i.locker.New()
	if err := l.Lock("role:assign-menus:" + cast.ToString(req.RoleID)); err != nil {
		return err
	}
	defer l.Unlock()

	role, err := i.roleRepo.WithContext(ctx).Detail(req.RoleID)
	if err != nil {
		return err
	}

	role.SetMenus(db.GetModelsByIDs[model.Menu](req.MenuIDs))

	assignEvt, err := contractEvent.NewEvent(event.AssignMenuToRole, req, contractEvent.WithPriority(contractEvent.PriorityHigh))
	if err != nil {
		return err
	}

	// 角色菜单与授权事件同事务提交：菜单存下来了，Casbin 策略就一定会被同步。
	return i.gormDB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 只重写菜单关联：Role 从库里读不到菜单，走 Save 会连带清空。
		if err := repository.NewRoleRepository(tx).ReplaceMenus(role.ID, role.Menus); err != nil {
			return err
		}
		return i.eventbus.PublishTx(ctx, tx, assignEvt)
	})
}

// GetRolesMenuIDs 获取角色的菜单IDs
func (i *RoleService) GetRolesMenuIDs(ctx context.Context, ids ...string) (result []string) {

	ds, err := i.roleRepo.WithContext(ctx).GetRolesMenuIDs(ids...)
	if err != nil {
		i.log.Error("获取角色菜单IDs失败", err)
		return nil
	}
	return ds
}
