package version

import (
	"runtime"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/service"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-openrouter-model-ids").SetVersion(migration.GetFilename(file), seedOpenRouterModelIDs)
}

func seedOpenRouterModelIDs(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		record := common.Migration{Version: version, AppCode: app}
		var count int64
		if err := tx.Model(&record).Where("version = ? AND app_code = ?", version, app).Count(&count).Error; err != nil || count > 0 {
			return err
		}
		if err := service.SeedOpenRouterRedirects(tx); err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&record).Error
	})
}
