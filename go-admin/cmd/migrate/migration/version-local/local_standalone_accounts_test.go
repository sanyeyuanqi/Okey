package version_local

import (
	"testing"

	adminmodels "go-admin/app/admin/models"
)

func TestLocalStandaloneAccountsAddsPagesAndReadWriteBindings(t *testing.T) {
	db := seedLocalNavigationTest(t)
	const version = "test-standalone-accounts"
	for i := 0; i < 2; i++ {
		if err := applyLocalStandaloneAccounts(db, version, "local-navigation"); err != nil {
			t.Fatal(err)
		}
		if err := bindLocalAdministratorList(db, version+"-scope", "local-navigation"); err != nil {
			t.Fatal(err)
		}
	}

	var pages []adminmodels.SysMenu
	if err := db.Preload("SysApi").Where("menu_name IN ?", []string{"SysAdminAccounts", "NaSubAdminSubAccounts"}).Find(&pages).Error; err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 {
		t.Fatalf("wanted two independent account pages, got %d", len(pages))
	}
	for _, page := range pages {
		if page.MenuType != "C" || page.ParentId != 9500 || page.Visible != "0" || page.Component == "" {
			t.Fatalf("unexpected page route: %+v", page)
		}
		var paths []adminmodels.SysMenu
		if err := db.Preload("SysApi").Where("parent_id = ?", page.MenuId).Find(&paths).Error; err != nil {
			t.Fatal(err)
		}
		if len(paths) == 0 || len(page.SysApi) == 0 {
			t.Fatalf("missing bindings for %s", page.MenuName)
		}
		scopedAdministratorList := false
		for _, api := range page.SysApi {
			if api.Action != "GET" {
				t.Fatalf("page access granted write: %s %s", api.Action, api.Path)
			}
			if page.MenuName == "SysAdminAccounts" && api.Path == "/api/v1/sys-user" {
				t.Fatal("the administrator page grants the unfiltered user list")
			}
			if api.Path == "/api/v1/sys-user/administrators" {
				scopedAdministratorList = true
			}
		}
		if page.MenuName == "SysAdminAccounts" && !scopedAdministratorList {
			t.Fatal("missing administrator-only list binding")
		}
		for _, action := range paths {
			if action.MenuType != "F" || len(action.SysApi) == 0 {
				t.Fatalf("missing action bindings: %+v", action)
			}
		}

		var grants []localNavigationGrant
		if err := db.Table("sys_role_menu").Where("menu_id = ?", page.MenuId).Find(&grants).Error; err != nil {
			t.Fatal(err)
		}
		if len(grants) != 1 || grants[0].RoleId != 1 {
			t.Fatalf("unexpected initial access for %s: %+v", page.MenuName, grants)
		}
	}
}
