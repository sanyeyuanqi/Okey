package version

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.SetVersion(migration.GetFilename(file), retireManagementPages)
}

func retireManagementPages(db *gorm.DB, version string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// Use the page identities instead of numeric IDs, which may have been
		// reassigned locally. Include old soft-deleted rows to detach stale grants.
		pages := tx.Unscoped().Model(&adminmodels.SysMenu{}).Select("menu_id").
			Where("menu_type = 'C' AND (menu_name IN ? OR path IN ? OR component IN ?)",
				[]string{"SysApiManage", "SysMenuManage"},
				[]string{"/admin/sys-api", "/admin/sys-menu"},
				[]string{"/admin/sys-api/index", "/admin/sys-menu/index"})
		var ids []int
		if err := tx.Unscoped().Model(&adminmodels.SysMenu{}).
			Where("menu_id IN (?) OR (menu_type = 'F' AND parent_id IN (?))", pages, pages).
			Pluck("menu_id", &ids).Error; err != nil {
			return err
		}
		if err := removeUploadMenuEntries(tx, ids); err != nil {
			return err
		}

		// Remove only the retired handlers. Navigation and the role editor
		// still need menurole, roleMenuTreeselect and the underlying tables.
		for _, route := range []struct {
			path    string
			methods []string
		}{
			{"/api/v1/menu", []string{"GET", "POST", "DELETE"}},
			{"/api/v1/menu/:id", []string{"GET", "PUT"}},
			{"/api/v1/sys-api", []string{"GET"}},
			{"/api/v1/sys-api/:id", []string{"GET", "PUT"}},
		} {
			if err := tx.Exec("DELETE FROM sys_menu_api_rule WHERE sys_api_id IN (SELECT id FROM sys_api WHERE path = ? AND action IN ?)", route.path, route.methods).Error; err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM casbin_rule WHERE ptype = 'p' AND v1 = ? AND v2 IN ?", route.path, route.methods).Error; err != nil {
				return err
			}
			if err := tx.Where("path = ? AND action IN ?", route.path, route.methods).Delete(&adminmodels.SysApi{}).Error; err != nil {
				return err
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, "").
			FirstOrCreate(&common.Migration{Version: version}).Error
	})
}
