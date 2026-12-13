package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestRetireParameterSettingsPreservesRuntimeConfig(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&adminmodels.SysMenu{}, &adminmodels.SysRole{}, &adminmodels.SysApi{},
		&adminmodels.SysConfig{}, &casbinRuleRow{}, &common.Migration{}); err != nil {
		t.Fatal(err)
	}
	oldAPI := adminmodels.SysApi{Path: "/api/v1/set-config", Action: "PUT"}
	runtimeAPI := adminmodels.SysApi{Path: "/api/v1/app-config", Action: "GET"}
	menus := []adminmodels.SysMenu{
		{MenuId: 540, MenuName: "SysConfigSet", Paths: "/0/2/540", Path: "/admin/sys-config/set", SysApi: []adminmodels.SysApi{oldAPI}},
		{MenuId: 542, ParentId: 540, Paths: "/0/2/540/542"},
		{MenuId: 555, Paths: "/0/2/5401", SysApi: []adminmodels.SysApi{runtimeAPI}},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	addRole(t, db, 1, "admin", 540, 542, 555)
	for _, entry := range []casbinRuleRow{
		{Ptype: "p", V0: "admin", V1: oldAPI.Path, V2: oldAPI.Action},
		{Ptype: "p", V0: "admin", V1: runtimeAPI.Path, V2: runtimeAPI.Action},
	} {
		if err := db.Create(&entry).Error; err != nil {
			t.Fatal(err)
		}
	}
	settings := []adminmodels.SysConfig{
		{ConfigKey: "sys_app_name", ConfigValue: "Old name"},
		{ConfigKey: "sys_app_logo", ConfigValue: "old-logo.png"},
		{ConfigKey: "sys_user_initPassword", ConfigValue: "old-value"},
		{ConfigKey: "sys_index_sideTheme", ConfigValue: "theme-dark"},
	}
	if err := db.Create(&settings).Error; err != nil {
		t.Fatal(err)
	}
	if err := retireParameterSettings(db, "1807600000000"); err != nil {
		t.Fatal(err)
	}

	for _, query := range []string{
		"SELECT COUNT(*) FROM sys_menu WHERE deleted_at = 0",
		"SELECT COUNT(*) FROM sys_api WHERE deleted_at = 0",
		"SELECT COUNT(*) FROM sys_role_menu",
		"SELECT COUNT(*) FROM sys_menu_api_rule",
		"SELECT COUNT(*) FROM casbin_rule WHERE v1 = '/api/v1/app-config'",
		"SELECT COUNT(*) FROM casbin_rule",
	} {
		var count int64
		if err := db.Raw(query).Scan(&count).Error; err != nil || count != 1 {
			t.Fatalf("%s: got %d, %v", query, count, err)
		}
	}
	expected := map[string]string{
		"sys_app_name": "Okey", "sys_app_logo": "",
		"sys_user_initPassword": adminmodels.DefaultAccountPassword, "sys_index_sideTheme": "theme-dark",
	}
	for key, want := range expected {
		var setting adminmodels.SysConfig
		if err := db.Where("config_key = ?", key).First(&setting).Error; err != nil || setting.ConfigValue != want {
			t.Fatalf("%s: got %q, %v", key, setting.ConfigValue, err)
		}
	}
}
