package version_local

import (
	"testing"

	adminmodels "go-admin/app/admin/models"
)

func TestLocalAccountNavigationKeepsSupplierRouteAndGrants(t *testing.T) {
	db := seedLocalNavigationTest(t)
	supplier := adminmodels.SysMenu{MenuId: 9516, ParentId: 9500, MenuName: "NaSubUsers", Title: "供应商管理", Path: "/nasub/users", Paths: "/0/9500/9516", Component: "/nasub/users/index", MenuType: "C", Visible: "0"}
	if err := db.Create(&supplier).Error; err != nil {
		t.Fatal(err)
	}
	var grantsBefore int64
	if err := db.Table("sys_role_menu").Count(&grantsBefore).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyLocalAccountNavigation(db, "test-account-navigation", "local-navigation"); err != nil {
		t.Fatal(err)
	}
	for id, title := range map[int]string{3: "账户管理", 52: "角色权限"} {
		var menu adminmodels.SysMenu
		if err := db.First(&menu, id).Error; err != nil {
			t.Fatal(err)
		}
		if menu.ParentId != 9500 || menu.Title != title {
			t.Fatalf("menu %d: got parent=%d title=%s", id, menu.ParentId, menu.Title)
		}
	}
	if err := db.First(&supplier, 9516).Error; err != nil {
		t.Fatal(err)
	}
	if supplier.Visible != "1" || supplier.ParentId != 3 || supplier.Path != "/nasub/users" || supplier.Component != "/nasub/users/index" {
		t.Fatalf("historical route must remain available: %+v", supplier)
	}
	var grantsAfter int64
	if err := db.Table("sys_role_menu").Count(&grantsAfter).Error; err != nil {
		t.Fatal(err)
	}
	if grantsAfter != grantsBefore {
		t.Fatal("navigation must preserve role grants")
	}
}
