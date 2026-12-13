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
	migration.Migrate.ForApp("nasub-channel-test-direct").SetVersion(migration.GetFilename(file), addChannelDirectTestPermission)
}

func addChannelDirectTestPermission(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		const testPath = "/api/v1/nasub/channels/:id/test"
		api := admin.SysApi{Path: testPath + "-direct", Action: "POST", Type: "SYS",
			Title: "经代理直测官方", Handle: "go-admin/app/nasub/apis.Channels.TestChannelDirect"}
		if err := tx.Where("path = ? AND action = ?", api.Path, api.Action).FirstOrCreate(&api).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO sys_menu_api_rule (sys_menu_menu_id, sys_api_id)
			SELECT DISTINCT m.sys_menu_menu_id, ? FROM sys_menu_api_rule m JOIN sys_api a ON a.id = m.sys_api_id
			WHERE a.path = ? AND a.action = 'POST' AND a.deleted_at = 0
			AND NOT EXISTS (SELECT 1 FROM sys_menu_api_rule h WHERE h.sys_menu_menu_id = m.sys_menu_menu_id AND h.sys_api_id = ?)`,
			api.Id, testPath, api.Id).Error; err != nil {
			return err
		}
		if err := tx.Exec(`INSERT INTO casbin_rule (ptype,v0,v1,v2,v3,v4,v5)
			SELECT DISTINCT p.ptype,p.v0,?,p.v2,p.v3,p.v4,p.v5 FROM casbin_rule p
			WHERE p.ptype = 'p' AND p.v1 = ? AND p.v2 = 'POST'
			AND NOT EXISTS (SELECT 1 FROM casbin_rule h WHERE h.ptype = 'p' AND h.v0 = p.v0 AND h.v1 = ? AND h.v2 = 'POST')`,
			api.Path, testPath, api.Path).Error; err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
