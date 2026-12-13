package version

import (
	"runtime"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-pricing").SetVersion(migration.GetFilename(fileName), applySupplierPricingSchema)
}

func applySupplierPricingSchema(db *gorm.DB, version, appCode string) error {
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.SupplierGroupMember{},
		&models.SupplierGroupChange{}, &models.ModelQuote{}, &models.ModelQuoteHistory{}); err != nil {
		return err
	}
	for _, column := range []struct {
		model any
		name  string
	}{{&models.SettleBill{}, "ModelQuoteBreakdown"}, {&models.SettleBillChannel{}, "ModelPayableUsd"}} {
		if !db.Migrator().HasColumn(column.model, column.name) {
			if err := db.Migrator().AddColumn(column.model, column.name); err != nil {
				return err
			}
		}
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
