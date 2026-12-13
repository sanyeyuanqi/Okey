package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestModelPlatformOwnershipMigrationPreservesLegacyDuplicates(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&common.Migration{}, &models.ModelPlatform{}, &models.ModelPlatformCategory{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []models.ModelPlatform{{ID: 1, Name: "Legacy A"}, {ID: 2, Name: "Legacy B"}} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.ModelPlatformCategory{PlatformID: row.ID, Code: "anthropic"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	const version, app = "1808200000000", "nasub-model-platforms"
	if err := applyModelPlatformCategoryOwnership(db, version, app); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.ModelPlatformCatalogLock{}).Where("id = ?", 1).Update("revision", 17).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyModelPlatformCategoryOwnership(db, version, app); err != nil {
		t.Fatal(err)
	}
	var lock models.ModelPlatformCatalogLock
	if err := db.First(&lock, 1).Error; err != nil || lock.Revision != 17 {
		t.Fatalf("replay reset the existing catalogue lock: %+v / %v", lock, err)
	}
	var count int64
	if err := db.Model(&models.ModelPlatformCategory{}).Where("code = ?", "anthropic").Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("migration destroyed or reassigned legacy duplicates: %d / %v", count, err)
	}
	if err := db.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, app).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("migration marker not idempotent: %d / %v", count, err)
	}
}
