package version

import (
	"bytes"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestPoolIntakeMigrationPreservesDisabledAndExistingRules(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE nasub_pool (id INTEGER PRIMARY KEY, accept_new BOOLEAN, pat BLOB)").Error; err != nil {
		t.Fatal(err)
	}
	credential := []byte{2, 0, 9}
	if err := db.Exec("INSERT INTO nasub_pool VALUES (1,0,?)", credential).Error; err != nil {
		t.Fatal(err)
	}
	run := func() {
		t.Helper()
		if err := addPoolIntakeCategories(db, "1809900000000", "nasub-pool-intake"); err != nil {
			t.Fatal(err)
		}
	}
	run()
	read := func() models.Pool {
		t.Helper()
		var row models.Pool
		if err := db.Unscoped().Table("nasub_pool").Select("id, accept_new, pat, accepted_categories, intake_configured, intake_updated_at").Take(&row).Error; err != nil {
			t.Fatal(err)
		}
		return row
	}
	row := read()
	if row.AcceptNew || row.AcceptedCategories != nil || row.IntakeUpdatedAt != nil || row.IntakeConfigured || !bytes.Equal(row.Pat, credential) {
		t.Fatal("existing pool state changed")
	}
	if err := db.Exec("UPDATE nasub_pool SET accepted_categories='[]', intake_configured=true WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	run()
	if row = read(); row.AcceptedCategories == nil || len(row.AcceptedCategories) != 0 || !row.IntakeConfigured {
		t.Fatal("migration rewrote a saved rule")
	}
}
