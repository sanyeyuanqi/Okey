package service

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestSupplementaryModelCategoriesPersistWithoutChangingNumericConsumers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "category-models.sqlite")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.TypeModels{}, &models.CategoryModels{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	svc := typeModelsSvc(db)
	ctx := context.Background()
	for _, id := range models.AllowedChannelTypes {
		if err := svc.Save(ctx, dtoSave(id, fmt.Sprintf("numeric-%d", id), ""), 7, "operator"); err != nil {
			t.Fatal(err)
		}
	}
	baseline, err := svc.List()
	if err != nil {
		t.Fatal(err)
	}
	baselineJSON, err := json.Marshal(baseline)
	if err != nil {
		t.Fatal(err)
	}
	quoteBaseline, err := (SupplierPricing{DB: db}).QuoteOptions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	all, err := svc.ListWithCategories(ctx, true)
	if err != nil || len(all) != 11 {
		t.Fatalf("initial catalogue rows=%d, err=%v", len(all), err)
	}
	categories := models.SupplementaryModelCategories()
	if len(categories) != 4 {
		t.Fatalf("supplementary registry expanded beyond the selected scope: %d", len(categories))
	}
	for i, category := range categories {
		row := all[len(baseline)+i]
		if row.Code != category.Code || row.Name != category.Name || row.ChannelType != 0 || row.Models != "" || row.Disabled != "" {
			t.Fatalf("unconfigured category invented values or lost identity: %+v", row)
		}
		if err := svc.Save(ctx, dto.TypeModelsSaveReq{CategoryCode: category.Code, Models: " shared-model, model-" + category.Code + ",shared-model", Disabled: "shared-model,unknown"}, 7, "operator"); err != nil {
			t.Fatalf("save %s: %v", category.Code, err)
		}
	}
	// An upsert keeps one independent record per code and records the writer.
	if err := svc.Save(ctx, dto.TypeModelsSaveReq{CategoryCode: "anthropic_enterprise", Models: "updated,other", Disabled: "other"}, 8, "second-operator"); err != nil {
		t.Fatal(err)
	}
	var saved models.CategoryModels
	if err := db.Where("code = ?", "anthropic_enterprise").First(&saved).Error; err != nil || saved.Models != "updated,other" || saved.Disabled != "other" || saved.CreateBy != 7 || saved.UpdateBy != 8 {
		t.Fatalf("category did not update independently: %+v / %v", saved, err)
	}
	var count int64
	if err := db.Model(&models.CategoryModels{}).Count(&count).Error; err != nil || count != 4 {
		t.Fatalf("category row count=%d: %v", count, err)
	}
	after, err := svc.ListWithCategories(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	afterJSON, _ := json.Marshal(after)
	if string(afterJSON) != string(baselineJSON) {
		t.Fatalf("default numeric response changed: %s -> %s", baselineJSON, afterJSON)
	}
	quoteAfter, err := (SupplierPricing{DB: db}).QuoteOptions(ctx)
	if err != nil || len(quoteAfter) != len(quoteBaseline) {
		t.Fatalf("read pricing options: %v", err)
	}
	for i, option := range quoteAfter {
		category, storedByCode := models.SupplementaryModelCategory(models.ModelCategoryForChannelType(option.ChannelType))
		if storedByCode {
			if !reflect.DeepEqual(option.Models, []string{"model-" + category.Code}) {
				t.Fatalf("wrong active models in %s pricing: %+v", category.Code, option)
			}
		} else if !reflect.DeepEqual(option, quoteBaseline[i]) {
			t.Fatalf("numeric pricing option changed: %+v", option)
		}
	}
	if types := models.AllowedChannelTypes; !reflect.DeepEqual(types, []int{1, 3, 14, 20, 24, 33, 41}) {
		t.Fatalf("configuration unexpectedly added channel adapters: %v", types)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	reopenedConn, err := reopened.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopenedConn.Close() })
	all, err = typeModelsSvc(reopened).ListWithCategories(ctx, true)
	if err != nil || len(all) != 11 {
		t.Fatalf("reopened catalogue rows=%d: %v", len(all), err)
	}
	if row := all[7]; row.Code != "anthropic_enterprise" || row.Models != "updated,other" || row.Disabled != "other" {
		t.Fatalf("restart lost category model configuration: %+v", row)
	}
}

func TestSupplementaryModelCategoriesRejectExcludedCodesAndShareValidation(t *testing.T) {
	db := newTypeModelsDB(t)
	if err := db.AutoMigrate(&models.CategoryModels{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	svc := typeModelsSvc(db)
	ctx := context.Background()
	for _, code := range []string{"ocrarouter", "opencode", "cloudflare", "minimax_gpt", "typesafe_jev", "meta_spark", "higgsfield_soul", "xai", "AWS_NEW", "unknown", "99"} {
		if err := svc.Save(ctx, dto.TypeModelsSaveReq{CategoryCode: code, Models: "some-model"}, 7, "operator"); err == nil || !isValidation(err) {
			t.Fatalf("excluded code %q accepted: %v", code, err)
		}
	}
	tooMany := make([]string, 201)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("model-%d", i)
	}
	for _, req := range []dto.TypeModelsSaveReq{
		{CategoryCode: "anthropic_enterprise", Models: ""},
		{CategoryCode: "anthropic_enterprise", Models: "has whitespace"},
		{CategoryCode: "anthropic_enterprise", Models: strings.Repeat("a", 129)},
		{CategoryCode: "anthropic_enterprise", Models: "first,second", Disabled: "first,second"},
		{CategoryCode: "anthropic_enterprise", Models: "first,second", Disabled: "bad disabled"},
		{CategoryCode: "anthropic_enterprise", Models: strings.Join(tooMany, ",")},
	} {
		if err := svc.Save(ctx, req, 7, "operator"); err == nil || !isValidation(err) {
			t.Fatalf("supplementary validation drifted: %v", err)
		}
	}
	var count int64
	if err := db.Model(&models.CategoryModels{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("rejected requests created category rows: %d / %v", count, err)
	}
	if err := svc.Save(ctx, dto.TypeModelsSaveReq{ChannelType: 99, Models: "some-model"}, 7, "operator"); err == nil || !isValidation(err) {
		t.Fatalf("numeric upload scope expanded: %v", err)
	}
}

func TestDefaultTypeModelsListDoesNotDependOnSupplementarySchema(t *testing.T) {
	db := newTypeModelsDB(t)
	svc := typeModelsSvc(db)
	if err := svc.Save(context.Background(), dtoSave(14, "original-model", ""), 7, "operator"); err != nil {
		t.Fatal(err)
	}
	rows, err := svc.ListWithCategories(context.Background(), false)
	if err != nil || len(rows) != 1 || rows[0].ChannelType != 14 || rows[0].Models != "original-model" {
		t.Fatalf("legacy list started reading the supplementary schema: %+v / %v", rows, err)
	}
}
