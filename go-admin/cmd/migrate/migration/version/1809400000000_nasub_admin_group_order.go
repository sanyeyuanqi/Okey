package version

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-operations-navigation").SetVersion(migration.GetFilename(fileName), orderNasubAdminGroups)
}

func orderNasubAdminGroups(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, group := range []struct{ id, sort int }{
			{nasubAdminOpsDir, 114},
			{nasubAdminBillingDir, 115},
		} {
			if err := tx.Model(&adminmodels.SysMenu{}).
				Where("parent_id = 0 AND menu_id = ?", group.id).
				UpdateColumn("sort", group.sort).Error; err != nil {
				return err
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
