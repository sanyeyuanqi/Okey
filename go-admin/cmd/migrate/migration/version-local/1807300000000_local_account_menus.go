package version_local

import (
	"runtime"

	"gorm.io/gorm"

	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("local-navigation").SetVersion(migration.GetFilename(fileName), applyLocalAccountMenus)
}

func applyLocalAccountMenus(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, item := range []struct{ id, sort int }{{3, 10}, {52, 20}} {
			if err := moveLocalNavigationMenu(tx, item.id, 2, item.sort); err != nil {
				return err
			}
		}
		return tx.Create(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
