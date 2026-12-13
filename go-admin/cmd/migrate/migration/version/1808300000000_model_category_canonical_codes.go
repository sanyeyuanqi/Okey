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
	migration.Migrate.ForApp("nasub-model-platforms").SetVersion(migration.GetFilename(fileName), applyModelCategoryCanonicalCodes)
}

// The mapping is intentionally fixed in this migration. It changes model
// configuration labels only, never numeric types, adapters or discount rows.
func applyModelCategoryCanonicalCodes(db *gorm.DB, version, appCode string) error {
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
			if err := renameSupplementaryCategoryModels(tx, "anthropic_ent", "anthropic_enterprise"); err != nil {
				return err
			}
		}
		for _, rename := range [][2]string{
			{"openai", "openai_gpt"},
			{"azure", "azure_gpt"},
			{"anthropic", "anthropic_claude"},
			{"openrouter", "openrouter_claude"},
			{"awsb", "aws_bedrock"},
			{"anthropic_ent", "anthropic_enterprise"},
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

func renameSupplementaryCategoryModels(tx *gorm.DB, oldCode, newCode string) error {
	var rows []models.CategoryModels
	if err := tx.Unscoped().Where("code IN ?", []string{oldCode, newCode}).Find(&rows).Error; err != nil {
		return err
	}
	var oldRow, newRow *models.CategoryModels
	for i := range rows {
		switch rows[i].Code {
		case oldCode:
			oldRow = &rows[i]
		case newCode:
			newRow = &rows[i]
		}
	}
	if oldRow == nil {
		return nil
	}
	if newRow == nil {
		return tx.Unscoped().Model(&models.CategoryModels{}).Where("code = ?", oldCode).UpdateColumn("code", newCode).Error
	}
	// Never silently pick a user's competing model/disabled selection. Returning
	// an error rolls back the complete migration, including platform references.
	if oldRow.Models != newRow.Models || oldRow.Disabled != newRow.Disabled || oldRow.DeletedAt != newRow.DeletedAt {
		return fmt.Errorf("模型分类 %s 与 %s 同时存在不同配置，请先确认配置后重试迁移", oldCode, newCode)
	}
	return tx.Unscoped().Where("code = ?", oldCode).Delete(&models.CategoryModels{}).Error
}
