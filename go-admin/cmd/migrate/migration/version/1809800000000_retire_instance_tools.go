package version

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	nasubmodels "go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-retire-instance-tools").SetVersion(migration.GetFilename(file), retireInstanceTools)
}

func retireInstanceTools(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		menus := tx.Unscoped().Model(&adminmodels.SysMenu{})
		templatePages := menus.Session(&gorm.Session{}).Select("menu_id").
			Where("component = ? OR path = ? OR menu_name = ?", "/nasub/templates/index", "/nasub/templates", "NaSubTemplates")
		var ids []int
		if err := menus.Where("menu_id IN (?) OR (menu_type = 'F' AND (parent_id IN (?) OR permission LIKE ? OR permission = ? OR menu_name = ?))",
			templatePages, templatePages, "nasub:templates:%", "nasub:pools:test", "NaSubPoolsTest").Pluck("menu_id", &ids).Error; err != nil {
			return err
		}

		// The previous editor shared a model-list grant with Model Configuration.
		// Remove it only for roles whose template entries were its sole source.
		if len(ids) > 0 {
			const modelList = "/api/v1/nasub/type-models"
			if err := tx.Exec(`DELETE FROM casbin_rule WHERE ptype = 'p' AND v1 = ? AND v2 = 'GET'
				AND v0 IN (SELECT r.role_key FROM sys_role r
					JOIN sys_role_menu rm ON rm.role_id = r.role_id
					JOIN sys_menu_api_rule ma ON ma.sys_menu_menu_id = rm.menu_id
					JOIN sys_api a ON a.id = ma.sys_api_id
					WHERE rm.menu_id IN ? AND a.path = ? AND a.action = 'GET')
				AND v0 NOT IN (SELECT r.role_key FROM sys_role r
					JOIN sys_role_menu rm ON rm.role_id = r.role_id
					JOIN sys_menu m ON m.menu_id = rm.menu_id
					WHERE m.deleted_at = 0 AND m.menu_id NOT IN ? AND
					(m.component = '/nasub/type-models/index' OR m.menu_id IN
						(SELECT ma.sys_menu_menu_id FROM sys_menu_api_rule ma JOIN sys_api a ON a.id = ma.sys_api_id
						 WHERE a.deleted_at = 0 AND a.path = ? AND a.action = 'GET')))`,
				modelList, ids, modelList, ids, modelList).Error; err != nil {
				return err
			}
			if err := removeUploadMenuEntries(tx, ids); err != nil {
				return err
			}
		}

		paths := nasubmodels.RetiredInstanceAPIs()
		if err := tx.Exec("DELETE FROM sys_menu_api_rule WHERE sys_api_id IN (SELECT id FROM sys_api WHERE path IN ?)", paths).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM casbin_rule WHERE ptype = 'p' AND v1 IN ?", paths).Error; err != nil {
			return err
		}
		if err := tx.Where("path IN ?", paths).Delete(&adminmodels.SysApi{}).Error; err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
