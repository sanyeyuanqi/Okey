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
	migration.Migrate.ForApp("nasub-supplier-profile").SetVersion(migration.GetFilename(fileName), applySupplierProfilePrices)
}

// Nullable metadata preserves existing profiles and does not change any quote,
// bill, balance or settlement. Each guard also supports a partially applied DDL.
func applySupplierProfilePrices(db *gorm.DB, version, appCode string) error {
	for _, field := range []string{"CostPrice", "SalePrice"} {
		if !db.Migrator().HasColumn(&models.PortalProfile{}, field) {
			if err := db.Migrator().AddColumn(&models.PortalProfile{}, field); err != nil {
				return err
			}
		}
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
