package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestPoolRuleMigrationPreservesExistingConfiguration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE nasub_pool (id INTEGER PRIMARY KEY, intake_revision INTEGER, accepted_categories TEXT, push_priority INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO nasub_pool VALUES(1,17,'["openai_gpt"]',12)`).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := addPoolPushRuleHistory(db, "1810300000000", "nasub-instance-push-rules"); err != nil {
			t.Fatal(err)
		}
	}
	var pool models.Pool
	if err := db.Unscoped().Take(&pool).Error; err != nil || pool.IntakeRevision != 17 || len(pool.AcceptedCategories) != 1 ||
		pool.AcceptedCategories[0] != "openai_gpt" || pool.PushPriority == nil || *pool.PushPriority != 12 || len(pool.CategoryRules) != 0 {
		t.Fatalf("unexpected migrated rules: %+v, %v", pool.PushRuleSnapshot(), err)
	}
	var count int64
	if err := db.Model(&models.PoolPushRuleHistory{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("unexpected historical entries: %d, %v", count, err)
	}
}
