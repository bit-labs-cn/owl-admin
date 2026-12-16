package tenant

import (
	"bit-labs.cn/owl/provider/router"
	"bit-labs.cn/owl/utils"
)

// platformMenuNames lists menu directories and leaf components reserved for platform administrators.
var platformMenuNames = map[string]bool{
	"UnifiedIdentity":     true,
	"SystemOAuthClient":   true,
	"SystemOAuthGrant":    true,
	"SystemSSOSession":    true,
	"Tenant":              true,
	"SystemTenant":        true,
	"TenantManager":       true,
	"SystemMenu":          true,
	"SystemApi":           true,
	"SystemDict":          true,
	"SystemArea":          true,
	"SystemAppVersion":    true,
	"SystemLegal":         true,
	"SystemSetting":       true,
	"SystemScheduler":     true,
	"EventBus":            true,
	"EventBusWorkbench":   true,
	"EventBusLog":         true,
	"SystemServerMonitor": true,
	"NotifyType":          true,
	"NotifyTemplate":      true,
}

// FilterMenusForTenant removes platform-only menus and any directories left empty when isPlatformAdmin is false.
func FilterMenusForTenant(menus []*router.Menu, isPlatformAdmin bool) []*router.Menu {
	if isPlatformAdmin || len(menus) == 0 {
		return menus
	}
	out := make([]*router.Menu, 0, len(menus))
	for _, m := range menus {
		if m == nil || platformMenuNames[m.Name] {
			continue
		}
		cloned := m.Clone()
		if len(cloned.Children) > 0 {
			cloned.Children = FilterMenusForTenant(cloned.Children, false)
		}
		if cloned.MenuType == router.MenuTypeDir && len(cloned.Children) == 0 {
			continue
		}
		out = append(out, cloned)
	}
	return out
}

// platformModeExtraMenus lists non-tenant audit and utility menus also visible in platform global mode.
var platformModeExtraMenus = map[string]bool{
	"SystemLoginLog":            true,
	"SystemMonitorOperationLog": true,
	"SystemPasswordTool":        true,
	"SystemCodecTool":           true,
}

// FilterMenusForPlatformMode keeps platform management, audit log, and tool menus when the platform admin has not entered a tenant.
func FilterMenusForPlatformMode(menus []*router.Menu) []*router.Menu {
	if len(menus) == 0 {
		return nil
	}
	out := make([]*router.Menu, 0, len(menus))
	for _, m := range menus {
		if m == nil {
			continue
		}
		if m.MenuType == router.MenuTypeDir {
			cloned := m.Clone()
			cloned.Children = FilterMenusForPlatformMode(cloned.Children)
			if len(cloned.Children) == 0 {
				continue
			}
			out = append(out, cloned)
			continue
		}
		if platformMenuNames[m.Name] || platformModeExtraMenus[m.Name] {
			out = append(out, m.Clone())
		}
	}
	return out
}

// CollectMenuPermissions gathers all unique API permission keys attached to menus and buttons.
func CollectMenuPermissions(menus []*router.Menu) []string {
	var perms []string
	var walk func(items []*router.Menu)
	walk = func(items []*router.Menu) {
		for _, item := range items {
			if item == nil {
				continue
			}
			perms = append(perms, item.DependentsPermission...)
			if len(item.Children) > 0 {
				walk(item.Children)
			}
		}
	}
	walk(menus)
	return utils.Unique(perms)
}
