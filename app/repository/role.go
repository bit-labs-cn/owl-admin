package repository

import (
	"context"

	"bit-labs.cn/owl-admin/app/datascope"
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl/contract"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm"
)

type RoleRepositoryInterface interface {
	Save(role *model.Role) error
	Detail(id any) (*model.Role, error)
	Options() (list []RoleItem, err error)
	// ListAll 返回全部角色（用于导入名称解析）。
	ListAll() ([]model.Role, error)
	GetRolesMenuIDs(roleID ...string) ([]string, error)
	// ReplaceMenus 只重写角色与菜单的关联，供分配菜单使用。
	ReplaceMenus(roleID uint, menus []model.Menu) error
	Unique(id uint, name string, code string) (*model.Role, bool)
	Retrieve(page, pageSize int, fn func(db *gorm.DB)) (count int64, list []model.Role, err error)
	contract.WithContext[RoleRepositoryInterface]
}

type RoleRepository struct {
	db  *gorm.DB
	ctx context.Context
	db.BaseRepository[model.Role]
}

var _ RoleRepositoryInterface = (*RoleRepository)(nil)

func NewRoleRepository(d *gorm.DB) RoleRepositoryInterface {
	return &RoleRepository{
		db:             d,
		BaseRepository: db.NewBaseRepository[model.Role](d),
	}
}

// Save 保存角色资料与数据范围，不动菜单关联。
// 菜单存在内存注册表里、admin_menu 表为空，从库里读回来的 Menus 永远是空切片；
// 在这里 Replace 会把已授权菜单清空（保存数据权限、改角色名都会踩到）。分配菜单走 ReplaceMenus。
func (i *RoleRepository) Save(role *model.Role) error {
	err := i.db.Omit("Menus", "ScopeDepts").Save(role).Error
	if err != nil {
		return err
	}
	// 未设置自定义部门时不要清掉已有关联。分配菜单会走这里，只改菜单。
	if role.ScopeDepts == nil {
		return nil
	}
	return db.ReplaceJoinTable(i.db, role, "ScopeDepts", role.ScopeDepts)
}

// ReplaceMenus 只重写角色与菜单的关联。
func (i *RoleRepository) ReplaceMenus(roleID uint, menus []model.Menu) error {
	role := &model.Role{BaseModel: db.BaseModel{ID: roleID}}
	return db.ReplaceJoinTable(i.db, role, "Menus", menus)
}

// WithContext 设置上下文
func (i *RoleRepository) WithContext(ctx context.Context) RoleRepositoryInterface {
	// 返回副本而不是原地改 db：仓储在容器里是单例，原地改会让并发请求互相覆盖上下文。
	cloned := *i
	cloned.db = i.db.WithContext(ctx)
	cloned.ctx = ctx
	cloned.BaseRepository.WithContext(ctx)
	return &cloned
}

// Detail 角色详情。数据范围是内置配置，不受业务数据范围过滤，必须加载完整。
func (i *RoleRepository) Detail(id any) (*model.Role, error) {
	var role model.Role
	err := i.db.WithContext(datascope.WithBypass(i.ctx)).
		Where("id = ?", id).
		Preload("Menus").
		Preload("ScopeDepts").
		First(&role).Error
	return &role, err
}

func (i *RoleRepository) Retrieve(page, pageSize int, fn func(db *gorm.DB)) (count int64, list []model.Role, err error) {
	return i.BaseRepository.Retrieve(page, pageSize, fn)
}

// Unique 唯一性校验
func (i *RoleRepository) Unique(id uint, name string, code string) (*model.Role, bool) {
	return i.BaseRepository.Unique(id, func(db *gorm.DB) {
		db.Where("name = ? or code = ?", name, code)
	})
}

// GetRolesMenuIDs 获取多个角色所拥有的菜单ID
func (i *RoleRepository) GetRolesMenuIDs(roleIDs ...string) (result []string, err error) {
	err = i.db.Where("role_id in ?", roleIDs).Model(&model.RoleMenu{}).Select("menu_id").Scan(&result).Error
	return
}

type RoleItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Options 角色下拉选择列表
func (i *RoleRepository) Options() (result []RoleItem, err error) {
	i.db.Model(&model.Role{}).Scan(&result)
	return
}

func (i *RoleRepository) ListAll() ([]model.Role, error) {
	var list []model.Role
	err := i.db.Order("id asc").Find(&list).Error
	return list, err
}
