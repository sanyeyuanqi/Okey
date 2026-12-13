package version

import (
	"runtime"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, name, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-pricing").SetVersion(migration.GetFilename(name), applyQuoteBilling)
}

func applyQuoteBilling(db *gorm.DB, version, app string) error {
	for _, col := range []struct {
		table any
		field string
	}{
		{&models.SettleBill{}, "PayableCNY"},
		{&models.SettleBill{}, "KeyUsageTotals"},
		{&models.SettleBillChannel{}, "PayableCNY"},
		{&models.Settlement{}, "SettleCNY"},
		{&models.SettleRun{}, "PayableCNY"},
		{&models.RequestLog{}, "KeyIndex"},
		{&models.RequestLog{}, "BillingKey"},
		{&models.ChannelPlacement{}, "BillingKeyHistory"},
	} {
		if !db.Migrator().HasColumn(col.table, col.field) {
			if err := db.Migrator().AddColumn(col.table, col.field); err != nil {
				return err
			}
		}
	}
	return db.Where("version = ? AND app_code = ?", version, app).
		FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
}
