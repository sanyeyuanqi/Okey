package version

import (
	"runtime"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-group-upload-receipts").SetVersion(migration.GetFilename(file), preserveGroupUploadReceipts)
}

func preserveGroupUploadReceipts(db *gorm.DB, version, app string) error {
	// MySQL column DDL commits independently; each step must resume safely.
	for _, field := range []string{"LatestUpload", "LatestUploadAt"} {
		if !db.Migrator().HasColumn(&models.Supply{}, field) {
			if err := db.Migrator().AddColumn(&models.Supply{}, field); err != nil {
				return err
			}
		}
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if tx.Migrator().HasTable(&models.ChannelUploadJob{}) {
			if err := channels.BackfillGroupUploadCounts(tx); err != nil {
				return err
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, app).FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
