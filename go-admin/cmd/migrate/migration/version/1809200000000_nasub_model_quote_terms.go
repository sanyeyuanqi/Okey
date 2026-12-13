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
	migration.Migrate.ForApp("nasub-pricing").SetVersion(migration.GetFilename(fileName), applyModelQuoteTerms)
}

func applyModelQuoteTerms(db *gorm.DB, version, appCode string) error {
	for _, model := range []any{&models.ModelQuote{}, &models.ModelQuoteHistory{}} {
		fields := []string{"BatchID", "PriceUnit", "PriceMode", "Tiers"}
		if _, quote := model.(*models.ModelQuote); quote {
			fields = append(fields, "Actor")
		}
		for _, field := range fields {
			if !db.Migrator().HasColumn(model, field) {
				if err := db.Migrator().AddColumn(model, field); err != nil {
					return err
				}
			}
		}
	}
	// Old versions have one audit row per change, including the creating actor.
	if err := db.Exec(`UPDATE nasub_model_quote SET actor = COALESCE(
		(SELECT h.actor FROM nasub_model_quote_history h WHERE h.quote_id = nasub_model_quote.id ORDER BY h.id DESC LIMIT 1), '')
		WHERE actor = ''`).Error; err != nil {
		return err
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
