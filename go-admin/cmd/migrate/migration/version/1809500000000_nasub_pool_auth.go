package version

import (
	"runtime"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-pool-auth").SetVersion(migration.GetFilename(fileName), addPoolAuthMode)
}

func addPoolAuthMode(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, field := range []string{"AuthMode", "NewAPIUser"} {
			if !tx.Migrator().HasColumn(&models.Pool{}, field) {
				if err := tx.Migrator().AddColumn(&models.Pool{}, field); err != nil {
					return err
				}
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
