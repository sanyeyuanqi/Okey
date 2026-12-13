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
	migration.Migrate.ForApp("nasub-model-platforms").SetVersion(migration.GetFilename(fileName), applyModelPlatformCategoryOwnership)
}

// Only initialize the singleton write lock. Do not rewrite memberships or add
// a unique(code) index: existing duplicate associations must remain editable.
func applyModelPlatformCategoryOwnership(db *gorm.DB, version, appCode string) error {
	if err := db.AutoMigrate(&models.ModelPlatformCatalogLock{}); err != nil {
		return err
	}
	if err := db.Where("id = ?", 1).FirstOrCreate(&models.ModelPlatformCatalogLock{ID: 1}).Error; err != nil {
		return err
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
