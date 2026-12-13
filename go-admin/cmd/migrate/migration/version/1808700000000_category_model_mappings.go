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
	migration.Migrate.ForApp("nasub-model-mappings").SetVersion(migration.GetFilename(fileName), applyCategoryModelMappings)
}

func applyCategoryModelMappings(db *gorm.DB, version, appCode string) error {
	if err := db.AutoMigrate(&models.CategoryModelMappings{}); err != nil {
		return err
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
