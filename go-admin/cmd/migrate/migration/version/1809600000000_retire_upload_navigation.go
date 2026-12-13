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
	migration.Migrate.ForApp("nasub-upload-navigation").SetVersion(migration.GetFilename(file), retireUploadNavigation)
}

func retireUploadNavigation(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		components := []string{
			"/nasub/channel-groups/index", "/nasub/settlement-log/index",
			"/nasub/admin/rate-applies/index", "/nasub/portal/rate-applies/index",
			"/nasub/admin/request-logs/index", "/nasub/portal/request-logs/index",
		}
		var pages []int
		if err := tx.Model(&adminmodels.SysMenu{}).Where("component IN ?", components).Pluck("menu_id", &pages).Error; err != nil {
			return err
		}
		var actions []int
		if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_type = 'F' AND parent_id IN ?", pages).Pluck("menu_id", &actions).Error; err != nil {
			return err
		}
		if err := removeUploadMenuEntries(tx, append(pages, actions...)); err != nil {
			return err
		}

		// A deployment can have its own pages under one of the seeded directories.
		// Keep the directory and its grants if a surviving page still uses it.
		var emptyDirs []int
		parents := tx.Model(&adminmodels.SysMenu{}).Select("parent_id").Where("parent_id > 0")
		if err := tx.Model(&adminmodels.SysMenu{}).
			Where("menu_id IN ? AND menu_type = 'M' AND menu_id NOT IN (?)", []int{nasubAdminBillingDir, nasubPortalBillingDir}, parents).
			Pluck("menu_id", &emptyDirs).Error; err != nil {
			return err
		}
		if err := removeUploadMenuEntries(tx, emptyDirs); err != nil {
			return err
		}
		retiredAPIs := nasubmodels.RetiredChannelWorkflowAPIs()
		if err := tx.Exec("DELETE FROM sys_menu_api_rule WHERE sys_api_id IN (SELECT id FROM sys_api WHERE path IN ?)", retiredAPIs).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM casbin_rule WHERE ptype = 'p' AND v1 IN ?", retiredAPIs).Error; err != nil {
			return err
		}
		if err := tx.Where("path IN ?", retiredAPIs).Delete(&adminmodels.SysApi{}).Error; err != nil {
			return err
		}
		if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_name = ? AND title = ?", "NaSubPools", "站点管理").
			UpdateColumn("title", "New API 实例").Error; err != nil {
			return err
		}
		// The instance template editor now reads model choices by channel type.
		if err := bindMenuAPIs(tx, []menuAPIBinding{{
			permissions: []string{"nasub:templates:add", "nasub:templates:edit"},
			api:         adminmodels.SysApi{Title: "可选模型清单", Path: "/api/v1/nasub/type-models", Action: "GET", Type: "SYS"},
		}}); err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}

func removeUploadMenuEntries(tx *gorm.DB, ids []int) error {
	if len(ids) == 0 {
		return nil
	}
	if err := tx.Exec("DELETE FROM sys_role_menu WHERE menu_id IN ?", ids).Error; err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM sys_menu_api_rule WHERE sys_menu_menu_id IN ?", ids).Error; err != nil {
		return err
	}
	return tx.Delete(&adminmodels.SysMenu{}, ids).Error
}
