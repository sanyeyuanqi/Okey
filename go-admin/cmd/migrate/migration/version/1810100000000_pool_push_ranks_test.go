package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	common "go-admin/common/models"
)

func TestAddPoolPushRanksPreservesInheritedDefaults(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE nasub_pool (id INTEGER PRIMARY KEY, name TEXT, accept_new INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO nasub_pool VALUES (1, 'existing-site', 0)").Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := addPoolPushRanks(db, "1810100000000", "nasub-pool-intake"); err != nil {
			t.Fatal(err)
		}
	}
	var row struct {
		Name         string
		AcceptNew    bool
		PushPriority *int
		PushWeight   *int
	}
	if err := db.Table("nasub_pool").Where("id = 1").Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.Name != "existing-site" || row.AcceptNew || row.PushPriority != nil || row.PushWeight != nil {
		t.Fatal("migration changed existing settings or inheritance")
	}
}
