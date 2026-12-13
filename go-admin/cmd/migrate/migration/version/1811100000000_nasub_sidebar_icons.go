package version

import (
	"runtime"

	"gorm.io/gorm"

	admin "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-menu-icons").SetVersion(migration.GetFilename(file), updateSidebarIcons)
}

func updateSidebarIcons(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// Menu management can override an icon. Replace only seeded defaults.
		for _, item := range []struct{ menu, old, icon string }{
			{"NaSubUsers", "peoples", "supplier-store"},
			{"SysRoleManage", "peoples", "role-shield"},
			{"NaSubAdminSubAccounts", "peoples", "account-branches"},
			{"NaSubPortalSubs", "peoples", "account-branches"},
			{"NaSubModelQuotes", "rate", "discount-percent"},
			{"NaSubAdminProxyPool", "guide", "proxy-nodes"},
			{"NaSubAdminLostChannels", "link", "link-off"},
			{"NaSubAdminChannels", "component", "channel-routes"},
			{"NaSubPortalChannels", "component", "channel-routes"},
			{"NaSubTypeModels", "skill", "model-settings"},
		} {
			if err := tx.Model(&admin.SysMenu{}).
				Where("app_code = '' AND menu_type = 'C' AND menu_name = ? AND icon = ?", item.menu, item.old).
				UpdateColumn("icon", item.icon).Error; err != nil {
				return err
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
