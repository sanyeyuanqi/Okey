package version_local

import (
	"slices"
	"testing"

	admin "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	_ "go-admin/cmd/migrate/migration/version"
)

func TestLocalAuditNavigationRunsAfterOldSystemPages(t *testing.T) {
	versions := migration.RegisteredVersions()
	move := slices.Index(versions, "nasub-sidebar-audit-1812200000000")
	for _, prior := range []string{localNavigationTestVersion, "nasub-operations-navigation-1808600000000", "nasub-retire-anomalies-1812100000000"} {
		if i := slices.Index(versions, prior); i < 0 || move <= i {
			t.Fatalf("audit log must move after %s", prior)
		}
	}

	db := seedLocalNavigationTest(t)
	if err := db.AutoMigrate(&admin.SysApi{}, &accountPolicy{}); err != nil {
		t.Fatal(err)
	}
	// 核心迁移已撤下接口管理，旧导航仍把操作日志和同步异常放入系统管理。
	if err := db.Delete(&admin.SysMenu{}, 528).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyLocalNavigation(db, localNavigationTestVersion, "local-navigation"); err != nil {
		t.Fatal(err)
	}
	old := migration.Migrate.GetDb()
	migration.Migrate.SetDb(db)
	t.Cleanup(func() { migration.Migrate.SetDb(old) })
	for _, app := range []string{"nasub-operations-navigation", "nasub-retire-anomalies", "nasub-sidebar-audit"} {
		if err := migration.Migrate.MigrateApp(app); err != nil {
			t.Fatal(err)
		}
	}
	var page admin.SysMenu
	if err := db.First(&page, 9531).Error; err != nil || page.ParentId != 9547 || page.Paths != "/0/9547/9531" {
		t.Fatalf("unexpected audit navigation: %+v, %v", page, err)
	}
	var n int64
	if err := db.Model(&admin.SysMenu{}).Where("menu_id IN (2, 9543)").Count(&n).Error; err != nil || n != 0 {
		t.Errorf("old system menus: %d, err=%v", n, err)
	}
}
