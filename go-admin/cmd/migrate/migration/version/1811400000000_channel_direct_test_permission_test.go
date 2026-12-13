package version

import (
	"testing"

	admin "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestDirectTestPermissionFollowsChannelTests(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	const testPath = "/api/v1/nasub/channels/:id/test"
	menu := admin.SysMenu{MenuId: 9700, MenuName: "ChannelOperate", MenuType: "F",
		SysApi: []admin.SysApi{{Path: testPath, Action: "POST"}}}
	if err := db.Create(&menu).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES ('p','tester',?,'POST'),('p','viewer',?,'GET')",
		testPath, "/api/v1/nasub/channels").Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := addChannelDirectTestPermission(db, "1811400000000", "nasub-channel-test-direct"); err != nil {
			t.Fatal(err)
		}
	}
	if got := policies(t, db, "tester"); !equal(got, []string{"POST " + testPath, "POST " + testPath + "-direct"}) {
		t.Fatalf("test permissions: %v", got)
	}
	if got := policies(t, db, "viewer"); !equal(got, []string{"GET /api/v1/nasub/channels"}) {
		t.Fatalf("view permissions: %v", got)
	}
	if got := boundApis(t, db, menu.MenuId); got != 2 {
		t.Fatalf("channel operations has %d API bindings, want 2", got)
	}
}
