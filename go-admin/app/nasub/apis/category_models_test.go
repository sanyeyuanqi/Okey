package apis

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func callModelCategoryAPI(t *testing.T, db *gorm.DB, method, path string, body map[string]any) (int, []dto.TypeModelsView) {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(9), "rolekey": "admin", "nice": "operator"})
		c.Next()
	})
	router.GET("/api/v1/nasub/type-models", TypeModels{}.List)
	router.PUT("/api/v1/nasub/type-models/:channel_type", TypeModels{}.Save)
	router.PATCH("/api/v1/nasub/model-categories/:code", ModelCategories{}.Update)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	var response struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatalf("missing response envelope: %v / %s", err, w.Body.String())
	}
	var list []dto.TypeModelsView
	if method == http.MethodGet && response.Code == 200 {
		if err := json.Unmarshal(response.Data, &list); err != nil {
			t.Fatal(err)
		}
	}
	return response.Code, list
}

func TestModelCategoryAPIOptInAndURIHaveStrictIndependentScope(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.TypeModels{}, &models.CategoryModels{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/nasub/type-models", "/api/v1/nasub/type-models?includeCategories=false"} {
		if code, rows := callModelCategoryAPI(t, db, http.MethodGet, path, nil); code != 200 || len(rows) != 0 {
			t.Fatalf("default GET added catalogue entries: %d / %+v", code, rows)
		}
	}
	if code, rows := callModelCategoryAPI(t, db, http.MethodGet, "/api/v1/nasub/type-models?includeCategories=true", nil); code != 200 || len(rows) != 4 {
		t.Fatalf("opt-in GET missing complete supplementary registry: %d / %d", code, len(rows))
	}
	if code, _ := callModelCategoryAPI(t, db, http.MethodPut, "/api/v1/nasub/type-models/anthropic_enterprise", map[string]any{
		"models": "first, second,first", "disabled": "second", "channelType": 14, "categoryCode": "vercel_claude",
	}); code != 200 {
		t.Fatalf("string PUT rejected: %d", code)
	}
	var saved models.CategoryModels
	if err := db.Where("code = ?", "anthropic_enterprise").First(&saved).Error; err != nil || saved.Models != "first,second" || saved.Disabled != "second" {
		t.Fatalf("URI target was overwritten by body: %+v / %v", saved, err)
	}
	var count int64
	if err := db.Model(&models.TypeModels{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("string save wrote a numeric upload row: %d / %v", count, err)
	}
	if code, _ := callModelCategoryAPI(t, db, http.MethodPut, "/api/v1/nasub/type-models/14", map[string]any{
		"models": "numeric-model", "channelType": 1, "categoryCode": "anthropic_enterprise",
	}); code != 200 {
		t.Fatalf("numeric PUT compatibility broken: %d", code)
	}
	var numeric models.TypeModels
	if err := db.Where("channel_type = ?", 14).First(&numeric).Error; err != nil || numeric.Models != "numeric-model" {
		t.Fatalf("numeric URI target was overwritten: %+v / %v", numeric, err)
	}
	if code, rows := callModelCategoryAPI(t, db, http.MethodGet, "/api/v1/nasub/type-models", nil); code != 200 || len(rows) != 1 || rows[0].Code != "" || rows[0].Name != "" || rows[0].ChannelType != 14 {
		t.Fatalf("default numeric response changed: %d / %+v", code, rows)
	}
	if code, rows := callModelCategoryAPI(t, db, http.MethodGet, "/api/v1/nasub/type-models?includeCategories=true", nil); code != 200 || len(rows) != 5 || rows[1].Code != "anthropic_enterprise" || rows[1].Models != "first,second" {
		t.Fatalf("refresh did not retain saved category: %d / %+v", code, rows)
	}
	for _, code := range []string{"xai", "ocrarouter", "AWS_NEW", "99"} {
		if status, _ := callModelCategoryAPI(t, db, http.MethodPut, "/api/v1/nasub/type-models/"+code, map[string]any{"models": "model"}); status != 400 {
			t.Fatalf("excluded target %s accepted: %d", code, status)
		}
	}
}

func TestModelCategoryAPIEnterpriseLegacyAndCanonicalURIShareOneConfiguration(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.TypeModels{}, &models.CategoryModels{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"anthropic_ent", "anthropic_enterprise"} {
		if status, _ := callModelCategoryAPI(t, db, http.MethodPut, "/api/v1/nasub/type-models/"+code,
			map[string]any{"models": "first,second", "disabled": "second"}); status != 200 {
			t.Fatalf("legacy/canonical URI %s rejected: %d", code, status)
		}
	}
	var stored []models.CategoryModels
	if err := db.Find(&stored).Error; err != nil || len(stored) != 1 || stored[0].Code != "anthropic_enterprise" {
		t.Fatalf("PUT aliases split category models: %+v / %v", stored, err)
	}
	status, rows := callModelCategoryAPI(t, db, http.MethodGet, "/api/v1/nasub/type-models?includeCategories=true", nil)
	if status != 200 || len(rows) != 4 {
		t.Fatalf("canonical GET scope changed: %d / %+v", status, rows)
	}
	found := false
	for _, row := range rows {
		if row.Code == "anthropic_ent" {
			t.Fatalf("GET exposed the old code: %+v", row)
		}
		if row.Code == "anthropic_enterprise" {
			found = row.ChannelType == 0 && row.Models == "first,second" && row.Disabled == "second"
		}
	}
	if !found {
		t.Fatal("canonical GET did not retain saved values")
	}
}

func TestModelCategoryAPIGoogleClaudeLegacyAndCanonicalURIShareOneConfiguration(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.TypeModels{}, &models.CategoryModels{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"vertexai_claude", "google_vt_claude"} {
		if status, _ := callModelCategoryAPI(t, db, http.MethodPut, "/api/v1/nasub/type-models/"+code,
			map[string]any{"models": "first,second", "disabled": "second"}); status != 200 {
			t.Fatalf("Google Claude legacy/canonical URI %s rejected: %d", code, status)
		}
	}
	var stored []models.CategoryModels
	if err := db.Find(&stored).Error; err != nil || len(stored) != 1 || stored[0].Code != "google_vt_claude" {
		t.Fatalf("Google Claude PUT aliases split category models: %+v / %v", stored, err)
	}
	status, rows := callModelCategoryAPI(t, db, http.MethodGet, "/api/v1/nasub/type-models?includeCategories=true", nil)
	if status != 200 || len(rows) != 4 {
		t.Fatalf("Google rename changed GET scope: %d / %+v", status, rows)
	}
	found := false
	for _, row := range rows {
		if row.Code == "vertexai_claude" {
			t.Fatalf("GET exposed the old Google code: %+v", row)
		}
		if row.Code == "google_vt_claude" {
			found = row.ChannelType == 0 && row.Models == "first,second" && row.Disabled == "second"
		}
	}
	if !found {
		t.Fatal("canonical Google GET lost saved values")
	}
}
