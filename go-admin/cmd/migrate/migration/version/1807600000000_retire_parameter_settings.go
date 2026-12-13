package version

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(fileName), retireParameterSettings)
}

func retireParameterSettings(db *gorm.DB, version string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var pages []adminmodels.SysMenu
		if err := tx.Where("menu_name = ? OR path = ?", "SysConfigSet", "/admin/sys-config/set").
			Find(&pages).Error; err != nil {
			return err
		}
		for _, page := range pages {
			branch := tx.Model(&adminmodels.SysMenu{}).Select("menu_id").
				Where("menu_id = ? OR parent_id = ?", page.MenuId, page.MenuId)
			if page.Paths != "" {
				branch = branch.Or("paths LIKE ?", page.Paths+"/%")
			}
			var ids []int
			if err := branch.Pluck("menu_id", &ids).Error; err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM sys_role_menu WHERE menu_id IN ?", ids).Error; err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM sys_menu_api_rule WHERE sys_menu_menu_id IN ?", ids).Error; err != nil {
				return err
			}
			if err := tx.Delete(&adminmodels.SysMenu{}, ids).Error; err != nil {
				return err
			}
		}

		const retiredAPI = "/api/v1/set-config"
		if err := tx.Exec("DELETE FROM sys_menu_api_rule WHERE sys_api_id IN (SELECT id FROM sys_api WHERE path = ?)", retiredAPI).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM casbin_rule WHERE ptype = ? AND v1 = ?", "p", retiredAPI).Error; err != nil {
			return err
		}
		if err := tx.Where("path = ?", retiredAPI).Delete(&adminmodels.SysApi{}).Error; err != nil {
			return err
		}

		// Keep the runtime configuration readable by clients that still use it.
		values := map[string]string{
			"sys_app_name":          "Okey",
			"sys_app_logo":          "",
			"sys_user_initPassword": adminmodels.DefaultAccountPassword,
		}
		for key, value := range values {
			if err := tx.Model(&adminmodels.SysConfig{}).Where("config_key = ?", key).Update("config_value", value).Error; err != nil {
				return err
			}
		}
		return tx.Create(&common.Migration{Version: version}).Error
	})
}
