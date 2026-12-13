package version

import (
	"runtime"

	"gorm.io/gorm"

	admin "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-instance-push-rule-permissions").SetVersion(migration.GetFilename(file), addPoolPushRuleHistoryPermission)
}

func addPoolPushRuleHistoryPermission(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		const detailPath = "/api/v1/nasub/pools/:id"
		api := admin.SysApi{Path: detailPath + "/push-rules/history", Action: "GET", Type: "SYS",
			Title: "查看实例推送规则修改记录", Handle: "go-admin/app/nasub/apis.Pools.PushRuleHistory"}
		if err := tx.Where("path = ? AND action = ?", api.Path, api.Action).FirstOrCreate(&api).Error; err != nil {
			return err
		}
		// Attach to the same menus as instance details so future role edits
		// keep the two reads together, including custom menu configurations.
		if err := tx.Exec(`INSERT INTO sys_menu_api_rule (sys_menu_menu_id, sys_api_id)
			SELECT DISTINCT m.sys_menu_menu_id, ? FROM sys_menu_api_rule m JOIN sys_api a ON a.id = m.sys_api_id
			WHERE a.path = ? AND a.action = 'GET' AND a.deleted_at = 0
			AND NOT EXISTS (SELECT 1 FROM sys_menu_api_rule h WHERE h.sys_menu_menu_id = m.sys_menu_menu_id AND h.sys_api_id = ?)`,
			api.Id, detailPath, api.Id).Error; err != nil {
			return err
		}
		// Existing roles retain their effective grants, even if they have
		// direct policies or their menu associations were customized.
		if err := tx.Exec(`INSERT INTO casbin_rule (ptype,v0,v1,v2,v3,v4,v5)
			SELECT DISTINCT 'p', p.v0, ?, 'GET', '', '', '' FROM casbin_rule p
			WHERE p.ptype = 'p' AND p.v1 = ? AND p.v2 = 'GET'
			AND NOT EXISTS (SELECT 1 FROM casbin_rule h WHERE h.ptype = 'p' AND h.v0 = p.v0 AND h.v1 = ? AND h.v2 = 'GET')`,
			api.Path, detailPath, api.Path).Error; err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
