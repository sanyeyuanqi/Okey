package version

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestOpenRouterRedirectMigration(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.TypeModels{}, &models.CategoryModelMappings{}, &common.Migration{}); err != nil {
		t.Fatal(err)
	}
	original := append([]string{}, typeModelsSeed[20]...)
	original = append(original, "vendor-a/same", "vendor-b/same")
	row := models.TypeModels{ChannelType: 20, Models: strings.Join(original, ","), Disabled: "vendor-b/same"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	mapping := models.CategoryModelMappings{CategoryCode: "openrouter_claude", Mappings: `{"same":"manual/short","vendor-b/same":"manual/full","unrelated":"custom"}`}
	if err := db.Create(&mapping).Error; err != nil {
		t.Fatal(err)
	}
	const app, version = "nasub-openrouter-model-ids", "nasub-openrouter-model-ids-1810800000000"
	if err := seedOpenRouterModelIDs(db, version, app); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&mapping).Error; err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal([]byte(mapping.Mappings), &got); err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{"same": "manual/short", "same@vendor-b": "manual/full", "unrelated": "custom"}
	for _, name := range typeModelsSeed[20] {
		_, public, _ := strings.Cut(name, "/")
		expected[public] = name
	}
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("seed changed a manual redirect or lost a qualified model: %v", got)
	}
	if err := db.Model(&mapping).Update("mappings", "{}").Error; err != nil {
		t.Fatal(err)
	}
	if err := seedOpenRouterModelIDs(db, version, app); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&mapping).Error; err != nil || mapping.Mappings != "{}" {
		t.Fatalf("replay restored cleared redirects: %v / %v", mapping.Mappings, err)
	}
}
