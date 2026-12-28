package route

import (
	"testing"

	"bit-labs.cn/owl/provider/router"
)

func TestInitMenuRootAndWithoutIdentityMenus(t *testing.T) {
	menus := InitMenu()
	if len(menus) != 1 {
		t.Fatalf("InitMenu() len = %d; want 1", len(menus))
	}
	root := menus[0]
	if root.Name != "System" || root.Path != "/system" || root.MenuType != router.MenuTypeDir {
		t.Fatalf("root = %+v; want System dir at /system", root)
	}

	want := []string{
		IdentityMenuName,
		"SystemRbac",
		"Tenant",
		"SystemBase",
		"SystemLogs",
		"EventBus",
		"SystemToolbox",
	}
	if len(root.Children) != len(want) {
		t.Fatalf("root.Children len = %d; want %d", len(root.Children), len(want))
	}
	for i, name := range want {
		if root.Children[i].Name != name {
			t.Errorf("root.Children[%d].Name = %q; want %q", i, root.Children[i].Name, name)
		}
	}

	filtered := WithoutIdentityMenus(menus)
	if len(filtered) != 1 {
		t.Fatalf("WithoutIdentityMenus() len = %d; want 1", len(filtered))
	}
	if len(filtered[0].Children) != len(want)-1 {
		t.Fatalf("filtered root.Children len = %d; want %d", len(filtered[0].Children), len(want)-1)
	}
	for _, child := range filtered[0].Children {
		if child.Name == IdentityMenuName {
			t.Errorf("WithoutIdentityMenus() kept nested %q", IdentityMenuName)
		}
	}
	if len(root.Children) != len(want) {
		t.Errorf("WithoutIdentityMenus() mutated input slice: got len %d; want %d", len(root.Children), len(want))
	}
}
