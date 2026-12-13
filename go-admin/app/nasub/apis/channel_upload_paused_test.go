package apis

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func TestUploadPlatformCatalogueUsesEnabledConfigurationDuringUploadPause(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "")
	for _, caller := range []int{9, 200} {
		t.Run(map[int]string{9: "admin", 200: "supplier"}[caller], func(t *testing.T) {
			r, db := uploadAPIRouter(t, caller)
			if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.TypeModels{}, &models.CategoryModels{}); err != nil {
				t.Fatal(err)
			}
			code := "catalog"
			for _, platform := range []models.ModelPlatform{
				{ID: 1, Name: "A platform", Code: &code}, {ID: 2, Name: "Empty platform"}, {ID: 3, Name: "Hidden platform", Disabled: true},
			} {
				if err := db.Create(&platform).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Create(&[]models.ModelPlatformCategory{
				{PlatformID: 1, Code: "openai"}, {PlatformID: 1, Code: "openai_gpt"}, {PlatformID: 1, Code: "azure_claude"},
				{PlatformID: 1, Code: "retired"}, {PlatformID: 1, Code: "anthropic_enterprise"}, {PlatformID: 3, Code: "aws_bedrock"},
			}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&models.TypeModels{ChannelType: 1, Models: "z-gpt,off,a-gpt", Disabled: "off"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&[]models.CategoryModels{
				{Code: "azure_claude", Models: "c2,c1,off", Disabled: "off"},
				{Code: "openai_gpt", Models: "wrong-store"},
			}).Error; err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/channel-types?purpose=upload-platforms", nil))
			var res struct {
				Code int
				Data []dto.UploadPlatformView
			}
			if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != http.StatusOK {
				t.Fatalf("catalogue response: %s", w.Body.String())
			}
			want := []dto.UploadPlatformView{
				{ID: 1, Name: "A platform", Code: code, Categories: []dto.UploadCategoryView{
					{ModelCategoryDefinition: models.ModelCategoryDefinition{Code: "anthropic_enterprise", Name: "Anthropic 企业订阅号"}, Models: []string{}},
					{ModelCategoryDefinition: models.ModelCategoryDefinition{Code: "azure_claude", Name: "Azure Claude", ChannelType: models.ChannelTypeAzureClaude, UploadSupported: true}, Models: []string{"c2", "c1"}},
					{ModelCategoryDefinition: models.ModelCategoryDefinition{Code: "openai_gpt", Name: "OpenAI", ChannelType: 1, UploadSupported: true}, Models: []string{"z-gpt", "a-gpt"}},
				}},
				{ID: 2, Name: "Empty platform", Categories: []dto.UploadCategoryView{}},
			}
			if !reflect.DeepEqual(res.Data, want) {
				t.Fatalf("catalogue: got %+v, want %+v", res.Data, want)
			}
		})
	}
}

func uploadAPIRouter(t *testing.T, caller ...int) (*gin.Engine, *gorm.DB) {
	t.Helper()
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.Pool{}); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	identity := 9
	if len(caller) > 0 {
		identity = caller[0]
	}
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(identity), "nice": "operator", "datascope": "1"})
		c.Next()
	})
	api := Channels{}
	r.POST("/channels", api.InsertChannel)
	r.POST("/channels/:id/placements/:pool_id/retry", api.RetryPlacement)
	r.GET("/channel-types", api.ChannelTypes)
	return r, db
}

// The deployment pause takes precedence even if an enabled instance accepts the key.
func TestChannelUploadAndRefillPaused(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "")
	r, db := uploadAPIRouter(t)
	for _, site := range []models.Pool{
		{Name: "receiver", BaseUrl: "https://receiver.example", IntakeConfigured: true, AcceptNew: true},
		{Name: "unconfigured", BaseUrl: "https://unconfigured.example", AcceptNew: true},
		{Name: "disabled", BaseUrl: "https://disabled.example", IntakeConfigured: true},
		{Name: "empty", BaseUrl: "https://empty.example", IntakeConfigured: true, AcceptNew: true, AcceptedCategories: []string{}},
		{Name: "unsupported", BaseUrl: "https://unsupported.example", IntakeConfigured: true, AcceptNew: true, AcceptedCategories: []string{"anthropic_enterprise"}},
	} {
		if err := db.Create(&site).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"/channels", "/channels/3/placements/7/retry"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader("invalid json")))
		var res struct {
			Code int
			Msg  string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != http.StatusServiceUnavailable || res.Code != http.StatusServiceUnavailable || res.Msg != channels.UploadPausedMessage {
			t.Fatalf("%s: HTTP %d %s", path, w.Code, w.Body.String())
		}
	}
}

func TestPausedUploadCatalogIsEmpty(t *testing.T) {
	r, _ := uploadAPIRouter(t)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/channel-types?purpose=upload", nil))
	var res struct {
		Code int
		Data []any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != http.StatusOK || res.Data == nil || len(res.Data) != 0 {
		t.Fatalf("catalog: HTTP %d %s", w.Code, w.Body.String())
	}
}

func TestConfiguredUploadRestoresValidationAndRetryParsing(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "true")
	r, db := uploadAPIRouter(t)
	site := models.Pool{Name: "receiver", BaseUrl: "https://receiver.example", IntakeConfigured: true, AcceptNew: true, AcceptedCategories: []string{"openai_gpt"}}
	if err := db.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, body string }{
		{"/channels", "invalid json"},
		{"/channels", `{"template_id":123}`},
		{"/channels/not-an-id/placements/7/retry", ""},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		var res struct {
			Code int
			Msg  string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != http.StatusBadRequest || res.Msg == channels.UploadPausedMessage {
			t.Fatalf("active %s: HTTP %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	if err := db.AutoMigrate(&models.Template{}, &models.TypeModels{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Template{Name: "receiving-openai", ChannelType: 1, PoolId: int64(site.Id), Models: "test-model", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/channel-types?purpose=upload", nil))
	var catalog struct {
		Code int
		Data []struct {
			Type   int
			Models string
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &catalog); err != nil || catalog.Code != http.StatusOK || len(catalog.Data) != 1 || catalog.Data[0].Type != 1 || catalog.Data[0].Models != "test-model" {
		t.Fatalf("active catalogue missing allowed model: %s", w.Body.String())
	}
}

func TestUploadGateReadFailureIsNotAnEmptyCatalog(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "true")
	r, db := uploadAPIRouter(t)
	if err := db.Migrator().DropTable(&models.Pool{}); err != nil {
		t.Fatal(err)
	}
	for _, request := range []struct{ method, path string }{
		{http.MethodPost, "/channels"}, {http.MethodGet, "/channel-types?purpose=upload"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(request.method, request.path, nil))
		var res struct {
			Code int
			Msg  string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != http.StatusInternalServerError || strings.Contains(res.Msg, "nasub_pool") {
			t.Fatalf("read failure must be an opaque error: %s", w.Body.String())
		}
	}
}

func TestEditingCatalogueKeepsLegacyModelsWithoutOpeningUploadsOrRestrictedSites(t *testing.T) {
	for _, caller := range []int{9, 200} {
		t.Run(map[int]string{9: "admin", 200: "supplier"}[caller], func(t *testing.T) {
			r, db := uploadAPIRouter(t, caller)
			if err := db.AutoMigrate(&models.Template{}, &models.TypeModels{}); err != nil {
				t.Fatal(err)
			}
			sites := []models.Pool{
				{Name: "legacy-unconfirmed", BaseUrl: "https://legacy.example", AcceptNew: true},
				{Name: "disabled", BaseUrl: "https://disabled.example", IntakeConfigured: true},
				{Name: "rejected-category", BaseUrl: "https://rejected.example", IntakeConfigured: true, AcceptNew: true, AcceptedCategories: []string{}},
			}
			if err := db.Create(&sites).Error; err != nil {
				t.Fatal(err)
			}
			for _, site := range sites {
				tpl := models.Template{Name: site.Name, PoolId: int64(site.Id), ChannelType: 1,
					Models: "current,additional,disabled-model", Enabled: true, BaseUrl: "https://private-baseline.example", ProxySealed: []byte("not-a-plaintext-proxy")}
				if err := db.Create(&tpl).Error; err != nil {
					t.Fatal(err)
				}
			}
			if err := db.Create(&models.Template{Name: "disabled-template", PoolId: int64(sites[0].Id), ChannelType: 1, Models: "hidden"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&models.TypeModels{ChannelType: 1, Models: "current,additional,disabled-model", Disabled: "disabled-model"}).Error; err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{"/channel-types", "/channel-types?purpose=upload"} {
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				var res struct {
					Code int
					Data []map[string]any
				}
				if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != http.StatusOK {
					t.Fatalf("catalogue: %s", w.Body.String())
				}
				if strings.Contains(path, "purpose=upload") {
					if len(res.Data) != 0 {
						t.Fatalf("legacy editing access enabled uploads: %s", w.Body.String())
					}
					continue
				}
				if len(res.Data) != 1 || res.Data[0]["pool_id"] != float64(sites[0].Id) || res.Data[0]["models"] != "current,additional" {
					t.Fatalf("legacy edit scope or enabled models changed: %s", w.Body.String())
				}
				if caller == 200 {
					if _, present := res.Data[0]["base_url"]; present {
						t.Fatal("supplier saw the private baseline address")
					}
					if _, present := res.Data[0]["proxy"]; present {
						t.Fatal("supplier saw the private proxy")
					}
				} else if res.Data[0]["base_url"] != "https://private-baseline.example" {
					t.Fatal("admin lost the prior baseline field")
				}
			}
		})
	}
}
