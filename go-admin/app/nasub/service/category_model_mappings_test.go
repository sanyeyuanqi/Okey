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
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func categoryMappingsDB(t *testing.T, dsn string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.CategoryModelMappings{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.TypeModels{}, &models.CategoryModels{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCategoryModelMappingsReplaceClearAndPersistWithoutChangingExistingConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "category-mappings.sqlite")
	db := categoryMappingsDB(t, path)
	legacy := models.TypeModels{ChannelType: 14, Models: "public-model", Disabled: ""}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	svc := CategoryModelMappings{Service: coreservice.Service{Orm: db}}
	ctx := context.Background()
	list, err := svc.List(ctx)
	if err != nil || len(list) != len(models.ConfigurableModelCategories()) {
		t.Fatalf("initial complete category list: %+v / %v", list, err)
	}
	for _, row := range list {
		if row.Mappings == nil || len(row.Mappings) != 0 || !models.IsConfigurableModelCategory(row.CategoryCode) {
			t.Fatalf("unconfigured category invented mappings: %+v", row)
		}
	}
	req := dto.CategoryModelMappingsSaveReq{Mappings: []dto.CategoryModelMappingEntry{
		{Model: " GPT ", UpstreamModel: " arn:aws:bedrock:region:model/Upper "},
		{Model: "gpt", UpstreamModel: "publishers/vendor/models/lower@latest"},
	}}
	want := []dto.CategoryModelMappingEntry{{Model: "GPT", UpstreamModel: "arn:aws:bedrock:region:model/Upper"}, {Model: "gpt", UpstreamModel: "publishers/vendor/models/lower@latest"}}
	got, err := svc.Save(ctx, "vertexai_claude", req, 7, "operator")
	if err != nil || got.CategoryCode != "google_vt_claude" || !reflect.DeepEqual(got.Mappings, want) {
		t.Fatalf("alias save lost case-sensitive mappings: %+v / %v", got, err)
	}
	if _, err := svc.Save(ctx, "google_vt_claude", dto.CategoryModelMappingsSaveReq{Mappings: []dto.CategoryModelMappingEntry{{Model: "only", UpstreamModel: "upstream"}}}, 8, "editor"); err != nil {
		t.Fatal(err)
	}
	var stored models.CategoryModelMappings
	if err := db.First(&stored).Error; err != nil || stored.CategoryCode != "google_vt_claude" || stored.CreateBy != 7 || stored.UpdateBy != 8 || stored.Mappings != `{"only":"upstream"}` {
		t.Fatalf("replace/upsert split aliases or lost original creator: %+v / %v", stored, err)
	}
	cleared, err := svc.Save(ctx, "google_vt_claude", dto.CategoryModelMappingsSaveReq{Mappings: []dto.CategoryModelMappingEntry{}}, 8, "editor")
	if err != nil || cleared.Mappings == nil || len(cleared.Mappings) != 0 {
		t.Fatalf("explicit empty array did not clear mappings: %+v / %v", cleared, err)
	}
	if _, err := svc.Save(ctx, "google_vt_claude", req, 8, "editor"); err != nil {
		t.Fatal(err)
	}
	var after models.TypeModels
	if err := db.First(&after).Error; err != nil || !reflect.DeepEqual(after, legacy) {
		t.Fatalf("category mapping changed numeric model configuration: %+v -> %+v / %v", legacy, after, err)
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
	list, err = (&CategoryModelMappings{Service: coreservice.Service{Orm: reopened}}).List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range list {
		if row.CategoryCode == "google_vt_claude" {
			found = reflect.DeepEqual(row.Mappings, want)
		}
	}
	if !found {
		t.Fatalf("restart lost the saved category defaults: %+v", list)
	}
}

func TestCategoryModelMappingsValidateScopeDuplicatesAndIdentifierLimits(t *testing.T) {
	db := categoryMappingsDB(t, ":memory:")
	svc := CategoryModelMappings{Service: coreservice.Service{Orm: db}}
	ctx := context.Background()
	valid := dto.CategoryModelMappingsSaveReq{Mappings: []dto.CategoryModelMappingEntry{{Model: "valid", UpstreamModel: "upstream"}}}
	for _, code := range []string{"unknown", "14", "OPENAI_GPT", "aws_new", "awsp", "aws_sts", "claude_max", "openrouter_jev", "openrouter_enterprise_gemini", "openrouter_gpt", "openrouter_gemini"} {
		if _, err := svc.Save(ctx, code, valid, 7, "operator"); err == nil || !isValidation(err) {
			t.Fatalf("unsupported category %s accepted: %v", code, err)
		}
	}
	bad := []dto.CategoryModelMappingsSaveReq{
		{},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: "m", UpstreamModel: ""}}},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: "m", UpstreamModel: "has whitespace"}}},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: "m", UpstreamModel: "line\nbreak"}}},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: "m", UpstreamModel: "has,comma"}}},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: "m", UpstreamModel: strings.Repeat("u", 513)}}},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: "", UpstreamModel: "up"}}},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: "has whitespace", UpstreamModel: "up"}}},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: strings.Repeat("m", 129), UpstreamModel: "up"}}},
		{Mappings: []dto.CategoryModelMappingEntry{{Model: " m ", UpstreamModel: "one"}, {Model: "m", UpstreamModel: "two"}}},
	}
	tooMany := dto.CategoryModelMappingsSaveReq{Mappings: make([]dto.CategoryModelMappingEntry, 201)}
	for i := range tooMany.Mappings {
		tooMany.Mappings[i] = dto.CategoryModelMappingEntry{Model: fmt.Sprintf("m-%d", i), UpstreamModel: "up"}
	}
	bad = append(bad, tooMany)
	for _, req := range bad {
		if _, err := svc.Save(ctx, "openai_gpt", req, 7, "operator"); err == nil || !isValidation(err) {
			t.Fatalf("invalid mapping was accepted: %+v / %v", req, err)
		}
	}
	var count int64
	if err := db.Model(&models.CategoryModelMappings{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("rejected requests wrote category mappings: %d / %v", count, err)
	}
	large := dto.CategoryModelMappingsSaveReq{Mappings: make([]dto.CategoryModelMappingEntry, 200)}
	for i := range large.Mappings {
		large.Mappings[i] = dto.CategoryModelMappingEntry{Model: fmt.Sprintf("m-%03d", i), UpstreamModel: strings.Repeat("u", 512)}
	}
	if _, err := svc.Save(ctx, "openai", large, 7, "operator"); err != nil {
		t.Fatalf("documented maximum mapping set rejected: %v", err)
	}
	var stored models.CategoryModelMappings
	if err := db.First(&stored).Error; err != nil || len(stored.Mappings) <= 65535 {
		t.Fatalf("mapping storage did not support the full configured limit: length=%d / %v", len(stored.Mappings), err)
	}
	var decoded map[string]string
	if err := json.Unmarshal([]byte(stored.Mappings), &decoded); err != nil || len(decoded) != 200 {
		t.Fatalf("large mapping lost entries: %d / %v", len(decoded), err)
	}
}
