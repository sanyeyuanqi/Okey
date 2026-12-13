package version

import (
	"runtime"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-pool-intake").SetVersion(migration.GetFilename(file), addPoolPushRanks)
}

// Nullable columns preserve every existing site's template/default behavior.
func addPoolPushRanks(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, field := range []string{"PushPriority", "PushWeight"} {
			if !tx.Migrator().HasColumn(&models.Pool{}, field) {
				if err := tx.Migrator().AddColumn(&models.Pool{}, field); err != nil {
					return err
				}
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
