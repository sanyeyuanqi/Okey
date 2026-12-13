package version

import (
	"runtime"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-channel-upload-reservation").SetVersion(migration.GetFilename(file), addChannelUploadReservation)
}

func addChannelUploadReservation(db *gorm.DB, version, app string) error {
	if err := db.AutoMigrate(&models.ChannelUploadReservation{}); err != nil {
		return err
	}
	return db.Where("version = ? AND app_code = ?", version, app).
		FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
}
