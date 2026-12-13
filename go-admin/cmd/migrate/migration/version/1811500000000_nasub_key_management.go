package version

import (
	"fmt"
	"runtime"

	"gorm.io/gorm"

	admin "go-admin/app/admin/models"
	nasub "go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

const supplyRemarkPath = "/api/v1/nasub/supplies/:id/remark"

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-key-management").SetVersion(migration.GetFilename(file), addKeyManagement)
}

func addKeyManagement(db *gorm.DB, version, app string) error {
	if !db.Migrator().HasColumn(&nasub.Supply{}, "Remark") {
		if err := db.Migrator().AddColumn(&nasub.Supply{}, "Remark"); err != nil {
			return err
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var directory admin.SysMenu
		if err := tx.Where("menu_name = ? AND menu_type = 'M' AND app_code = ''", "NaSubAdminChannelDir").
			First(&directory).Error; err != nil {
			return err
		}
		page := admin.SysMenu{MenuName: "NaSubAdminKeys", Title: "密钥管理", MenuType: "C", Icon: "lock",
			Path: "/nasub/admin/keys", Component: "/nasub/admin/keys/index",
			ParentId: directory.MenuId, Sort: 3, Visible: "0", IsFrame: "1"}
		if err := createKeyManagementMenu(tx, directory, &page); err != nil {
			return err
		}
		button := admin.SysMenu{MenuName: "NaSubAdminKeysRemark", Title: "编辑批次备注", MenuType: "F",
			Permission: "nasub:supplies:remark", ParentId: page.MenuId, Sort: 1, Visible: "0", IsFrame: "1"}
		if err := createKeyManagementMenu(tx, page, &button); err != nil {
			return err
		}

		api := admin.SysApi{Path: supplyRemarkPath, Action: "PUT", Type: "SYS",
			Title: "保存批次备注", Handle: "go-admin/app/nasub/apis.Channels.SetSupplyRemark"}
		if err := tx.Where("path = ? AND action = ?", api.Path, api.Action).FirstOrCreate(&api).Error; err != nil {
			return err
		}
		if err := tx.Model(&button).Association("SysApi").Append(&api); err != nil {
			return err
		}

		// Page selection in Role Management grants the three reads used by the
		// page. The migration grants navigation only to roles already able to
		// make these requests from the backend channel area.
		readPaths := []string{"/api/v1/nasub/supplies", "/api/v1/nasub/channels", "/api/v1/nasub/channel-types"}
		var readAPIs []admin.SysApi
		if err := tx.Where("action = 'GET' AND path IN ?", readPaths).Find(&readAPIs).Error; err != nil {
			return err
		}
		if err := tx.Model(&page).Association("SysApi").Append(&readAPIs); err != nil {
			return err
		}
		eligible := tx.Model(&admin.SysRole{}).Select("role_id").
			Where("role_key NOT IN ?", []string{roleNasubPortal, roleNasubPortalMaster, roleNasubPortalSub}).
			Where("EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.role_id = sys_role.role_id AND rm.menu_id = ?)", nasubAdminChannelsMenu)
		for _, path := range readPaths {
			eligible = eligible.Where("(role_key = 'admin' OR EXISTS (SELECT 1 FROM casbin_rule p WHERE p.ptype = 'p' AND p.v0 = sys_role.role_key AND p.v1 = ? AND p.v2 = 'GET'))", path)
		}
		var roleIDs []int
		if err := eligible.Pluck("role_id", &roleIDs).Error; err != nil {
			return err
		}
		for _, menuID := range []int{directory.MenuId, page.MenuId} {
			if err := tx.Exec(`INSERT INTO sys_role_menu (role_id, menu_id)
				SELECT r.role_id, ? FROM sys_role r WHERE r.role_id IN ?
				AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.role_id = r.role_id AND rm.menu_id = ?)`,
				menuID, roleIDs, menuID).Error; err != nil {
				return err
			}
		}
		// Super administrators already bypass Casbin, so only the display
		// grant is needed. Other remarks grants are assigned in Role Management.
		if err := tx.Exec(`INSERT INTO sys_role_menu (role_id, menu_id)
			SELECT r.role_id, ? FROM sys_role r WHERE r.role_id IN ? AND r.role_key = 'admin'
			AND NOT EXISTS (SELECT 1 FROM sys_role_menu rm WHERE rm.role_id = r.role_id AND rm.menu_id = ?)`,
			button.MenuId, roleIDs, button.MenuId).Error; err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}

func createKeyManagementMenu(tx *gorm.DB, parent admin.SysMenu, menu *admin.SysMenu) error {
	if err := tx.Where("menu_name = ? AND app_code = ''", menu.MenuName).FirstOrCreate(menu).Error; err != nil {
		return err
	}
	if menu.Paths == "" {
		return tx.Model(menu).UpdateColumn("paths", fmt.Sprintf("%s/%d", parent.Paths, menu.MenuId)).Error
	}
	return nil
}
