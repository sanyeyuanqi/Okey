package apis

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestCustomPlatformCategoryLifecycle(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}, &models.ModelPlatformCatalogLock{},
		&models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.TypeModels{}, &models.CategoryModels{}, &models.CategoryModelMappings{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ModelPlatformCatalogLock{ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	for _, platform := range []models.ModelPlatform{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}} {
		if err := db.Create(&platform).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.ModelPlatformCategory{PlatformID: 1, Code: "openai_gpt"}).Error; err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(9), "rolekey": "admin", "nice": "operator"})
		c.Next()
	})
	const path = "/api/v1/nasub/model-platforms"
	r.GET(path, ModelPlatforms{}.List)
	r.POST(path+"/:id/categories", ModelPlatforms{}.CreateCategory)
	r.DELETE(path+"/:id/categories/:code", ModelPlatforms{}.RemoveCategory)
	r.PUT(path+"/:id", ModelPlatforms{}.Save)
	r.GET("/api/v1/nasub/channel-types", Channels{}.ChannelTypes)
	const mappingPath = "/api/v1/nasub/category-model-mappings"
	r.GET(mappingPath, CategoryModelMappings{}.List)
	r.PUT(mappingPath+"/:category_code", CategoryModelMappings{}.Save)
	call := func(method, url string, body any, wantCode int, result any) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, url, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		var response struct {
			Code int
			Data json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || wantCode != response.Code {
			t.Fatalf("%s %s: got %s, want code %d", method, url, w.Body.String(), wantCode)
		}
		if result != nil {
			if err := json.Unmarshal(response.Data, result); err != nil {
				t.Fatal(err)
			}
		}
	}
	category := dto.ModelPlatformCategoryCreateReq{Name: "自定义类别", Code: "custom_chat"}
	var platform dto.ModelPlatformView
	call("POST", path+"/999/categories", category, 400, nil)
	call("POST", path+"/1/categories", category, 200, &platform)
	if platform.ID != 1 || !slices.Equal(platform.CategoryCodes, []string{category.Code, "openai_gpt"}) {
		t.Fatalf("creation did not add to existing platform categories: %+v", platform)
	}

	for _, code := range []string{category.Code, "openai_gpt", "anthropic", "azure_claude", "aws_sts", "14", "123456"} {
		call("POST", path+"/2/categories", dto.ModelPlatformCategoryCreateReq{Name: "冲突", Code: code}, 400, nil)
	}
	for _, retained := range []any{
		&models.ModelPlatformCategory{PlatformID: 1, Code: "legacy_bound"},
		&models.CategoryModels{Code: "legacy_models", Models: "saved-model"},
		&models.CategoryModelMappings{CategoryCode: "legacy_mapping", Mappings: "{}"},
	} {
		if err := db.Create(retained).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range []string{"legacy_bound", "legacy_models", "legacy_mapping"} {
		call("POST", path+"/2/categories", dto.ModelPlatformCategoryCreateReq{Name: "冲突", Code: code}, 400, nil)
	}
	// The display name is a label. The category code is its identity.
	call("POST", path+"/2/categories", dto.ModelPlatformCategoryCreateReq{Name: category.Name, Code: "custom_tools"}, 200, nil)

	var upload []dto.UploadPlatformView
	call("GET", "/api/v1/nasub/channel-types?purpose=upload-platforms", nil, 200, &upload)
	if len(upload) != 2 || len(upload[0].Categories) != 2 {
		t.Fatalf("unexpected upload catalogue: %+v", upload)
	}
	c := upload[0].Categories[0]
	if c.Code != category.Code || c.Name != category.Name || c.UploadSupported || c.ChannelType != 0 {
		t.Fatalf("custom category advertised the wrong name or adapter: %+v", c)
	}
	const modelPath = "/api/v1/nasub/type-models"
	if code, _ := callModelCategoryAPI(t, db, "PUT", modelPath+"/"+category.Code, map[string]any{
		"models": "model-a,model-b", "disabled": "model-b",
	}); code != 200 {
		t.Fatalf("could not edit models for custom category: %d", code)
	}
	entry := dto.CategoryModelMappingEntry{Model: "model-a", UpstreamModel: "upstream-a"}
	call("PUT", mappingPath+"/"+category.Code, dto.CategoryModelMappingsSaveReq{Mappings: []dto.CategoryModelMappingEntry{entry}}, 200, nil)

	shared := dto.ModelPlatformSaveReq{Name: "B", CategoryCodes: []string{category.Code, "custom_tools", category.Code}}
	call("PUT", path+"/2", shared, 200, &platform)
	if platform.ID != 2 || !slices.Equal(platform.CategoryCodes, []string{category.Code, "custom_tools"}) {
		t.Fatalf("sharing a category did not deduplicate repeated selection: %+v", platform)
	}
	call("GET", "/api/v1/nasub/channel-types?purpose=upload-platforms", nil, 200, &upload)
	if len(upload) != 2 {
		t.Fatalf("unexpected platform count: %+v", upload)
	}
	for _, platform := range upload {
		idx := slices.IndexFunc(platform.Categories, func(row dto.UploadCategoryView) bool { return row.Code == category.Code })
		if idx < 0 || platform.Categories[idx].Name != category.Name || platform.Categories[idx].UploadSupported || platform.Categories[idx].ChannelType != 0 {
			t.Fatalf("shared category missing or acquired an adapter: %+v", platform)
		}
		if !slices.Equal(platform.Categories[idx].Models, []string{"model-a"}) {
			t.Fatalf("shared category lost its configured models: %+v", platform)
		}
	}
	call("DELETE", path+"/1/categories/"+category.Code, nil, 200, &platform)
	if !slices.Equal(platform.CategoryCodes, []string{"openai_gpt"}) {
		t.Fatalf("removal changed unrelated categories: %+v", platform)
	}
	var platforms []dto.ModelPlatformView
	call("GET", path, nil, 200, &platforms)
	if len(platforms) != 2 || platforms[1].ID != 2 || !slices.Equal(platforms[1].CategoryCodes, []string{category.Code, "custom_tools"}) {
		t.Fatalf("removing one membership changed another platform: %+v", platforms)
	}
	status, rows := callModelCategoryAPI(t, db, "GET", modelPath+"?includeCategories=true", nil)
	idx := slices.IndexFunc(rows, func(row dto.TypeModelsView) bool { return row.Code == category.Code })
	if status != 200 || idx < 0 || rows[idx].Name != category.Name || rows[idx].Models != "model-a,model-b" ||
		rows[idx].Disabled != "model-b" || rows[idx].ChannelType != 0 {
		t.Fatalf("removing one membership lost the shared category or models: %+v", rows)
	}
	if code, numeric := callModelCategoryAPI(t, db, "GET", modelPath, nil); code != 200 || len(numeric) != 0 {
		t.Fatalf("configuration-only entry appeared in the numeric catalogue: %+v", numeric)
	}
	var mappings []dto.CategoryModelMappingsView
	call("GET", mappingPath, nil, 200, &mappings)
	mappingIndex := slices.IndexFunc(mappings, func(row dto.CategoryModelMappingsView) bool { return row.CategoryCode == category.Code })
	if mappingIndex < 0 || !slices.Equal(mappings[mappingIndex].Mappings, []dto.CategoryModelMappingEntry{entry}) {
		t.Fatalf("custom category did not retain its model mappings: %+v", mappings)
	}

	// Force a failure during membership insertion to verify the category definition rolls back too.
	const trigger = "CREATE TRIGGER reject_category_link BEFORE INSERT ON nasub_model_platform_category " +
		"WHEN NEW.code='binding_fails' BEGIN SELECT RAISE(ABORT, 'test binding failed'); END"
	if err := db.Exec(trigger).Error; err != nil {
		t.Fatal(err)
	}
	call("POST", path+"/2/categories", dto.ModelPlatformCategoryCreateReq{Name: "Fail", Code: "binding_fails"}, 500, nil)
	var count int64
	if err := db.Model(&models.CustomModelCategory{}).Where("code = ?", "binding_fails").Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("creation left an unbound definition: count=%d error=%v", count, err)
	}
}
