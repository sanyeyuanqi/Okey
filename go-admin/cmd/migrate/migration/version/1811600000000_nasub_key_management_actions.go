package version

import (
	"runtime"

	"gorm.io/gorm"

	admin "go-admin/app/admin/models"
	nasub "go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-key-management").SetVersion(migration.GetFilename(file), addKeyManagementActions)
}

func addKeyManagementActions(db *gorm.DB, version, app string) error {
	for _, field := range []string{"AdminTag", "PriorityBoost"} {
		if !db.Migrator().HasColumn(&nasub.Channel{}, field) {
			if err := db.Migrator().AddColumn(&nasub.Channel{}, field); err != nil {
				return err
			}
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		// These routes explicitly require a full-data super administrator.
		// Register them in API management without granting them to other roles.
		for _, api := range []admin.SysApi{
			{Path: "/api/v1/nasub/channels/batch-tag", Action: "POST", Type: "SYS", Title: "批量打标签", Handle: "go-admin/app/nasub/apis.Channels.BatchSetAdminTag"},
			{Path: "/api/v1/nasub/channels/:id/boost", Action: "POST", Type: "SYS", Title: "设置渠道优先调度", Handle: "go-admin/app/nasub/apis.Channels.SetChannelBoost"},
			{Path: "/api/v1/nasub/channels/:id/recalculate-priority", Action: "POST", Type: "SYS", Title: "重算并同步渠道优先级", Handle: "go-admin/app/nasub/apis.Channels.RecalculateChannelPriority"},
		} {
			if err := tx.Where("path = ? AND action = ?", api.Path, api.Action).FirstOrCreate(&api).Error; err != nil {
				return err
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
