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
	migration.Migrate.ForApp("nasub-model-platforms").SetVersion(migration.GetFilename(fileName), applyModelPlatformGroups)
}

func applyModelPlatformGroups(db *gorm.DB, version, appCode string) error {
	if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}); err != nil {
		return err
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
