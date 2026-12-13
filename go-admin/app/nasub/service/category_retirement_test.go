package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/glebarez/sqlite"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestRetiredModelCategoriesAreHiddenAndRejectedWithoutDeletingHistoricalData(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	if err := db.AutoMigrate(&models.TypeModels{}, &models.CategoryModels{}); err != nil {
		t.Fatal(err)
	}
	retired := []string{"aws_new", "awsp", "aws_sts", "claude_max", "openrouter_jev", "openrouter_enterprise_gemini", "openrouter_gpt", "openrouter_gemini"}
	if err := db.Create(&models.ModelPlatform{ID: 1, Name: "Historical platform"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, code := range append(append([]string{}, retired...), "azure_claude") {
		if err := db.Create(&models.ModelPlatformCategory{PlatformID: 1, Code: code}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.CategoryModels{Code: code, Models: "user-model,other-model", Disabled: "other-model"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	var beforeModels []models.CategoryModels
	var beforeLinks []models.ModelPlatformCategory
	if err := db.Unscoped().Order("code").Find(&beforeModels).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Order("platform_id, code").Find(&beforeLinks).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	platforms := ModelPlatforms{Service: coreservice.Service{Orm: db}}
	list, err := platforms.List(ctx)
	if err != nil || len(list) != 1 || !reflect.DeepEqual(list[0].CategoryCodes, []string{"azure_claude"}) {
		t.Fatalf("retired platform memberships leaked into the active UI: %+v / %v", list, err)
	}
	typeModels := typeModelsSvc(db)
	catalogue, err := typeModels.ListWithCategories(ctx, true)
	if err != nil || len(catalogue) != 4 {
		t.Fatalf("active supplementary catalogue is not four rows: %+v / %v", catalogue, err)
	}
	keptAzure := false
	for _, row := range catalogue {
		if row.Code == "azure_claude" {
			keptAzure = row.Models == "user-model,other-model" && row.Disabled == "other-model"
		}
	}
	if !keptAzure || !models.IsConfigurableModelCategory("azure_claude") {
		t.Fatal("the retained Azure Claude category was removed or lost its configuration")
	}
	for _, code := range retired {
		if models.IsConfigurableModelCategory(code) {
			t.Fatalf("retired code remains selectable: %s", code)
		}
		for _, row := range catalogue {
			if row.Code == code {
				t.Fatalf("retired model configuration leaked into GET: %+v", row)
			}
		}
		if err := typeModels.Save(ctx, dto.TypeModelsSaveReq{CategoryCode: code, Models: "replacement"}, 7, "operator"); err == nil || !isValidation(err) {
			t.Fatalf("retired category model save accepted: %s / %v", code, err)
		}
		for _, id := range []int{0, 1} {
			if _, err := platforms.Save(ctx, id, dto.ModelPlatformSaveReq{Name: "Historical platform", CategoryCodes: []string{code}}, 7, "operator"); err == nil || !isValidation(err) {
				t.Fatalf("retired platform category save accepted: %s id=%d / %v", code, id, err)
			}
		}
	}
	var afterModels []models.CategoryModels
	var afterLinks []models.ModelPlatformCategory
	if err := db.Unscoped().Order("code").Find(&afterModels).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Order("platform_id, code").Find(&afterLinks).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(beforeModels, afterModels) || !reflect.DeepEqual(beforeLinks, afterLinks) {
		t.Fatalf("catalogue removal changed historical user data: models=%+v -> %+v links=%+v -> %+v", beforeModels, afterModels, beforeLinks, afterLinks)
	}
}
