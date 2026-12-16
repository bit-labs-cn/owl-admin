package model

import (
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/db"
	"gorm.io/gorm/schema"
)

var _ schema.Tabler = (*Role)(nil)
var _ schema.Tabler = (*RoleMenu)(nil)
var _ schema.Tabler = (*RoleDept)(nil)

// 角色启用状态。与 Role.Enable 写入的值一致；停用仍是 0，创建校验里的 2 本次不改。
const RoleStatusEnabled = 1

// 数据范围。0 表示未指定，解析时按全部数据处理，避免旧角色加列后突然看不见数据。
const (
	DataScopeUnspecified  = 0 // 未指定
	DataScopeAll          = 1 // 全部数据
	DataScopeCustom       = 2 // 自定义部门，只含勾选的部门
	DataScopeDept         = 3 // 本部门
	DataScopeDeptAndChild = 4 // 本部门及下级
	DataScopeSelf         = 5 // 仅本人
)

// DataScopeLabel 返回数据范围的可读名称。未选择时列表显示「未选择」，查询仍按全部数据。
func DataScopeLabel(scope int) string {
	switch scope {
	case DataScopeUnspecified:
		return "未选择"
	case DataScopeAll:
		return "全部数据"
	case DataScopeCustom:
		return "自定义部门"
	case DataScopeDept:
		return "本部门"
	case DataScopeDeptAndChild:
		return "本部门及下级"
	case DataScopeSelf:
		return "仅本人"
	default:
		return "未知范围"
	}
}

type Role struct {
	db.BaseModel
	tenant.Owned
	Status    int    `gorm:"comment:角色状态" json:"status"`
	Name      string `gorm:"comment:角色名称;type:string;size:128" json:"name"`
	Code      string `gorm:"comment:角色编码;type:string;size:64" json:"code"`
	Remark    string `gorm:"comment:角色描述" json:"remark"`
	DataScope int    `gorm:"comment:数据范围;not null;default:0" json:"dataScope"`

	DataScopeName string `gorm:"-" json:"dataScopeName,omitempty"`

	Menus      []Menu `gorm:"many2many:admin_role_menu;joinForeignKey:role_id;References:id;JoinReferences:menu_id" json:"menus"`
	ScopeDepts []Dept `gorm:"many2many:admin_role_dept;joinForeignKey:role_id;References:id;JoinReferences:dept_id" json:"scopeDepts,omitempty"`
}

func (i *Role) TableName() string {
	return "admin_role"
}
func (i *Role) SetMenus(menus []Menu) {
	i.Menus = menus
}
func (i *Role) Enable() {
	i.Status = RoleStatusEnabled
}
func (i *Role) Disable() {
	i.Status = 0
}

// RoleMenu 用户和角色的菜单
type RoleMenu struct {
	tenant.Owned
	RoleID uint   `json:"roleID" gorm:"comment:角色id;index"`
	MenuID string `json:"menuID" gorm:"comment:菜单id;index"`
}

func (i *RoleMenu) TableName() string {
	return "admin_role_menu"
}

// RoleDept 角色自定义数据范围勾选的部门。只记录勾选的部门，不自动包含下级。
type RoleDept struct {
	tenant.Owned
	RoleID uint `json:"roleID,string" gorm:"comment:角色id;uniqueIndex:uk_role_dept"`
	DeptID uint `json:"deptID,string" gorm:"comment:部门id;uniqueIndex:uk_role_dept"`
}

func (RoleDept) TableName() string {
	return "admin_role_dept"
}
