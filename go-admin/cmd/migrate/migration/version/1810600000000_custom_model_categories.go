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
	migration.Migrate.ForApp("nasub-model-categories").SetVersion(migration.GetFilename(file), addCustomModelCategories)
}

func addCustomModelCategories(db *gorm.DB, version, app string) error {
	if err := db.AutoMigrate(&models.CustomModelCategory{}); err != nil {
		return err
	}
	return db.Where("version = ? AND app_code = ?", version, app).
		FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
}
