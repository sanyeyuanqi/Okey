package version

import (
	"testing"

	adminmodels "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestInstanceTemplateEditorsCanReadModelChoices(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	menus := []adminmodels.SysMenu{
		{MenuId: 201, MenuType: "C", MenuName: "NaSubTemplates"},
		{MenuId: 202, MenuType: "F", ParentId: 201, Permission: "nasub:templates:add"},
		{MenuId: 203, MenuType: "F", ParentId: 201, Permission: "nasub:templates:edit"},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	addRole(t, db, 2, "editor", 201, 202, 203)
	addRole(t, db, 3, "reader", 201)
	for i := 0; i < 2; i++ {
		if err := retireUploadNavigation(db, "1809600000000", "nasub-upload-navigation"); err != nil {
			t.Fatal(err)
		}
	}
	if got := policies(t, db, "editor"); !equal(got, []string{"GET /api/v1/nasub/type-models"}) {
		t.Errorf("unexpected template editor permissions: %v", got)
	}
	if got := policies(t, db, "reader"); len(got) != 0 {
		t.Errorf("template viewer received editor permissions: %v", got)
	}
	for _, menu := range []int{202, 203} {
		if n := boundApis(t, db, menu); n != 1 {
			t.Errorf("template action %d is bound to %d API rows", menu, n)
		}
	}
}

func TestRetireUploadNavigation(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	menus := []adminmodels.SysMenu{
		{MenuId: nasubAdminBillingDir, MenuType: "M", MenuName: "NaSubAdminBillingDir"},
		{MenuId: nasubPortalBillingDir, MenuType: "M", MenuName: "NaSubPortalBillingDir"},
		{MenuId: 101, MenuType: "C", ParentId: nasubAdminBillingDir, Component: "/nasub/settlement-log/index"},
		{MenuId: 102, MenuType: "C", ParentId: nasubPortalBillingDir, Component: "/nasub/portal/rate-applies/index"},
		{MenuId: 103, MenuType: "F", ParentId: 102},
		{MenuId: 104, MenuType: "C", Component: "/nasub/channel-groups/index"},
		{MenuId: 105, MenuType: "C", ParentId: nasubPortalBillingDir, Component: "/custom-report/index"},
		{MenuId: 106, MenuType: "C", MenuName: "NaSubPools", Title: "站点管理"},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	addRole(t, db, 2, "operator", nasubAdminBillingDir, nasubPortalBillingDir, 101, 102, 103, 104, 105, 106)
	apis := []adminmodels.SysApi{
		{Id: 101, Path: "/api/v1/nasub/channel-groups/:id", Action: "PUT"},
		{Id: 102, Path: "/api/v1/nasub/users/:id/settlements", Action: "GET"},
		{Id: 103, Path: "/api/v1/nasub/users/:id/rates/:groupId", Action: "PUT"},
	}
	for _, api := range apis {
		if err := db.Create(&api).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO sys_menu_api_rule (sys_menu_menu_id, sys_api_id) VALUES (105, ?)", api.Id).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO casbin_rule (ptype, v0, v1, v2) VALUES ('p', 'operator', ?, ?)", api.Path, api.Action).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec("INSERT INTO sys_menu_api_rule (sys_menu_menu_id, sys_api_id) VALUES (101, 102)").Error; err != nil {
		t.Fatal(err)
	}

	count := func(query string, want int, args ...interface{}) {
		t.Helper()
		var got int
		if err := db.Raw(query, args...).Scan(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: got %d, want %d", query, got, want)
		}
	}
	for i := 0; i < 2; i++ {
		if err := retireUploadNavigation(db, "1809600000000", "nasub-upload-navigation"); err != nil {
			t.Fatal(err)
		}
		retired := []int{nasubAdminBillingDir, 101, 102, 103, 104}
		survivors := []int{nasubPortalBillingDir, 105, 106}
		count("SELECT COUNT(*) FROM sys_menu WHERE deleted_at = 0 AND menu_id IN ?", 0, retired)
		count("SELECT COUNT(*) FROM sys_role_menu WHERE menu_id IN ?", 0, retired)
		count("SELECT COUNT(*) FROM sys_role_menu WHERE menu_id IN ?", 3, survivors)
		count("SELECT COUNT(*) FROM sys_menu WHERE deleted_at = 0 AND menu_id IN ?", 3, survivors)
		count("SELECT COUNT(*) FROM sys_menu WHERE menu_id = 106 AND title = ?", 1, "New API 实例")
		count("SELECT COUNT(*) FROM sys_menu_api_rule", 1)
		count("SELECT COUNT(*) FROM sys_menu_api_rule WHERE sys_menu_menu_id = 105 AND sys_api_id = 102", 1)
		count("SELECT COUNT(*) FROM sys_api WHERE deleted_at = 0", 1)
		if got := policies(t, db, "operator"); !equal(got, []string{"GET /api/v1/nasub/users/:id/settlements"}) {
			t.Errorf("unexpected surviving permissions %v", got)
		}
	}
}
