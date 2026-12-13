package version_local

import (
	"errors"
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("local-navigation").SetVersion(migration.GetFilename(fileName), applyLocalAccountRoles)
}

// Four public identities replace the supplier/master distinction. Level 2 is
// retained internally because existing child ownership and settlement helpers
// already use it. No users, parent links, channels or financial rows are removed.
func applyLocalAccountRoles(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var done int64
		if err := tx.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, appCode).Count(&done).Error; err != nil {
			return err
		}
		if done > 0 {
			return nil
		}
		if err := createLocalChannelOperateMenu(tx); err != nil {
			return err
		}
		if err := bindLocalAccountMenuAPIs(tx); err != nil {
			return err
		}
		roles := make(map[string]adminmodels.SysRole)
		for _, key := range []string{"admin", models.RoleKeyPortal, models.RoleKeyPortalSub} {
			var role adminmodels.SysRole
			if err := tx.Where("role_key = ?", key).First(&role).Error; err != nil {
				return err
			}
			roles[key] = role
		}
		var ops adminmodels.SysRole
		seedOps := false
		err := tx.Where("role_key = ?", "ops").First(&ops).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ops = adminmodels.SysRole{RoleKey: "ops", RoleName: "运营管理员", RoleSort: 2, Status: "2", DataScope: "1",
				Remark: "日常业务只读；额外权限由超级管理员配置"}
			if err := tx.Create(&ops).Error; err != nil {
				return err
			}
			seedOps = true
		} else if err != nil {
			return err
		}
		roles["ops"] = ops
		if err := localAccountMenuGrant(tx, roles["admin"].RoleId, 9700); err != nil {
			return err
		}
		for i, key := range []string{"admin", "ops", models.RoleKeyPortal, models.RoleKeyPortalSub} {
			name, _ := adminmodels.AccountRoleName(key)
			fields := map[string]any{"role_name": name, "role_sort": i + 1}
			if key == "admin" {
				fields["status"], fields["data_scope"] = "2", "1"
			}
			if err := tx.Model(&adminmodels.SysRole{}).Where("role_id = ?", roles[key].RoleId).Updates(fields).Error; err != nil {
				return err
			}
		}

		portal := roles[models.RoleKeyPortal]
		var master adminmodels.SysRole
		err = tx.Where("role_key = ?", models.RoleKeyPortalMaster).First(&master).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil {
			// Only workspace menus may be inherited from the retired role.
			if err := tx.Exec(`INSERT INTO sys_role_menu (role_id, menu_id)
				SELECT ?, rm.menu_id FROM sys_role_menu rm JOIN sys_menu m ON m.menu_id = rm.menu_id
				WHERE rm.role_id = ? AND m.deleted_at = 0 AND
				(m.menu_id IN (9600,9630,9631) OR m.paths LIKE '/0/9600/%' OR m.paths LIKE '/0/9630/%' OR m.paths LIKE '/0/9631/%')
				AND NOT EXISTS (SELECT 1 FROM sys_role_menu existing WHERE existing.role_id = ? AND existing.menu_id = rm.menu_id)`,
				portal.RoleId, master.RoleId, portal.RoleId).Error; err != nil {
				return err
			}
			if err := tx.Model(&adminmodels.SysUser{}).Where("role_id = ?", master.RoleId).Update("role_id", portal.RoleId).Error; err != nil {
				return err
			}
			if tx.Migrator().HasTable("sys_user_role") {
				if err := tx.Exec("DELETE FROM sys_user_role WHERE role_id = ?", master.RoleId).Error; err != nil {
					return err
				}
			}
			if err := tx.Exec("DELETE FROM sys_role_menu WHERE role_id = ?", master.RoleId).Error; err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM sys_role_dept WHERE role_id = ?", master.RoleId).Error; err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM casbin_rule WHERE v0 = ?", models.RoleKeyPortalMaster).Error; err != nil {
				return err
			}
			if err := tx.Unscoped().Delete(&master).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&models.PortalProfile{}).Where("level IN ?", []int{0, models.LevelSupplier}).Update("level", models.LevelMaster).Error; err != nil {
			return err
		}
		// Profiles are authoritative: child roles and supplier roles must match
		// them even if an old account had manually changed its framework role.
		if err := tx.Exec(`UPDATE sys_user SET role_id = ? WHERE user_id IN
			(SELECT user_id FROM nasub_portal_profile WHERE level = ?)`, portal.RoleId, models.LevelMaster).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE sys_user SET role_id = ? WHERE user_id IN
			(SELECT user_id FROM nasub_portal_profile WHERE level = ?)`, roles[models.RoleKeyPortalSub].RoleId, models.LevelSub).Error; err != nil {
			return err
		}
		// Child management is the only additional API authority the unified
		// supplier role receives. We do not copy arbitrary legacy Casbin grants.
		for _, api := range []struct{ path, method string }{
			{"/api/v1/nasub/portal/subs", "GET"}, {"/api/v1/nasub/portal/subs", "POST"}, {"/api/v1/nasub/portal/subs/:id", "PUT"},
		} {
			if err := localAccountPolicy(tx, models.RoleKeyPortal, api.path, api.method); err != nil {
				return err
			}
		}
		for _, menuID := range []int{9631, 9620, 9621} {
			if err := localAccountMenuGrant(tx, portal.RoleId, menuID); err != nil {
				return err
			}
		}
		if seedOps {
			// Minimal read-only daily work: console, channels, settlement and
			// consumption logs. No accounts, role editor, credentials or writes.
			for _, menuID := range []int{9500, 9545, 9510, 9546, 9520, 9541} {
				if err := localAccountMenuGrant(tx, ops.RoleId, menuID); err != nil {
					return err
				}
			}
			for _, path := range []string{"/api/v1/nasub/board", "/api/v1/nasub/channels", "/api/v1/nasub/supplies",
				"/api/v1/nasub/channel-types", "/api/v1/nasub/pool-names", "/api/v1/nasub/settlements/all", "/api/v1/nasub/request-logs",
				"/api/v1/nasub/users/:id/settle-items/:billId/channels"} {
				if err := localAccountPolicy(tx, "ops", path, "GET"); err != nil {
					return err
				}
			}
		}
		return tx.Create(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}

func localAccountPolicy(tx *gorm.DB, key, path, method string) error {
	return tx.Exec(`INSERT INTO casbin_rule (ptype,v0,v1,v2,v3,v4,v5)
		SELECT 'p',?,?,?,'','','' WHERE NOT EXISTS
		(SELECT 1 FROM casbin_rule WHERE ptype='p' AND v0=? AND v1=? AND v2=?)`, key, path, method, key, path, method).Error
}

func localAccountMenuGrant(tx *gorm.DB, roleID, menuID int) error {
	return tx.Exec(`INSERT INTO sys_role_menu (role_id,menu_id)
		SELECT ?,menu_id FROM sys_menu WHERE menu_id=? AND deleted_at=0 AND NOT EXISTS
		(SELECT 1 FROM sys_role_menu WHERE role_id=? AND menu_id=?)`, roleID, menuID, roleID, menuID).Error
}
