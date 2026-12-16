package tenant

import (
	"testing"

	"bit-labs.cn/owl/provider/router"
)

func TestFilterMenusForTenantAndCollectPermissions(t *testing.T) {
	menus := []*router.Menu{
		{
			Name:     "UnifiedIdentity",
			MenuType: router.MenuTypeDir,
			Children: []*router.Menu{
				{Name: "SystemOAuthClient", MenuType: router.MenuTypeMenu, DependentsPermission: []string{"admin:oauthClient:Retrieve"}},
			},
		},
		{
			Name:     "SystemRbac",
			MenuType: router.MenuTypeDir,
			Children: []*router.Menu{
				{
					Name:                 "SystemUser",
					MenuType:             router.MenuTypeMenu,
					DependentsPermission: []string{"admin:user:Retrieve"},
					Children: []*router.Menu{
						{Name: "Create", MenuType: router.MenuTypeBtn, DependentsPermission: []string{"admin:user:Create"}},
					},
				},
			},
		},
		{
			Name:     "Tenant",
			MenuType: router.MenuTypeDir,
			Children: []*router.Menu{
				{Name: "SystemTenant", MenuType: router.MenuTypeMenu, DependentsPermission: []string{"admin:tenant:Retrieve"}},
				{Name: "TenantManager", MenuType: router.MenuTypeMenu, DependentsPermission: []string{"admin:tenant-manager:Retrieve"}},
			},
		},
		{
			Name:     "System",
			MenuType: router.MenuTypeDir,
			Children: []*router.Menu{
				{Name: "SystemSetting", MenuType: router.MenuTypeMenu, DependentsPermission: []string{"admin:setting:Retrieve"}},
			},
		},
	}

	platformVisible := FilterMenusForTenant(menus, true)
	if len(platformVisible) != 4 {
		t.Fatalf("platform admin should see all 4 root dirs, got %d", len(platformVisible))
	}

	tenantVisible := FilterMenusForTenant(menus, false)
	if len(tenantVisible) != 1 || tenantVisible[0].Name != "SystemRbac" {
		t.Fatalf("tenant admin should only see SystemRbac (empty platform dirs removed), got %+v", tenantVisible)
	}

	perms := CollectMenuPermissions(tenantVisible)
	if len(perms) != 2 || perms[0] != "admin:user:Retrieve" || perms[1] != "admin:user:Create" {
		t.Fatalf("CollectMenuPermissions = %+v; want [admin:user:Retrieve admin:user:Create]", perms)
	}
}
