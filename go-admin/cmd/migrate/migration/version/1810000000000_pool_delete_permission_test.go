package version

import (
	"testing"

	admin "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestPoolRemovalPermissionIsSeparateFromViewAndEdit(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	page := admin.SysMenu{MenuId: 109, MenuName: "NaSubPools", Paths: "/0/100/109", MenuType: "C"}
	if err := db.Create(&page).Error; err != nil {
		t.Fatal(err)
	}
	addRole(t, db, 1, "admin", page.MenuId)
	addRole(t, db, 2, "viewer", page.MenuId)
	for range 2 {
		if err := addPoolDeletePermission(db, "1810000000000", "nasub-pool-intake"); err != nil {
			t.Fatal(err)
		}
	}
	if got := policies(t, db, "admin"); !equal(got, []string{"DELETE /api/v1/nasub/pools/:id"}) {
		t.Fatalf("admin policies: %v", got)
	}
	if got := policies(t, db, "viewer"); len(got) != 0 {
		t.Fatalf("viewing pools must not grant deletion: %v", got)
	}
	var count int64
	if err := db.Model(&admin.SysMenu{}).Where("parent_id = ? AND permission = ?", page.MenuId, "nasub:pools:delete").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("delete button count=%d err=%v", count, err)
	}
}
