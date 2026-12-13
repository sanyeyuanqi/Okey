package version

import (
	"runtime"

	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
	"gorm.io/gorm"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-instance-push-rules").SetVersion(migration.GetFilename(file), addPoolPushRuleHistory)
}

func addPoolPushRuleHistory(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if !tx.Migrator().HasColumn(&models.Pool{}, "CategoryRules") {
			if err := tx.Migrator().AddColumn(&models.Pool{}, "CategoryRules"); err != nil {
				return err
			}
		}
		if err := tx.AutoMigrate(&models.PoolPushRuleHistory{}); err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
