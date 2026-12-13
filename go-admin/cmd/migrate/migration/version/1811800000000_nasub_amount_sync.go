package version

import (
	"runtime"

	"gorm.io/gorm"

	admin "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

const amountSyncPath = "/api/v1/nasub/key-management/amount-sync"

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-amount-sync").SetVersion(migration.GetFilename(file), addAmountSync)
}

func addAmountSync(db *gorm.DB, version, app string) error {
	if err := db.AutoMigrate(&models.AmountSyncRequest{}); err != nil {
		return err
	}
	for _, field := range []string{"LastSuccessAt", "NextRunAt"} {
		if !db.Migrator().HasColumn(&models.RequestLogCursor{}, field) {
			if err := db.Migrator().AddColumn(&models.RequestLogCursor{}, field); err != nil {
				return err
			}
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		apis := []admin.SysApi{
			{Path: amountSyncPath, Action: "GET", Type: "SYS", Title: "金额同步状态", Handle: "go-admin/app/nasub/apis.KeyAmountSync.Status"},
			{Path: amountSyncPath, Action: "POST", Type: "SYS", Title: "手动同步金额", Handle: "go-admin/app/nasub/apis.KeyAmountSync.Start"},
		}
		for _, api := range apis {
			if err := tx.Where("path = ? AND action = ?", api.Path, api.Action).FirstOrCreate(&api).Error; err != nil {
				return err
			}
		}
		m := common.Migration{Version: version, AppCode: app}
		return tx.Where("version = ? AND app_code = ?", m.Version, m.AppCode).FirstOrCreate(&m).Error
	})
}
