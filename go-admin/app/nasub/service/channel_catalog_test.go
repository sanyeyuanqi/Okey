package service

import (
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
)

func TestChannelCatalogResolvesCapturedAndUniqueHistoricalPlatforms(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	for _, row := range []any{
		&models.ModelCategoryDisplayName{Code: "azure_gpt", Name: "Azure GPT production"},
		&models.ModelPlatform{ID: 1, Name: "Azure"},
		&models.ModelPlatform{ID: 2, Name: "Staging", Disabled: true},
		&models.ModelPlatformCategory{PlatformID: 1, Code: "azure"},
		&models.ModelPlatformCategory{PlatformID: 2, Code: "azure_gpt"},
		&models.ModelPlatformCategory{PlatformID: 2, Code: "azure_claude"},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	c, err := LoadChannelCatalog(db)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(c.Formats, KeyFormatOption{Code: "azure_gpt", Name: "Azure GPT production", DisplayName: "Azure GPT production"}) {
		t.Fatalf("format options: %+v", c.Formats)
	}
	for _, test := range []struct {
		code                   string
		recorded               int
		wantName, wantPlatform string
	}{
		{"azure_gpt", 0, "Azure GPT production", ""},
		{"azure_gpt", 1, "Azure GPT production", "Azure"},
		{"azure_claude", 0, "Azure Claude", "Staging"},
		{"azure_claude", 1, "Azure Claude", "Azure"},
		{"azure_claude", 77, "Azure Claude", ""},
		{"retired_custom", 0, "retired_custom", ""},
	} {
		row := channels.Classification{CategoryCode: test.code, PlatformID: test.recorded}
		c.Resolve(&row)
		if row.CategoryName != test.wantName || row.PlatformName != test.wantPlatform {
			t.Errorf("record %+v resolved to %+v", test, row)
		}
	}
}
