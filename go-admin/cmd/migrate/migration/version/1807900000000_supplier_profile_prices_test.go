package version

import (
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

type legacySupplierProfilePrices struct {
	UserId    int `gorm:"primaryKey"`
	CreatedAt time.Time
	Level     int `gorm:"default:1"`
}

func (legacySupplierProfilePrices) TableName() string { return "nasub_portal_profile" }

func TestSupplierProfilePriceMigrationPreservesRowsAndReplays(t *testing.T) {
	for _, partial := range []bool{false, true} {
		t.Run(map[bool]string{false: "old_schema", true: "partial_schema"}[partial], func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
			if err != nil {
				t.Fatal(err)
			}
			conn, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			conn.SetMaxOpenConns(1)
			t.Cleanup(func() { _ = conn.Close() })
			if err := db.AutoMigrate(&legacySupplierProfilePrices{}, &common.Migration{}); err != nil {
				t.Fatal(err)
			}
			madeAt := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
			if err := db.Create(&legacySupplierProfilePrices{UserId: 42, CreatedAt: madeAt, Level: 2}).Error; err != nil {
				t.Fatal(err)
			}
			if partial {
				if err := db.Migrator().AddColumn(&models.PortalProfile{}, "CostPrice"); err != nil {
					t.Fatal(err)
				}
				if err := db.Table("nasub_portal_profile").Where("user_id = ?", 42).Update("cost_price", .812345).Error; err != nil {
					t.Fatal(err)
				}
			}
			const version, app = "1807900000000", "nasub-supplier-profile"
			for range 2 {
				if err := applySupplierProfilePrices(db, version, app); err != nil {
					t.Fatalf("migration failed: %v", err)
				}
			}
			var row models.PortalProfile
			if err := db.First(&row, 42).Error; err != nil || row.Level != 2 || !row.CreatedAt.Equal(madeAt) {
				t.Fatalf("migration changed original profile: %v", err)
			}
			if row.SalePrice != nil || (!partial && row.CostPrice != nil) || (partial && (row.CostPrice == nil || *row.CostPrice != .812345)) {
				t.Fatal("migration invented metadata or lost the partially applied value")
			}
			if err := db.Model(&row).Updates(map[string]any{"cost_price": 0, "sale_price": 1.234567}).Error; err != nil {
				t.Fatal(err)
			}
			if err := applySupplierProfilePrices(db, version, app); err != nil {
				t.Fatal(err)
			}
			db.First(&row, 42)
			if row.CostPrice == nil || *row.CostPrice != 0 || row.SalePrice == nil || *row.SalePrice != 1.234567 {
				t.Fatal("idempotent replay overwrote stored metadata")
			}
			var n int64
			if err := db.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, app).Count(&n).Error; err != nil || n != 1 {
				t.Fatalf("version marker not idempotent: %d, %v", n, err)
			}
		})
	}
}
