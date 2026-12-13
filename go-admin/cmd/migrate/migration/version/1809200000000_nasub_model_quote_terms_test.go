package version

import (
	"github.com/glebarez/sqlite"
	"go-admin/app/nasub/models"
	common "go-admin/common/models"
	"gorm.io/gorm"
	"testing"
)

func TestModelQuoteTermsUpgradesOldPricesWithoutChangingRate(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{"CREATE TABLE nasub_model_quote (id INTEGER PRIMARY KEY, rate DECIMAL(7,4))", "CREATE TABLE nasub_model_quote_history (id INTEGER PRIMARY KEY, quote_id INTEGER, actor TEXT)", "INSERT INTO nasub_model_quote VALUES (7,.85)", "INSERT INTO nasub_model_quote_history VALUES (1,7,'creator'),(2,7,'editor')"} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if err := applyModelQuoteTerms(db, "1809200000000", "nasub-pricing"); err != nil {
			t.Fatal(err)
		}
	}
	var q models.ModelQuote
	if err := db.First(&q, 7).Error; err != nil || q.Rate != .85 || q.PriceUnit != "discount" || q.PriceMode != "flat" || q.Actor != "editor" || len(q.Tiers) != 0 {
		t.Fatalf("migrated quote=%+v err=%v", q, err)
	}
}
