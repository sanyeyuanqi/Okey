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
	migration.Migrate.ForApp("nasub-key-management").SetVersion(migration.GetFilename(file), addKeyCostPriority)
}

func addKeyCostPriority(db *gorm.DB, version, app string) error {
	for _, column := range []struct {
		table any
		field string
	}{
		{&models.Channel{}, "CostPriority"},
		{&models.ChannelPlacement{}, "PriorityBase"},
	} {
		if !db.Migrator().HasColumn(column.table, column.field) {
			if err := db.Migrator().AddColumn(column.table, column.field); err != nil {
				return err
			}
		}
	}
	return db.Where("version = ? AND app_code = ?", version, app).
		FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
}
