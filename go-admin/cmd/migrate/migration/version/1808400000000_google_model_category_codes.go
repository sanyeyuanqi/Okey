package version

import (
	"fmt"
	"runtime"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-model-platforms").SetVersion(migration.GetFilename(fileName), applyGoogleModelCategoryCodes)
}

// Only configuration category identities change. Numeric model lists, channel
// adapters and pricing records are never rewritten by this migration.
func applyGoogleModelCategoryCodes(db *gorm.DB, version, appCode string) error {
	hasCategories := db.Migrator().HasTable(&models.CategoryModels{})
	return db.Transaction(func(tx *gorm.DB) error {
		lock := tx.Model(&models.ModelPlatformCatalogLock{}).Where("id = ?", 1).
			UpdateColumn("revision", gorm.Expr("revision + 1"))
		if lock.Error != nil {
			return lock.Error
		}
		if lock.RowsAffected != 1 {
			return fmt.Errorf("平台分类目录未初始化，请先执行平台分类目录迁移")
		}
		if hasCategories {
			if err := renameSupplementaryCategoryModels(tx, "vertexai_claude", "google_vt_claude"); err != nil {
				return err
			}
		}
		for _, rename := range [][2]string{
			{"ai_studio", "google_as_gemini"},
			{"vertexai", "google_vt_gemini"},
			{"vertexai_claude", "google_vt_claude"},
		} {
			var links []models.ModelPlatformCategory
			if err := tx.Where("code = ?", rename[0]).Find(&links).Error; err != nil {
				return err
			}
			for _, link := range links {
				link.Code = rename[1]
				if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).Error; err != nil {
					return err
				}
			}
			if err := tx.Where("code = ?", rename[0]).Delete(&models.ModelPlatformCategory{}).Error; err != nil {
				return err
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
