package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestModelCategoryMigrationCreatesOnlySeparateStorageAndReplays(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&models.TypeModels{}, &common.Migration{}); err != nil {
		t.Fatal(err)
	}
	original := models.TypeModels{ChannelType: 14, Models: "original,second", Disabled: "second"}
	if err := db.Create(&original).Error; err != nil {
		t.Fatal(err)
	}
	const version, app = "1808000000000", "nasub-model-categories"
	for range 2 {
		if err := applyModelCategoryConfiguration(db, version, app); err != nil {
			t.Fatal(err)
		}
	}
	var count int64
	if err := db.Model(&models.CategoryModels{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("migration invented supplementary model values: %d / %v", count, err)
	}
	var after models.TypeModels
	if err := db.First(&after, original.Id).Error; err != nil || after.Models != original.Models || after.Disabled != original.Disabled || after.ChannelType != 14 {
		t.Fatalf("migration changed original numeric configuration: %+v / %v", after, err)
	}
	if err := db.Create(&models.CategoryModels{Code: "vercel_claude", Models: "configured-model"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyModelCategoryConfiguration(db, version, app); err != nil {
		t.Fatal(err)
	}
	var category models.CategoryModels
	if err := db.Where("code = ?", "vercel_claude").First(&category).Error; err != nil || category.Models != "configured-model" {
		t.Fatalf("replay lost configured category: %+v / %v", category, err)
	}
	if err := db.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, app).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("migration marker not idempotent: %d / %v", count, err)
	}
}
