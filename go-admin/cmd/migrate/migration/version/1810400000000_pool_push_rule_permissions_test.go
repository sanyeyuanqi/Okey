package version

import (
	"testing"

	admin "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestPoolRuleHistoryFollowsInstanceReadGrants(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	const detail = "/api/v1/nasub/pools/:id"
	page := admin.SysMenu{MenuId: 109, MenuType: "C", MenuName: "NaSubPools", SysApi: []admin.SysApi{{Path: detail, Action: "GET"}}}
	if err := db.Create(&page).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES ('p','reader',?,'GET'), ('p','other',?,'GET')",
		detail, "/api/v1/nasub/channels").Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := addPoolPushRuleHistoryPermission(db, "1810400000000", "nasub-instance-push-rule-permissions"); err != nil {
			t.Fatal(err)
		}
	}
	if got := policies(t, db, "reader"); !equal(got, []string{"GET " + detail, "GET " + detail + "/push-rules/history"}) {
		t.Fatalf("reader policies: %v", got)
	}
	if got := policies(t, db, "other"); !equal(got, []string{"GET /api/v1/nasub/channels"}) {
		t.Fatalf("unrelated policies: %v", got)
	}
	if got := boundApis(t, db, page.MenuId); got != 2 {
		t.Fatalf("instance page has %d API bindings, want 2", got)
	}
}
