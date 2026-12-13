package version

import (
	"fmt"
	"runtime"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-model-platforms").SetVersion(migration.GetFilename(fileName), applyModelPlatformCodes)
}

func applyModelPlatformCodes(db *gorm.DB, version, appCode string) error {
	m := db.Migrator()
	if !m.HasTable(&models.ModelPlatform{}) {
		if err := db.AutoMigrate(&models.ModelPlatform{}); err != nil {
			return err
		}
	} else if !m.HasColumn(&models.ModelPlatform{}, "Code") {
		// Adding only the nullable column lets populated legacy tables reach the
		// backfill before any unique index can reject their unassigned codes.
		if err := m.AddColumn(&models.ModelPlatform{}, "Code"); err != nil {
			return err
		}
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		// Match every platform write: acquire the catalogue lock before reading
		// the first snapshot, including when the platforms table is empty.
		lock := tx.Model(&models.ModelPlatformCatalogLock{}).Where("id = ?", 1).
			UpdateColumn("revision", gorm.Expr("revision + 1"))
		if lock.Error != nil {
			return lock.Error
		}
		if lock.RowsAffected != 1 {
			return fmt.Errorf("平台分类目录未初始化，请先执行平台分类目录迁移")
		}
		var rows []models.ModelPlatform
		if err := tx.Order("id").Find(&rows).Error; err != nil {
			return err
		}
		codes := make([]string, len(rows))
		reserved := make(map[string]int, len(rows))
		// Reserve every explicit code first, even on a later id. Generated codes
		// may receive suffixes; competing explicit identities must be reviewed.
		for i, row := range rows {
			if row.Code == nil {
				continue
			}
			code := models.NormalizeModelPlatformCode(*row.Code)
			if code == "" {
				continue
			}
			if !models.IsValidModelPlatformCode(code) {
				return fmt.Errorf("平台 #%d 的平台编码 %q 格式无效，请确认后重试迁移", row.ID, *row.Code)
			}
			if owner, exists := reserved[code]; exists {
				return fmt.Errorf("平台 #%d 与 #%d 的平台编码规范化后重复 %q，请确认后重试迁移", owner, row.ID, code)
			}
			codes[i], reserved[code] = code, row.ID
		}
		for i, row := range rows {
			if codes[i] != "" {
				continue
			}
			base := models.ModelPlatformCodeBase(row.Name, row.ID)
			for ordinal := 1; ; ordinal++ {
				code := models.ModelPlatformCodeCandidate(base, ordinal)
				if _, exists := reserved[code]; !exists {
					codes[i], reserved[code] = code, row.ID
					break
				}
			}
		}
		for i, row := range rows {
			if row.Code != nil && *row.Code == codes[i] {
				continue
			}
			if err := tx.Model(&models.ModelPlatform{}).Where("id = ?", row.ID).
				UpdateColumn("code", codes[i]).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	// MySQL DDL commits implicitly. Keep index creation outside the DML
	// transaction and record completion only after it succeeds; a partial run
	// can safely replay the normalization/backfill and the missing index.
	const codeIndex = "uidx_nasub_model_platform_code"
	if !m.HasIndex(&models.ModelPlatform{}, codeIndex) {
		if err := m.CreateIndex(&models.ModelPlatform{}, codeIndex); err != nil {
			return err
		}
	}
	return db.Where("version = ? AND app_code = ?", version, appCode).
		FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
}
