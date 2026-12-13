package version_local

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("local-navigation").SetVersion(migration.GetFilename(fileName), moveLocalModelQuotesToOperations)
}

func moveLocalModelQuotesToOperations(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var applied int64
		if err := tx.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, appCode).Count(&applied).Error; err != nil || applied > 0 {
			return err
		}
		var quotes, operations adminmodels.SysMenu
		if err := tx.Where("menu_name = ? AND path = ?", "NaSubModelQuotes", "/nasub/model-quotes").First(&quotes).Error; err != nil {
			return err
		}
		if err := tx.Where("menu_name = ?", "NaSubAdminOpsDir").First(&operations).Error; err != nil {
			return err
		}
		if err := moveLocalNavigationMenu(tx, quotes.MenuId, operations.MenuId, 6); err != nil {
			return err
		}
		return tx.Create(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
