package service

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestModelPlatformsPersistIndependentCategoriesAndKeepCatalogueIndependent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model-platforms.sqlite")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}, &models.ModelPlatformCatalogLock{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.TypeModels{}, &models.CategoryModels{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ModelPlatformCatalogLock{ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	svc := ModelPlatforms{Service: coreservice.Service{Orm: db}}
	ctx := context.Background()
	if rows, err := svc.List(ctx); err != nil || len(rows) != 0 || rows == nil {
		t.Fatalf("platforms were seeded or empty response was null: %+v / %v", rows, err)
	}
	first, err := svc.Save(ctx, 0, dto.ModelPlatformSaveReq{Name: "  Claude 演示平台  ", CategoryCodes: []string{"azure_claude", "anthropic", "anthropic"}}, 7, "operator")
	if err != nil || first.ID <= 0 || first.Name != "Claude 演示平台" || !reflect.DeepEqual(first.CategoryCodes, []string{"anthropic_claude", "azure_claude"}) {
		t.Fatalf("create with category set: %+v / %v", first, err)
	}
	second, err := svc.Save(ctx, 0, dto.ModelPlatformSaveReq{Name: "Other", CategoryCodes: []string{"anthropic", "vercel_claude"}}, 7, "operator")
	if err != nil || second.ID == first.ID || !reflect.DeepEqual(second.CategoryCodes, []string{"anthropic_claude", "vercel_claude"}) {
		t.Fatalf("independent category assignment failed: %+v / %v", second, err)
	}
	for _, req := range []dto.ModelPlatformSaveReq{
		{Name: "Claude 演示平台"}, {Name: " "}, {Name: strings.Repeat("界", 81)},
		{Name: "bad", CategoryCodes: []string{"xai"}}, {Name: "bad", CategoryCodes: []string{"azure_openai"}},
		{Name: "bad", CategoryCodes: []string{"AWS_NEW"}},
	} {
		if _, err := svc.Save(ctx, 0, req, 7, "operator"); err == nil || !isValidation(err) {
			t.Fatalf("invalid create accepted: %+v / %v", req, err)
		}
	}
	// Both tables must roll back when membership replacement fails.
	if err := db.Exec("CREATE TRIGGER reject_platform_category BEFORE INSERT ON nasub_model_platform_category BEGIN SELECT RAISE(ABORT, 'test failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Save(ctx, first.ID, dto.ModelPlatformSaveReq{Name: "uncommitted", CategoryCodes: []string{"openai"}}, 7, "operator"); err == nil {
		t.Fatal("member write failure did not fail the transaction")
	}
	if err := db.Exec("DROP TRIGGER reject_platform_category").Error; err != nil {
		t.Fatal(err)
	}
	rows, err := svc.List(ctx)
	if err != nil || len(rows) != 2 || rows[0].Name != first.Name || !reflect.DeepEqual(rows[0].CategoryCodes, first.CategoryCodes) {
		t.Fatalf("failed update partially changed platform/members: %+v / %v", rows, err)
	}
	empty, err := svc.Save(ctx, first.ID, dto.ModelPlatformSaveReq{Name: first.Name, CategoryCodes: []string{}}, 8, "second")
	if err != nil || empty.CategoryCodes == nil || len(empty.CategoryCodes) != 0 {
		t.Fatalf("empty category set not supported: %+v / %v", empty, err)
	}
	var count int64
	if err := db.Model(&models.ModelPlatformCategory{}).Where("platform_id = ?", first.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("old membership not replaced: %d / %v", count, err)
	}
	if err := svc.Delete(ctx, second.ID, 7, "operator"); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.ModelPlatformCategory{}).Where("platform_id = ?", second.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("delete left orphan memberships: %d / %v", count, err)
	}
	for _, table := range []any{&models.TypeModels{}, &models.CategoryModels{}} {
		if err := db.Model(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("platform lifecycle changed model configuration rows: %d / %v", count, err)
		}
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
	conn, err = reopened.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	rows, err = (&ModelPlatforms{Service: coreservice.Service{Orm: reopened}}).List(ctx)
	if err != nil || len(rows) != 1 || rows[0].ID != first.ID || rows[0].CategoryCodes == nil || len(rows[0].CategoryCodes) != 0 {
		t.Fatalf("restart lost platform metadata: %+v / %v", rows, err)
	}
}
