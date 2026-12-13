package service

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestPoolDetailOffersActivePublicModelsPerCategory(t *testing.T) {
	db := proxyPoolDB(t)
	if err := db.AutoMigrate(&models.Pool{}, &models.TypeModels{}, &models.CategoryModels{}); err != nil {
		t.Fatal(err)
	}
	site := models.Pool{Name: "Test", BaseUrl: "https://test.example"}
	if err := db.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&[]models.TypeModels{
		{ChannelType: 1, Models: "gpt-a,gpt-b,gpt-c", Disabled: "gpt-b"},
		{ChannelType: 20, Models: "anthropic/claude-a,anthropic/claude-b", Disabled: "anthropic/claude-a"},
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.CategoryModels{Code: "google_vt_claude", Models: "vt-a,vt-b", Disabled: "vt-b"}).Error; err != nil {
		t.Fatal(err)
	}
	s := Pools{Service: service.Service{Orm: db}}
	var view dto.PoolView
	if err := s.Get(site.Id, &view); err != nil {
		t.Fatal(err)
	}
	got := make(map[string][]string)
	for _, option := range view.CategoryOptions {
		got[option.Code] = option.Models
	}
	for code, want := range map[string][]string{
		"openai_gpt": {"gpt-a", "gpt-c"}, "openrouter_claude": {"claude-b"},
		"google_vt_claude": {"vt-a"}, "google_vt_gemini": nil,
	} {
		if !slices.Equal(got[code], want) {
			t.Errorf("%s: got %v, want %v", code, got[code], want)
		}
	}
	for _, option := range s.views([]models.Pool{site}, nil)[0].CategoryOptions {
		if len(option.Models) != 0 {
			t.Fatal("site list should not repeat the model catalogue")
		}
	}
}

func TestPoolIntakeJSONContract(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`{}`, ""}, {`{"accepted_categories":null}`, "null"},
		{`{"accepted_categories":[]}`, "[]"}, {`{"accepted_categories":["aws_bedrock"]}`, `["aws_bedrock"]`},
	} {
		var req dto.PoolsUpdateReq
		if err := json.Unmarshal([]byte(tc.body), &req); err != nil {
			t.Fatal(err)
		}
		if got := string(inOf(req.PoolsControl).AcceptedCategories); got != tc.want {
			t.Fatalf("%s became %q", tc.body, got)
		}
	}
	at := time.Now().UTC()
	pools := Pools{}
	rows := pools.views([]models.Pool{
		{AuthMode: "bearer"},
		{AuthMode: "bearer", AcceptedCategories: []string{}, IntakeConfigured: true, IntakeUpdatedBy: "operator", IntakeUpdatedAt: &at},
	}, nil)
	if rows[0].AcceptedCategories != nil || rows[0].IntakeConfigured || rows[0].IntakeUpdatedAt != nil {
		t.Fatal("unconfigured site lost default")
	}
	if rows[1].AcceptedCategories == nil || rows[1].IntakeUpdatedBy != "operator" || !rows[1].IntakeConfigured {
		t.Fatal("explicit deny-all lost")
	}
	codes := map[string]bool{}
	for _, option := range rows[0].CategoryOptions {
		if codes[option.Code] || option.Name == "" {
			t.Fatalf("bad category option %q", option.Code)
		}
		if option.UploadSupported != (option.Code != "anthropic_enterprise") || (option.UploadSupported && models.ModelCategoryForChannelType(option.ChannelType) != option.Code) {
			t.Fatalf("wrong upload capability for %s", option.Code)
		}
		codes[option.Code] = true
	}
	for _, code := range models.ConfigurableModelCategoryCodes() {
		if !codes[code] {
			t.Fatalf("missing category option %s", code)
		}
	}
}
