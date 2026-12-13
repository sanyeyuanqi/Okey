package version_local

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("local-navigation").SetVersion(migration.GetFilename(fileName), applyLocalAccountNavigation)
}

// Consolidate entry points while keeping the supplier route and its API grants
// available to the account page. Hiding a route does not revoke its policies.
func applyLocalAccountNavigation(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, item := range []struct {
			id, sort int
			title    string
		}{{3, 2, "账户管理"}, {52, 3, "角色权限"}} {
			if err := moveLocalNavigationMenu(tx, item.id, 9500, item.sort); err != nil {
				return err
			}
			if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_id = ?", item.id).
				Update("title", item.title).Error; err != nil {
				return err
			}
		}
		// A supplier-only grant inherits the account entry for navigation, without
		// receiving the account entry's administrator APIs as explicit grants.
		if err := moveLocalNavigationMenu(tx, 9516, 3, 4); err != nil {
			return err
		}
		if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_id = ?", 9516).
			Update("visible", "1").Error; err != nil {
			return err
		}
		if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_name = ?", "NaSubPortalSubs").
			Update("title", "子账户管理").Error; err != nil {
			return err
		}
		return tx.Create(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
