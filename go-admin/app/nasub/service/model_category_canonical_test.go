package service

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"github.com/glebarez/sqlite"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestModelPlatformCanonicalCodesDeduplicateAliasesPerPlatform(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	svc := ModelPlatforms{Service: coreservice.Service{Orm: db}}
	req := dto.ModelPlatformSaveReq{Name: "Canonical platform", CategoryCodes: []string{
		"openai", "openai_gpt", "azure", "azure_gpt", "anthropic", "anthropic_claude",
		"openrouter", "openrouter_claude", "awsb", "aws_bedrock", "anthropic_ent", "anthropic_enterprise",
		"ai_studio", "google_as_gemini", "vertexai", "google_vt_gemini", "vertexai_claude", "google_vt_claude",
	}}
	want := []string{"openai_gpt", "azure_gpt", "anthropic_claude", "openrouter_claude", "aws_bedrock", "anthropic_enterprise", "google_as_gemini", "google_vt_gemini", "google_vt_claude"}
	sort.Strings(want)
	created, err := svc.Save(context.Background(), 0, req, 7, "operator")
	if err != nil || !reflect.DeepEqual(created.CategoryCodes, want) {
		t.Fatalf("aliases were not deduplicated into canonical references: %+v / %v", created, err)
	}
	var stored []models.ModelPlatformCategory
	if err := db.Order("code").Find(&stored).Error; err != nil || len(stored) != len(want) {
		t.Fatalf("stored references: %+v / %v", stored, err)
	}
	for i, link := range stored {
		if link.Code != want[i] {
			t.Fatalf("legacy code persisted: %+v", link)
		}
	}
	req.CategoryCodes = []string{"openai", "openai_gpt"}
	if _, err := svc.Save(context.Background(), created.ID, req, 7, "operator"); err != nil {
		t.Fatalf("same owner could not retain aliased selection: %v", err)
	}
	for _, code := range []string{"openai", "openai_gpt"} {
		shared, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "Platform " + code, CategoryCodes: []string{code}}, 7, "operator")
		if err != nil || !reflect.DeepEqual(shared.CategoryCodes, []string{"openai_gpt"}) {
			t.Fatalf("shared alias was not canonicalized: %s / %+v / %v", code, shared, err)
		}
	}
}

func TestModelPlatformCanonicalReadsAndSharingUnderstandUnmigratedAliases(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	if err := db.Create(&models.ModelPlatform{ID: 1, Name: "Legacy"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"anthropic", "anthropic_claude"} {
		if err := db.Create(&models.ModelPlatformCategory{PlatformID: 1, Code: code}).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := ModelPlatforms{Service: coreservice.Service{Orm: db}}
	rows, err := svc.List(context.Background())
	if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0].CategoryCodes, []string{"anthropic_claude"}) {
		t.Fatalf("GET exposed old/duplicate aliases: %+v / %v", rows, err)
	}
	if _, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "New", CategoryCodes: []string{"anthropic_claude"}}, 7, "operator"); err != nil {
		t.Fatalf("new platform could not share canonical code with legacy platform: %v", err)
	}
	if _, err := svc.Save(context.Background(), 1, dto.ModelPlatformSaveReq{Name: "Legacy", CategoryCodes: []string{"anthropic"}}, 7, "operator"); err != nil {
		t.Fatalf("legacy owner could not retain canonical reference: %v", err)
	}
}

func TestSupplementaryEnterpriseCategoryAcceptsOldAndNewSaveButOnlyEmitsCanonical(t *testing.T) {
	db := newTypeModelsDB(t)
	if err := db.AutoMigrate(&models.CategoryModels{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	svc := typeModelsSvc(db)
	for _, code := range []string{"anthropic_ent", "anthropic_enterprise"} {
		if err := svc.Save(context.Background(), dto.TypeModelsSaveReq{CategoryCode: code, Models: "first,second", Disabled: "second"}, 7, "operator"); err != nil {
			t.Fatalf("PUT alias %s: %v", code, err)
		}
	}
	var stored []models.CategoryModels
	if err := db.Find(&stored).Error; err != nil || len(stored) != 1 || stored[0].Code != "anthropic_enterprise" || stored[0].Models != "first,second" || stored[0].Disabled != "second" {
		t.Fatalf("legacy alias created a split configuration: %+v / %v", stored, err)
	}
	rows, err := svc.ListWithCategories(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		if row.Code == "anthropic_ent" {
			t.Fatalf("GET emitted legacy code: %+v", row)
		}
		if row.Code == "anthropic_enterprise" {
			found = row.Models == "first,second" && row.Disabled == "second" && row.ChannelType == 0
		}
	}
	if !found {
		t.Fatal("GET did not expose the persisted canonical category")
	}
}

func TestModelPlatformGoogleCanonicalReadsAndSharingUnderstandLegacyAliases(t *testing.T) {
	for oldCode, canonical := range map[string]string{"ai_studio": "google_as_gemini", "vertexai": "google_vt_gemini", "vertexai_claude": "google_vt_claude"} {
		t.Run(oldCode, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			platformOwnershipSchema(t, db)
			if err := db.Create(&models.ModelPlatform{ID: 1, Name: "Legacy Google"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&models.ModelPlatformCategory{PlatformID: 1, Code: oldCode}).Error; err != nil {
				t.Fatal(err)
			}
			svc := ModelPlatforms{Service: coreservice.Service{Orm: db}}
			rows, err := svc.List(context.Background())
			if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0].CategoryCodes, []string{canonical}) {
				t.Fatalf("GET exposed a legacy Google code: %+v / %v", rows, err)
			}
			for _, code := range []string{oldCode, canonical} {
				shared, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "Platform " + code, CategoryCodes: []string{code}}, 7, "operator")
				if err != nil || !reflect.DeepEqual(shared.CategoryCodes, []string{canonical}) {
					t.Fatalf("shared Google alias was not canonicalized: %s / %+v / %v", code, shared, err)
				}
			}
			saved, err := svc.Save(context.Background(), 1, dto.ModelPlatformSaveReq{Name: "Legacy Google", CategoryCodes: []string{oldCode, canonical}}, 7, "operator")
			if err != nil || !reflect.DeepEqual(saved.CategoryCodes, []string{canonical}) {
				t.Fatalf("owner could not retain and deduplicate its Google category: %+v / %v", saved, err)
			}
		})
	}
}

func TestSupplementaryGoogleClaudeCategorySharesOneCanonicalConfiguration(t *testing.T) {
	db := newTypeModelsDB(t)
	if err := db.AutoMigrate(&models.CategoryModels{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	svc := typeModelsSvc(db)
	for _, code := range []string{"vertexai_claude", "google_vt_claude"} {
		if err := svc.Save(context.Background(), dto.TypeModelsSaveReq{CategoryCode: code, Models: "first,second", Disabled: "second"}, 7, "operator"); err != nil {
			t.Fatalf("Google Claude PUT alias %s: %v", code, err)
		}
	}
	var stored []models.CategoryModels
	if err := db.Find(&stored).Error; err != nil || len(stored) != 1 || stored[0].Code != "google_vt_claude" || stored[0].Models != "first,second" || stored[0].Disabled != "second" {
		t.Fatalf("Google Claude aliases split the saved configuration: %+v / %v", stored, err)
	}
	rows, err := svc.ListWithCategories(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range rows {
		if row.Code == "vertexai_claude" {
			t.Fatalf("GET emitted legacy Google code: %+v", row)
		}
		if row.Code == "google_vt_claude" {
			found = row.Models == "first,second" && row.Disabled == "second" && row.ChannelType == 0
		}
	}
	if !found {
		t.Fatal("GET did not expose the persisted Google Claude configuration")
	}
}
