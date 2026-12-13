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
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-pool-intake").SetVersion(migration.GetFilename(file), addPoolDeletePermission)
}

func addPoolDeletePermission(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var page admin.SysMenu
		if err := tx.Where("menu_name = ?", "NaSubPools").First(&page).Error; err != nil {
			return err
		}
		const permission = "nasub:pools:delete"
		button := admin.SysMenu{MenuName: "NaSubPoolsDelete", Permission: permission, MenuType: "F", Title: "删除",
			ParentId: page.MenuId, Sort: 3, Visible: "0", IsFrame: "1"}
		if err := tx.Where("permission = ? AND parent_id = ?", permission, page.MenuId).FirstOrCreate(&button).Error; err != nil {
			return err
		}
		if err := tx.Model(&button).UpdateColumn("paths", fmt.Sprintf("%s/%d", page.Paths, button.MenuId)).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO sys_role_menu (role_id,menu_id)
			SELECT role_id,? FROM sys_role r WHERE r.role_key='admin' AND r.deleted_at=0
			AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.role_id=r.role_id AND rm.menu_id=?)`,
			button.MenuId, button.MenuId).Error; err != nil {
			return err
		}
		if err := bindMenuAPIs(tx, []menuAPIBinding{{[]string{permission}, admin.SysApi{Title: "删除本地站点配置",
			Handle: "go-admin/app/nasub/apis.Pools.Remove", Path: "/api/v1/nasub/pools/:id", Action: "DELETE", Type: "SYS"}}}); err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
