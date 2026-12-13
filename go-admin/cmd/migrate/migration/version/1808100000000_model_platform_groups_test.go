package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestModelPlatformMigrationIsEmptyAndReplayPreservesBindings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	const version, app = "1808100000000", "nasub-model-platforms"
	if err := applyModelPlatformGroups(db, version, app); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&models.ModelPlatform{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("migration seeded dummy platforms: %d / %v", count, err)
	}
	row := models.ModelPlatform{Name: "Custom"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ModelPlatformCategory{PlatformID: row.ID, Code: "aws_new"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyModelPlatformGroups(db, version, app); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.ModelPlatformCategory{}).Where("platform_id = ? AND code = ?", row.ID, "aws_new").Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("migration replay removed memberships: %d / %v", count, err)
	}
	if err := db.Create(&models.ModelPlatform{Name: "Custom"}).Error; err == nil {
		t.Fatal("database allows duplicate platform names")
	}
	if err := db.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, app).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("migration marker not idempotent: %d / %v", count, err)
	}
}
