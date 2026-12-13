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
	migration.Migrate.ForApp("nasub-pool-intake").SetVersion(migration.GetFilename(file), addPoolIntakeCategories)
}

// Existing sites keep their accept_new setting and have no explicit category filter.
func addPoolIntakeCategories(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		for _, field := range []string{"AcceptedCategories", "IntakeConfigured", "IntakeRevision", "IntakeUpdatedAt", "IntakeUpdatedBy"} {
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
