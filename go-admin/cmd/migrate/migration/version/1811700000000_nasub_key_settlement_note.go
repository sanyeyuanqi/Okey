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
	migration.Migrate.ForApp("nasub-key-settlement-note").SetVersion(migration.GetFilename(file), addKeySettlementNote)
}

func addKeySettlementNote(db *gorm.DB, version, app string) error {
	if !db.Migrator().HasColumn(&nasub.Channel{}, "SettlementNote") {
		if err := db.Migrator().AddColumn(&nasub.Channel{}, "SettlementNote"); err != nil {
			return err
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		api := admin.SysApi{
			Path: "/api/v1/nasub/key-management/:id/settlement-note", Action: "POST", Type: "SYS",
			Title: "保存渠道结算备注", Handle: "go-admin/app/nasub/apis.Channels.SetKeySettlementNote",
		}
		if err := tx.Where("path = ? AND action = ?", api.Path, api.Action).FirstOrCreate(&api).Error; err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
