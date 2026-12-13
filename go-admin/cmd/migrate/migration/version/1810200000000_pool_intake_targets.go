package version

import (
	"runtime"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/intake"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
	"gorm.io/gorm"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-pool-intake").SetVersion(migration.GetFilename(file), addPoolIntakeTargets)
}

func addPoolIntakeTargets(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		table := &models.Template{}
		if !tx.Migrator().HasColumn(table, "IntakeKey") {
			if err := tx.Migrator().AddColumn(table, "IntakeKey"); err != nil {
				return err
			}
		}
		const index = "uidx_nasub_template_intake_key"
		if !tx.Migrator().HasIndex(table, index) {
			if err := tx.Migrator().CreateIndex(table, index); err != nil {
				return err
			}
		}
		var ids []int64
		if err := tx.Model(&models.Pool{}).Where("intake_configured = ?", true).Pluck("id", &ids).Error; err != nil {
			return err
		}
		for _, id := range ids {
			if err := intake.EnsureTargets(tx, id); err != nil {
				return err
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app}).Error
	})
}
