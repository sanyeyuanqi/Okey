package version

import (
	"testing"

	adminmodels "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestRetireInstanceTools(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	menus := []adminmodels.SysMenu{
		{MenuId: 501, MenuType: "C", MenuName: "NaSubPools"},
		{MenuId: 502, MenuType: "F", ParentId: 501, Permission: "nasub:pools:test"},
		{MenuId: 503, MenuType: "F", ParentId: 501, Permission: "nasub:pools:edit"},
		{MenuId: 504, MenuType: "C", Component: "/nasub/templates/index"},
		{MenuId: 505, MenuType: "F", ParentId: 504, Permission: "nasub:templates:add"},
		{MenuId: 506, MenuType: "C", Component: "/nasub/type-models/index"},
	}
	for _, m := range menus {
		if err := db.Create(&m).Error; err != nil {
			t.Fatal(err)
		}
	}
	addRole(t, db, 2, "editor", 501, 502, 504, 505)
	addRole(t, db, 3, "config", 505, 506)
	addRole(t, db, 4, "shared", 503, 505)
	const modelList = "/api/v1/nasub/type-models"
	apis := []adminmodels.SysApi{
		{Id: 501, Path: "/api/v1/nasub/pools/test", Action: "POST"},
		{Id: 502, Path: "/api/v1/nasub/templates", Action: "GET"},
		{Id: 503, Path: "/api/v1/nasub/templates/:id", Action: "PUT"},
		{Id: 504, Path: "/api/v1/nasub/templates/:id/status", Action: "PUT"},
		{Id: 505, Path: "/api/v1/nasub/pools/:id/groups", Action: "GET"},
		{Id: 506, Path: "/api/v1/nasub/pool-dialects", Action: "GET"},
		{Id: 507, Path: "/api/v1/nasub/pools/:id", Action: "PUT"},
		{Id: 508, Path: modelList, Action: "GET"},
	}
	for _, api := range apis {
		if err := db.Create(&api).Error; err != nil {
			t.Fatal(err)
		}
		// Simulate stale associations even on a surviving page.
		menu := 501
		if api.Id == 508 {
			menu = 505
		}
		if err := db.Exec("INSERT INTO sys_menu_api_rule (sys_menu_menu_id,sys_api_id) VALUES (?,?)", menu, api.Id).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES ('p','editor',?,?)", api.Path, api.Action).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Exec("INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES ('p','config',?,'GET')", modelList).Error; err != nil {
		t.Fatal(err)
	}
	// A custom menu associated with the shared model-list endpoint must also
	// keep granting it after the editor disappears.
	if err := db.Exec("INSERT INTO sys_menu_api_rule (sys_menu_menu_id,sys_api_id) VALUES (503,508)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES ('p','shared',?,'GET')", modelList).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := retireInstanceTools(db, "1809800000000", "nasub-retire-instance-tools"); err != nil {
			t.Fatal(err)
		}
	}
	for query, want := range map[string]int{
		"SELECT COUNT(*) FROM sys_menu WHERE menu_id IN (502,504,505) AND deleted_at=0":                                    0,
		"SELECT COUNT(*) FROM sys_menu WHERE menu_id IN (501,503,506) AND deleted_at=0":                                    3,
		"SELECT COUNT(*) FROM sys_role_menu WHERE menu_id IN (502,504,505)":                                                0,
		"SELECT COUNT(*) FROM sys_menu_api_rule WHERE sys_api_id BETWEEN 501 AND 506 OR sys_menu_menu_id IN (502,504,505)": 0,
		"SELECT COUNT(*) FROM sys_api WHERE id BETWEEN 501 AND 506 AND deleted_at=0":                                       0,
		"SELECT COUNT(*) FROM sys_api WHERE id IN (507,508) AND deleted_at=0":                                              2,
	} {
		var got int
		if err := db.Raw(query).Scan(&got).Error; err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: got %d, want %d", query, got, want)
		}
	}
	if got := policies(t, db, "editor"); !equal(got, []string{"PUT /api/v1/nasub/pools/:id"}) {
		t.Errorf("editor retained unexpected policies %v", got)
	}
	for _, role := range []string{"config", "shared"} {
		if got := policies(t, db, role); !equal(got, []string{"GET " + modelList}) {
			t.Errorf("%s has model permissions %v", role, got)
		}
	}
}
