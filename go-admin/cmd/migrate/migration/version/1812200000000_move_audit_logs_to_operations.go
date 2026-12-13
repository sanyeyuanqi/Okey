package version

import (
	"fmt"
	"runtime"

	"gorm.io/gorm"

	admin "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	// 版本按完整名称排序，须晚于旧的 local-navigation 和 nasub-retire-anomalies。
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-sidebar-audit").SetVersion(migration.GetFilename(file), moveAuditLogsToOperations)
}

func moveAuditLogsToOperations(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// 保留本地复用的菜单 ID 以及已被移到其他自定义目录的页面。
		var page admin.SysMenu
		if err := tx.Where("menu_id = ? AND menu_type = 'C' AND menu_name = ? AND parent_id IN ?",
			9531, "NaSubAdminAuditLogs", []int{2, nasubAdminOpsDir}).Find(&page).Error; err != nil {
			return err
		}
		if page.MenuId != 0 {
			if err := appendAuditLogMenu(tx, page); err != nil {
				return err
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}

func appendAuditLogMenu(tx *gorm.DB, page admin.SysMenu) error {
	var dir admin.SysMenu
	if err := tx.Where("menu_id = ? AND menu_type = 'M' AND parent_id = 0 AND menu_name = ?",
		nasubAdminOpsDir, "NaSubAdminOpsDir").First(&dir).Error; err != nil {
		return err
	}
	// 排除自身，重跑时排序值不递增，其他页面的排序不变。
	var last int
	if err := tx.Model(&admin.SysMenu{}).Select("COALESCE(MAX(sort), 0)").
		Where("parent_id = ? AND menu_id <> ? AND menu_type IN ('M', 'C')", dir.MenuId, page.MenuId).
		Scan(&last).Error; err != nil {
		return err
	}
	path := fmt.Sprintf("/0/%d/%d", dir.MenuId, page.MenuId)
	if err := tx.Model(&admin.SysMenu{}).Where("menu_id = ?", page.MenuId).
		UpdateColumns(map[string]any{"parent_id": dir.MenuId, "paths": path, "sort": last + 1}).Error; err != nil {
		return err
	}
	if page.Paths != "" && page.Paths != path {
		if err := tx.Model(&admin.SysMenu{}).Where("parent_id = ? AND paths LIKE ?", page.MenuId, page.Paths+"/%").
			UpdateColumn("paths", gorm.Expr("REPLACE(paths, ?, ?)", page.Paths+"/", path+"/")).Error; err != nil {
			return err
		}
	}

	// 仅补目录权限，保留页面授权、API 绑定和 Casbin 策略。
	if err := tx.Exec(`INSERT INTO sys_role_menu (role_id, menu_id)
		SELECT DISTINCT rm.role_id, ? FROM sys_role_menu rm WHERE rm.menu_id = ?
		AND NOT EXISTS (SELECT 1 FROM sys_role_menu x WHERE x.role_id = rm.role_id AND x.menu_id = ?)`,
		dir.MenuId, page.MenuId, dir.MenuId).Error; err != nil {
		return err
	}

	// 系统管理下如果还有自定义菜单，保留原目录及授权。
	var empty []int
	children := tx.Model(&admin.SysMenu{}).Select("parent_id").Where("parent_id = 2")
	if err := tx.Model(&admin.SysMenu{}).
		Where("menu_id = 2 AND menu_name = 'Admin' AND menu_type = 'M' AND parent_id = 0 AND menu_id NOT IN (?)", children).
		Pluck("menu_id", &empty).Error; err != nil {
		return err
	}
	return removeUploadMenuEntries(tx, empty)
}
