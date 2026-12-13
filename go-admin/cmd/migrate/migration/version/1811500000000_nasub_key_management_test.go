package version

import (
	"fmt"
	"testing"

	admin "go-admin/app/admin/models"
	nasub "go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestKeyManagementMigration(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE nasub_supply (id INTEGER PRIMARY KEY, deleted_at BIGINT DEFAULT 0)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO nasub_supply (id) VALUES (1)").Error; err != nil {
		t.Fatal(err)
	}
	directory := admin.SysMenu{MenuId: nasubAdminChannelDir, MenuName: "NaSubAdminChannelDir", MenuType: "M",
		Paths: fmt.Sprintf("/0/%d", nasubAdminChannelDir)}
	existing := admin.SysMenu{MenuId: nasubAdminChannelsMenu, MenuName: "NaSubAdminChannels", MenuType: "C",
		Paths: fmt.Sprintf("%s/%d", directory.Paths, nasubAdminChannelsMenu), ParentId: directory.MenuId, Sort: 2}
	if err := db.Create(&[]admin.SysMenu{directory, existing}).Error; err != nil {
		t.Fatal(err)
	}
	addRole(t, db, 1, "admin", directory.MenuId, existing.MenuId)
	addRole(t, db, 2, "ops", directory.MenuId, existing.MenuId)
	addRole(t, db, 3, roleNasubPortal, directory.MenuId, existing.MenuId)
	addRole(t, db, 4, "nasub_custom_limited", directory.MenuId, existing.MenuId)
	addRole(t, db, 5, "nasub_custom_without_channels", directory.MenuId)
	for _, path := range []string{"/api/v1/nasub/supplies", "/api/v1/nasub/channels", "/api/v1/nasub/channel-types"} {
		if err := db.Create(&admin.SysApi{Path: path, Action: "GET"}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES ('p','ops',?,'GET'),
			('p',?,?,'GET'), ('p','nasub_custom_without_channels',?,'GET')`, path, roleNasubPortal, path, path).Error; err != nil {
			t.Fatal(err)
		}
	}

	for range 2 {
		if err := addKeyManagement(db, "1811500000000", "nasub-key-management"); err != nil {
			t.Fatal(err)
		}
	}
	var supply nasub.Supply
	if err := db.First(&supply, 1).Error; err != nil || supply.Remark != "" || !db.Migrator().HasColumn(&supply, "Remark") {
		t.Fatalf("old supply remark: %q, error: %v", supply.Remark, err)
	}
	var page, button, channels admin.SysMenu
	for name, menu := range map[string]*admin.SysMenu{
		"NaSubAdminKeys": &page, "NaSubAdminKeysRemark": &button, "NaSubAdminChannels": &channels,
	} {
		if err := db.Where("menu_name = ?", name).First(menu).Error; err != nil {
			t.Fatal(err)
		}
	}
	if page.ParentId != directory.MenuId || page.Paths != fmt.Sprintf("%s/%d", directory.Paths, page.MenuId) ||
		page.Path != "/nasub/admin/keys" || page.Component != "/nasub/admin/keys/index" || channels.Sort != existing.Sort {
		t.Fatalf("incorrect key management or channel navigation: %+v, %+v", page, channels)
	}
	if button.ParentId != page.MenuId || button.Paths != fmt.Sprintf("%s/%d", page.Paths, button.MenuId) ||
		button.Permission != "nasub:supplies:remark" || boundApis(t, db, button.MenuId) != 1 || boundApis(t, db, page.MenuId) != 3 {
		t.Fatalf("incorrect permissions on key management: %+v, %+v", page, button)
	}
	var grants []struct{ RoleID, MenuID int }
	if err := db.Table("sys_role_menu").Where("menu_id IN ?", []int{page.MenuId, button.MenuId}).Order("role_id, menu_id").Find(&grants).Error; err != nil {
		t.Fatal(err)
	}
	if len(grants) != 3 || grants[0].RoleID != 1 || grants[0].MenuID != page.MenuId ||
		grants[1].RoleID != 1 || grants[1].MenuID != button.MenuId || grants[2].RoleID != 2 || grants[2].MenuID != page.MenuId {
		t.Fatalf("unexpected grants for new menus: %+v", grants)
	}
	var policies int64
	if err := db.Table("casbin_rule").Where("v1 = ?", supplyRemarkPath).Count(&policies).Error; err != nil || policies != 0 {
		t.Fatalf("remark API unexpectedly granted by migration: %d, error: %v", policies, err)
	}
}
