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
	migration.Migrate.ForApp("nasub-model-platforms").SetVersion(migration.GetFilename(fileName), applyModelPlatformStatus)
}

func applyModelPlatformStatus(db *gorm.DB, version, appCode string) error {
	m := db.Migrator()
	if !m.HasTable(&models.ModelPlatform{}) {
		if err := db.AutoMigrate(&models.ModelPlatform{}); err != nil {
			return err
		}
	} else if !m.HasColumn(&models.ModelPlatform{}, "Disabled") {
		if err := m.AddColumn(&models.ModelPlatform{}, "Disabled"); err != nil {
			return err
		}
	}
	// A partial nullable column also keeps legacy NULL rows enabled. Only NULL
	// is initialized: replay must never re-enable a deliberately disabled row.
	if err := db.Model(&models.ModelPlatform{}).Where("disabled IS NULL").UpdateColumn("disabled", false).Error; err != nil {
		return err
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
