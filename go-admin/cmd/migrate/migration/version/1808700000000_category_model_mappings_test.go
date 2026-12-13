package version

import (
	"reflect"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestCategoryModelMappingsMigrationIsEmptyAndPreservesSavedAndLegacyValuesOnReplay(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&common.Migration{}, &models.TypeModels{}); err != nil {
		t.Fatal(err)
	}
	legacy := models.TypeModels{ChannelType: 14, Models: "public", Disabled: ""}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	const version, app = "1808700000000", "nasub-model-mappings"
	if err := applyCategoryModelMappings(db, version, app); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&models.CategoryModelMappings{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("migration seeded mappings: %d / %v", count, err)
	}
	saved := models.CategoryModelMappings{CategoryCode: "anthropic_claude", Mappings: `{"GPT":"Upper","gpt":"lower"}`}
	saved.CreateBy, saved.UpdateBy = 7, 8
	if err := db.Create(&saved).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&saved).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyCategoryModelMappings(db, version, app); err != nil {
		t.Fatal(err)
	}
	var after models.CategoryModelMappings
	if err := db.First(&after).Error; err != nil || !reflect.DeepEqual(after, saved) {
		t.Fatalf("replay changed saved case-sensitive mapping data: %+v -> %+v / %v", saved, after, err)
	}
	var afterLegacy models.TypeModels
	if err := db.First(&afterLegacy).Error; err != nil || !reflect.DeepEqual(afterLegacy, legacy) {
		t.Fatalf("migration changed old model values: %+v -> %+v / %v", legacy, afterLegacy, err)
	}
	if err := db.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, app).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("mapping migration marker duplicated: %d / %v", count, err)
	}
}
