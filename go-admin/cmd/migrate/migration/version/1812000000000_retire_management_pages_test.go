package version

import (
	"testing"

	adminmodels "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestRetireManagementPages(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	menus := []adminmodels.SysMenu{
		{MenuId: 2, MenuType: "M", MenuName: "Admin"},
		{MenuId: 51, MenuType: "C", ParentId: 2, MenuName: "SysMenuManage", Path: "/admin/sys-menu"},
		{MenuId: 223, MenuType: "F", ParentId: 51, Permission: "admin:sysMenu:remove"},
		{MenuId: 528, MenuType: "C", ParentId: 2, MenuName: "SysApiManage", Path: "/admin/sys-api"},
		{MenuId: 531, MenuType: "F", ParentId: 528, Permission: "admin:sysApi:edit"},
		{MenuId: 52, MenuType: "C", MenuName: "SysRoleManage", Path: "/admin/sys-role"},
		{MenuId: 226, MenuType: "F", ParentId: 52, Permission: "admin:sysRole:update"},
		{MenuId: 9531, MenuType: "C", ParentId: 2, MenuName: "NaSubAdminAuditLogs"},
		{MenuId: 9543, MenuType: "C", ParentId: 2, MenuName: "NaSubAdminAnomalies"},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	addRole(t, db, 1, "admin", 2, 51, 223, 528, 531, 52, 226, 9531, 9543)
	addRole(t, db, 2, "ops", 51, 528, 52)
	apis := []adminmodels.SysApi{
		{Id: 1, Path: "/api/v1/menu", Action: "GET"},
		{Id: 2, Path: "/api/v1/menu", Action: "POST"},
		{Id: 3, Path: "/api/v1/menu", Action: "DELETE"},
		{Id: 4, Path: "/api/v1/menu/:id", Action: "GET"},
		{Id: 5, Path: "/api/v1/menu/:id", Action: "PUT"},
		{Id: 6, Path: "/api/v1/sys-api", Action: "GET"},
		{Id: 7, Path: "/api/v1/sys-api/:id", Action: "GET"},
		{Id: 8, Path: "/api/v1/sys-api/:id", Action: "PUT"},
		{Id: 9, Path: "/api/v1/menurole", Action: "GET"},
		{Id: 10, Path: "/api/v1/roleMenuTreeselect/:roleId", Action: "GET"},
		{Id: 11, Path: "/api/v1/sys-api", Action: "POST"},
	}
	if err := db.Create(&apis).Error; err != nil {
		t.Fatal(err)
	}
	for _, api := range apis {
		if err := db.Exec("INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES ('p','ops',?,?)", api.Path, api.Action).Error; err != nil {
			t.Fatal(err)
		}
		// Include stale references in both directions.
		if err := db.Exec("INSERT INTO sys_menu_api_rule (sys_menu_menu_id,sys_api_id) VALUES (52,?),(531,?)", api.Id, api.Id).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := retireManagementPages(db, "1812000000000"); err != nil {
			t.Fatal(err)
		}
	}
	for query, want := range map[string]int{
		"SELECT COUNT(*) FROM sys_menu WHERE menu_id IN (51,223,528,531) AND deleted_at=0":     0,
		"SELECT COUNT(*) FROM sys_menu WHERE menu_id IN (2,52,226,9531,9543) AND deleted_at=0": 5,
		"SELECT COUNT(*) FROM sys_role_menu WHERE menu_id IN (51,223,528,531)":                 0,
		"SELECT COUNT(*) FROM sys_role_menu WHERE menu_id IN (2,52,226,9531,9543)":             6,
		"SELECT COUNT(*) FROM sys_menu_api_rule WHERE sys_menu_menu_id=531 OR sys_api_id<=8":   0,
		"SELECT COUNT(*) FROM sys_menu_api_rule WHERE sys_menu_menu_id=52 AND sys_api_id>8":    3,
		"SELECT COUNT(*) FROM sys_api WHERE id<=8 AND deleted_at=0":                            0,
		"SELECT COUNT(*) FROM sys_api WHERE id>8 AND deleted_at=0":                             3,
		"SELECT COUNT(*) FROM sys_migration WHERE version='1812000000000'":                     1,
	} {
		var got int
		if err := db.Raw(query).Scan(&got).Error; err != nil || got != want {
			t.Errorf("%s: got %d, want %d, err %v", query, got, want, err)
		}
	}
	if got := policies(t, db, "ops"); !equal(got, []string{"GET /api/v1/menurole", "GET /api/v1/roleMenuTreeselect/:roleId", "POST /api/v1/sys-api"}) {
		t.Fatalf("unexpected retained policies: %v", got)
	}
}
