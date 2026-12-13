package version_local

import (
	"slices"
	"testing"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	_ "go-admin/cmd/migrate/migration/version"
)

func TestLocalNavigationRetiresAnomaliesAfterLegacyMenuMove(t *testing.T) {
	// 新库先执行旧导航迁移，再撤下页面。旧导航要求此时仍能加载菜单 9543。
	versions := migration.RegisteredVersions()
	if i := slices.Index(versions, localNavigationTestVersion); i < 0 || slices.Index(versions, "nasub-retire-anomalies-1812100000000") <= i {
		t.Fatal("retirement must run after the legacy navigation migration")
	}
	db := seedLocalNavigationTest(t)
	if err := db.AutoMigrate(&adminmodels.SysApi{}, &accountPolicy{}); err != nil {
		t.Fatal(err)
	}
	if err := applyLocalNavigation(db, localNavigationTestVersion, "local-navigation"); err != nil {
		t.Fatal(err)
	}
	apis := []adminmodels.SysApi{
		{Id: 1, Path: "/api/v1/nasub/channel-anomalies", Action: "GET"},
		{Id: 2, Path: "/api/v1/nasub/auditlogs", Action: "GET"},
	}
	if err := db.Create(&apis).Error; err != nil {
		t.Fatal(err)
	}
	if err := bindLocalAccountMenuAPIs(db); err != nil {
		t.Fatal(err)
	}
	var n int64
	if err := db.Table("sys_menu_api_rule").Where("sys_api_id=1").Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("retired API rebound: count=%d, err=%v", n, err)
	}

	old := migration.Migrate.GetDb()
	migration.Migrate.SetDb(db)
	t.Cleanup(func() { migration.Migrate.SetDb(old) })
	if err := migration.Migrate.MigrateApp("nasub-retire-anomalies"); err != nil {
		t.Fatal(err)
	}
	var logMenu adminmodels.SysMenu
	if err := db.Preload("SysApi").First(&logMenu, 9531).Error; err != nil ||
		logMenu.ParentId != 2 || logMenu.Paths != "/0/2/9531" || len(logMenu.SysApi) != 1 || logMenu.SysApi[0].Id != 2 {
		t.Fatalf("operation log moved or lost access: %+v, %v", logMenu, err)
	}
	for _, grant := range localNavigationGrants(t, db) {
		if grant.MenuId == 9543 {
			t.Fatalf("retired permission remains: %+v", grant)
		}
	}
}
