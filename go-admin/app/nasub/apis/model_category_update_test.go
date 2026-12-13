package apis

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestModelCategoryUpdateOnlyRenamesSharedCategories(t *testing.T) {
	router, db := uploadAPIRouter(t, 200)
	if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}, &models.ModelPlatformCatalogLock{},
		&models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.TypeModels{}, &models.CategoryModels{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ModelPlatformCatalogLock{ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.CustomModelCategory{Code: "custom_chat", Name: "Chat"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, platform := range []models.ModelPlatform{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}} {
		if err := db.Create(&platform).Error; err != nil {
			t.Fatal(err)
		}
		for _, code := range []string{"openai", "azure_claude", "custom_chat"} {
			if err := db.Create(&models.ModelPlatformCategory{PlatformID: platform.ID, Code: code}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	patch := func(code string, input map[string]any, want int) {
		t.Helper()
		got, _ := callModelCategoryAPI(t, db, "PATCH", "/api/v1/nasub/model-categories/"+code, input)
		if got != want {
			t.Fatalf("patch %s with %+v: got %d, want %d", code, input, got, want)
		}
	}
	const modelPath = "/api/v1/nasub/type-models"
	assertConfiguration := func(code string, channelType int, name, displayName, selection, disabled string) {
		t.Helper()
		status, rows := callModelCategoryAPI(t, db, "GET", modelPath+"?includeCategories=true", nil)
		i := slices.IndexFunc(rows, func(row dto.TypeModelsView) bool { return row.Code == code && row.ChannelType == channelType })
		if status != 200 || i < 0 || rows[i].Name != name || rows[i].DisplayName != displayName || rows[i].Models != selection || rows[i].Disabled != disabled {
			t.Fatalf("configuration for %q, type %d: %+v", code, channelType, rows)
		}
	}
	assertShared := func(code, name, displayName string, channelType int) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/channel-types?purpose=upload-platforms", nil))
		var res struct {
			Code int
			Data []dto.UploadPlatformView
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != 200 || len(res.Data) != 2 {
			t.Fatalf("supplier catalogue: %s", w.Body.String())
		}
		for _, platform := range res.Data {
			i := slices.IndexFunc(platform.Categories, func(c dto.UploadCategoryView) bool { return c.Code == code })
			if i < 0 {
				t.Fatalf("%s missing from %+v", code, platform)
			}
			c := platform.Categories[i]
			if c.Name != name || c.DisplayName != displayName || c.ChannelType != channelType || c.UploadSupported != (channelType != 0) {
				t.Fatalf("category under platform %d: %+v", platform.ID, c)
			}
		}
	}
	assertShared("openai_gpt", "OpenAI", "", 1)
	assertConfiguration("azure_claude", 0, "Azure Claude", "", "", "")
	assertConfiguration("custom_chat", 0, "Chat", "", "", "")
	patch("openai", map[string]any{"name": "Shared GPT"}, 200)
	assertConfiguration("", 1, "", "Shared GPT", "", "")
	if status, rows := callModelCategoryAPI(t, db, "GET", modelPath, nil); status != 200 || len(rows) != 0 {
		t.Fatalf("name-only change created a model whitelist: %+v", rows)
	}
	if err := db.Create(&models.TypeModels{ChannelType: 1, Models: "a,b", Disabled: "b"}).Error; err != nil {
		t.Fatal(err)
	}
	patch("openai_gpt", map[string]any{"name": "Renamed GPT"}, 200)
	assertConfiguration("", 1, "", "Renamed GPT", "a,b", "b")
	assertShared("openai_gpt", "Renamed GPT", "Renamed GPT", 1)
	for _, code := range []string{"azure_claude", "custom_chat"} {
		if err := db.Create(&models.CategoryModels{Code: code, Models: "m1,m2", Disabled: "m1"}).Error; err != nil {
			t.Fatal(err)
		}
		patch(code, map[string]any{"name": "Renamed label"}, 200)
		uploadType := 0
		if code == "azure_claude" {
			uploadType = models.ChannelTypeAzureClaude
		}
		assertShared(code, "Renamed label", "Renamed label", uploadType)
		assertConfiguration(code, 0, "Renamed label", "Renamed label", "m1,m2", "m1")
	}

	for _, invalid := range []map[string]any{{}, {"name": nil}, {"name": "  "}, {"name": 42}, {"models": "new", "disabled": ""}} {
		patch("openai_gpt", invalid, 400)
	}
	for field, value := range map[string]any{"models": "new", "disabled": "a", "code": "replacement", "unknown": true} {
		patch("openai_gpt", map[string]any{"name": "Invalid", field: value}, 400)
	}
	patch("never_registered", map[string]any{"name": "Invalid"}, 400)
	assertConfiguration("", 1, "", "Renamed GPT", "a,b", "b")
	assertShared("openai_gpt", "Renamed GPT", "Renamed GPT", 1)
}
