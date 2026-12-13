package version

import (
	"testing"

	admin "go-admin/app/admin/models"
	common "go-admin/common/models"
)

func TestUpdateSidebarIconsPreservesCustomizedMenus(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	fixtures := []struct {
		name, menuType, appCode, before, want string
	}{
		{"NaSubUsers", "C", "", "peoples", "supplier-store"},
		{"NaSubAdminChannels", "C", "", "component", "channel-routes"},
		{"NaSubPortalChannels", "C", "", "component", "channel-routes"},
		{"NaSubModelQuotes", "C", "", "star", "star"},
		{"Unrelated", "C", "", "peoples", "peoples"},
		{"NaSubUsers", "F", "", "peoples", "peoples"},
		{"NaSubUsers", "C", "other", "peoples", "peoples"},
	}
	for i, item := range fixtures {
		page := admin.SysMenu{MenuId: 1000 + i, MenuName: item.name, MenuType: item.menuType, Icon: item.before, AppCode: item.appCode}
		if err := db.Create(&page).Error; err != nil {
			t.Fatal(err)
		}
	}
	const version = "nasub-menu-icons-1811100000000"
	for range 2 {
		if err := updateSidebarIcons(db, version, "nasub-menu-icons"); err != nil {
			t.Fatal(err)
		}
	}
	for i, item := range fixtures {
		var page admin.SysMenu
		if err := db.First(&page, 1000+i).Error; err != nil {
			t.Fatal(err)
		}
		if page.Icon != item.want {
			t.Errorf("menu %d (%s) icon = %q, want %q", page.MenuId, item.name, page.Icon, item.want)
		}
	}
	var count int64
	if err := db.Model(&common.Migration{}).Where("version = ?", version).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("migration records = %d, want 1 (error: %v)", count, err)
	}
}
