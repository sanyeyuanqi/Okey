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
	migration.Migrate.ForApp("nasub-model-categories").SetVersion(migration.GetFilename(fileName), applyModelCategoryConfiguration)
}

// Separate storage prevents supplementary configuration codes from becoming
// upload channel types. No model values, adapters or existing rows are seeded.
func applyModelCategoryConfiguration(db *gorm.DB, version, appCode string) error {
	if err := db.AutoMigrate(&models.CategoryModels{}); err != nil {
		return err
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
