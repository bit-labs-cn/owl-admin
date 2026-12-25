package v1

import (
	"bit-labs.cn/owl-admin/app/model"
	"bit-labs.cn/owl-admin/app/tenant"
	"bit-labs.cn/owl/provider/router"
	"github.com/gin-gonic/gin"
)

var _ router.Handler = (*MenuHandle)(nil)

type MenuHandle struct {
	menuRepo *router.MenuRepository
}

func NewMenuHandle(menuManager *router.MenuRepository) *MenuHandle {
	return &MenuHandle{menuRepo: menuManager}
}
func (i MenuHandle) ModuleName() (en string, zh string) {
	return "menu", "菜单管理"
}

func (i MenuHandle) visibleMenus(c *gin.Context) []*router.Menu {
	menus := i.menuRepo.GetMenusWithBtn()
	if i.isSuperAdmin(c) {
		if _, ok := tenant.ID(c.Request.Context()); !ok {
			return tenant.FilterMenusForPlatformMode(menus)
		}
		return menus
	}
	return tenant.FilterMenusForTenant(menus, false)
}

func (i MenuHandle) isSuperAdmin(c *gin.Context) bool {
	if v, ok := c.Get("user"); ok {
		if u, ok := v.(*model.User); ok && u != nil {
			return u.IsSuperAdmin
		}
	}
	return false
}

// @Summary		获取可分配菜单
// @Description	获取当前租户可用范围内的菜单（含按钮）用于权限分配
// @Tags			菜单管理
// @Produce		json
// @Success		200	{object}	router.Resp	"操作成功"
// @Router			/api/v1/menus/assignable [GET]
func (i MenuHandle) Assignable(c *gin.Context) {
	menus := i.visibleMenus(c)
	router.Success(c, menus)
}

// @Summary		获取菜单列表
// @Description	获取当前租户可用范围内的菜单用于前端渲染
// @Tags			菜单管理
// @Produce		json
// @Success		200	{object}	router.Resp	"操作成功"
// @Router			/api/v1/menus [GET]
func (i MenuHandle) Menus(c *gin.Context) {
	menus := i.visibleMenus(c)
	router.Success(c, menus)
}
