package version

import (
	"slices"
	"testing"

	admin "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestMoveAuditLogsToOperationsPreservesPageAccess(t *testing.T) {
	for _, keepSystem := range []bool{false, true} {
		name := "empty system directory"
		if keepSystem {
			name = "custom system page"
		}
		t.Run(name, func(t *testing.T) {
			db := openGenMenuDB(t)
			conn, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = conn.Close() })
			if err := db.AutoMigrate(&common.Migration{}); err != nil {
				t.Fatal(err)
			}
			menus := []admin.SysMenu{
				{MenuId: 2, MenuType: "M", MenuName: "Admin", Paths: "/0/2"},
				{MenuId: 9547, MenuType: "M", MenuName: "NaSubAdminOpsDir", Paths: "/0/9547"},
				{MenuId: 9531, MenuType: "C", MenuName: "NaSubAdminAuditLogs", ParentId: 2, Paths: "/0/2/9531", Sort: 40,
					Path: "/nasub/admin/auditlogs", Component: "/nasub/admin/auditlogs/index"},
				{MenuId: 9701, MenuType: "F", ParentId: 9531, Paths: "/0/2/9531/9701"},
				{MenuId: 9702, MenuType: "C", ParentId: 9547, Paths: "/0/9547/9702", Sort: 73},
			}
			if keepSystem {
				menus = append(menus, admin.SysMenu{MenuId: 9703, MenuType: "C", ParentId: 2, Paths: "/0/2/9703"})
			}
			if err := db.Create(&menus).Error; err != nil {
				t.Fatal(err)
			}
			addRole(t, db, 1, "admin", 2, 9531, 9547, 9702)
			addRole(t, db, 2, "auditor", 2, 9531)
			addRole(t, db, 3, "other", 2)
			const apiPath = "/api/v1/nasub/auditlogs"
			api := admin.SysApi{Path: apiPath, Action: "GET"}
			if err := db.Model(&menus[2]).Association("SysApi").Append(&api); err != nil {
				t.Fatal(err)
			}
			if err := db.Exec("INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES ('p','auditor',?,'GET')", apiPath).Error; err != nil {
				t.Fatal(err)
			}

			const version = "nasub-sidebar-audit-1812200000000"
			for range 2 {
				if err := moveAuditLogsToOperations(db, version, "nasub-sidebar-audit"); err != nil {
					t.Fatal(err)
				}
			}
			var page admin.SysMenu
			if err := db.Preload("SysApi").First(&page, 9531).Error; err != nil || page.ParentId != 9547 ||
				page.Paths != "/0/9547/9531" || page.Sort != 74 || page.Path != menus[2].Path ||
				page.Component != menus[2].Component || len(page.SysApi) != 1 || page.SysApi[0].Id != api.Id {
				t.Fatalf("audit page or API changed: %+v, %v", page, err)
			}
			if got := policies(t, db, "auditor"); !slices.Equal(got, []string{"GET " + apiPath}) {
				t.Fatalf("auditor policies: %v", got)
			}
			for id, want := range map[int][]int{9531: {1, 2}, 9547: {1, 2}, 9702: {1}, 2: nil} {
				if id == 2 && keepSystem {
					want = []int{1, 2, 3}
				}
				var got []int
				if err := db.Table("sys_role_menu").Where("menu_id = ?", id).Order("role_id").Pluck("role_id", &got).Error; err != nil || !slices.Equal(got, want) {
					t.Errorf("menu %d grants = %v, want %v, err=%v", id, got, want, err)
				}
			}
			var n int64
			if err := db.Model(&admin.SysMenu{}).Where("menu_id = 2").Count(&n).Error; err != nil || (n == 1) != keepSystem {
				t.Errorf("active system directories = %d, err=%v", n, err)
			}
			if err := db.Model(&admin.SysMenu{}).Where("(menu_id = 9701 AND paths = '/0/9547/9531/9701') OR (menu_id = 9702 AND sort = 73)").Count(&n).Error; err != nil || n != 2 {
				t.Errorf("button or sibling changed unexpectedly, count=%d, err=%v", n, err)
			}
			if err := db.Model(&common.Migration{}).Where("version = ?", version).Count(&n).Error; err != nil || n != 1 {
				t.Errorf("migration records = %d, err=%v", n, err)
			}
		})
	}
}
