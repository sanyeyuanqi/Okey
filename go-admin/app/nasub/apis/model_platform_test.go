package apis

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/casbin/casbin/v3"
	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestModelPlatformAPIInheritsModelReadEditSplitWithoutBroadeningNarrowGrants(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}, &models.ModelPlatformCatalogLock{},
		&models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.CategoryModels{}, &models.CategoryModelMappings{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ModelPlatformCatalogLock{ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	m, err := casbinmodel.NewModelFromString(`[request_definition]
r = sub, obj, act
[policy_definition]
p = sub, obj, act
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = r.sub == p.sub && keyMatch2(r.obj, p.obj) && r.act == p.act`)
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, policy := range [][]string{
		{"reader", "/api/v1/nasub/type-models", "GET"},
		{"editor", "/api/v1/nasub/type-models", "GET"},
		{"editor", "/api/v1/nasub/type-models/:channel_type", "PUT"},
		{"narrow", "/api/v1/nasub/type-models/1", "PUT"},
	} {
		if _, err := enforcer.AddPolicy(policy); err != nil {
			t.Fatal(err)
		}
	}
	const tenant = "model-platform-api-test"
	previous := sdk.Runtime.GetCasbinByTenant(tenant)
	sdk.Runtime.SetCasbinByTenant(tenant, enforcer)
	t.Cleanup(func() { sdk.Runtime.SetCasbinByTenant(tenant, previous) })
	role, actor := "reader", 9
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(actor), "rolekey": role, "nice": "operator"})
		c.Next()
	})
	group := r.Group("/api/v1/nasub/model-platforms").Use(nasubmw.SupplierGuard())
	group.GET("", ModelPlatforms{}.List)
	group.POST("", ModelPlatforms{}.Save)
	group.PUT("/:id", ModelPlatforms{}.Save)
	group.PUT("/:id/status", ModelPlatforms{}.Status)
	group.DELETE("/:id", ModelPlatforms{}.Delete)
	group.POST("/:id/categories", ModelPlatforms{}.CreateCategory)
	group.DELETE("/:id/categories/:code", ModelPlatforms{}.RemoveCategory)
	categoryGroup := r.Group("/api/v1/nasub/model-categories").Use(nasubmw.SupplierGuard())
	categoryGroup.PATCH("/:code", ModelCategories{}.Update)
	lastMessage := ""
	call := func(method, path string, input any) (int, json.RawMessage) {
		t.Helper()
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "http://"+tenant+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		var res struct {
			Code int
			Data json.RawMessage
			Msg  string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("no response envelope: %v / %s", err, w.Body.String())
		}
		lastMessage = res.Msg
		return res.Code, res.Data
	}
	const path = "/api/v1/nasub/model-platforms"
	input := dto.ModelPlatformSaveReq{Name: "  Claude 演示平台  ", Code: "  CLAUDE_MAIN  ", CategoryCodes: []string{"anthropic", "azure_claude"}}
	if code, data := call("GET", path, nil); code != 200 || string(data) != "[]" {
		t.Fatalf("read grant did not inherit empty catalogue: %d / %s", code, data)
	}
	for _, req := range []struct{ method, path string }{{"POST", path}, {"PUT", path + "/1"}, {"PUT", path + "/1/status"}, {"DELETE", path + "/1"}} {
		if code, _ := call(req.method, req.path, input); code != 403 {
			t.Fatalf("read-only role changed platform metadata: %s = %d", req.method, code)
		}
	}
	role = "narrow"
	if code, _ := call("POST", path, input); code != 403 {
		t.Fatalf("exact /type-models/1 grant authorized general platform writes: %d", code)
	}
	if code, _ := call("PUT", path+"/1/status", map[string]bool{"enabled": false}); code != 403 {
		t.Fatalf("exact /type-models/1 grant authorized platform status mutation: %d", code)
	}
	for _, blocked := range []string{"narrow", "reader"} {
		role = blocked
		if code, _ := call("PATCH", "/api/v1/nasub/model-categories/azure_claude", map[string]string{"name": "Forbidden"}); code != 403 {
			t.Fatalf("%s edited a shared category: %d", role, code)
		}
		if code, _ := call("POST", path+"/1/categories", dto.ModelPlatformCategoryCreateReq{Name: "Custom", Code: "custom"}); code != 403 {
			t.Fatalf("%s created platform category: %d", role, code)
		}
		if code, _ := call("DELETE", path+"/1/categories/anthropic_claude", nil); code != 403 {
			t.Fatalf("%s removed platform category: %d", role, code)
		}
	}
	role = "editor"
	if code, _ := call("PATCH", "/api/v1/nasub/model-categories/azure_claude", map[string]string{"name": "Azure 分组"}); code != 200 {
		t.Fatalf("pattern edit grant did not inherit category editing: %d / %s", code, lastMessage)
	}
	code, data := call("POST", path, input)
	var saved dto.ModelPlatformView
	if code != 200 || json.Unmarshal(data, &saved) != nil || saved.ID <= 0 || saved.Name != "Claude 演示平台" || saved.Code != "claude_main" || !saved.Enabled || len(saved.CategoryCodes) != 2 || saved.CategoryCodes[0] != "anthropic_claude" {
		t.Fatalf("pattern edit grant did not inherit create: %d / %s", code, data)
	}
	custom := dto.ModelPlatformCategoryCreateReq{Name: "Custom", Code: "custom"}
	if code, _ := call("POST", path+"/1/categories", custom); code != 200 {
		t.Fatalf("pattern edit grant did not inherit category creation: %d", code)
	}
	if code, _ := call("DELETE", path+"/1/categories/custom", nil); code != 200 {
		t.Fatalf("pattern edit grant did not inherit category removal: %d", code)
	}
	for _, invalid := range []any{map[string]any{}, map[string]any{"enabled": nil}, map[string]any{"enabled": "false"}} {
		if code, _ := call("PUT", path+"/1/status", invalid); code != 400 {
			t.Fatalf("missing or non-boolean enabled status was accepted: %d", code)
		}
	}
	if code, data := call("PUT", path+"/1/status", map[string]any{"enabled": false, "name": "Stale form name", "code": "stale", "categoryCodes": []string{}}); code != 200 || json.Unmarshal(data, &saved) != nil || saved.Enabled || saved.Name != "Claude 演示平台" || saved.Code != "claude_main" || len(saved.CategoryCodes) != 2 {
		t.Fatalf("status mutation overwrote platform metadata or ignored false: %d / %s", code, data)
	}
	if code, _ := call("POST", path, dto.ModelPlatformSaveReq{Name: "Another", CategoryCodes: []string{"azure_claude"}}); code != 200 {
		t.Fatalf("could not create a second platform with a shared category: %d / %s", code, lastMessage)
	}
	if code, _ := call("POST", path, dto.ModelPlatformSaveReq{Name: "Duplicate code", Code: "CLAUDE_MAIN"}); code != 400 || !strings.Contains(lastMessage, "claude_main") {
		t.Fatalf("duplicate code did not return a clear validation error: %d / %s", code, lastMessage)
	}
	if code, data := call("PUT", path+"/1", dto.ModelPlatformSaveReq{Name: "Renamed", CategoryCodes: []string{}}); code != 200 || json.Unmarshal(data, &saved) != nil || saved.Code != "claude_main" || saved.Enabled {
		t.Fatalf("legacy editor update changed the platform code: %d / %s", code, data)
	}
	if code, data := call("PUT", path+"/1", dto.ModelPlatformSaveReq{Name: "Renamed", Code: " CLAUDE_NEXT ", CategoryCodes: []string{}}); code != 200 || json.Unmarshal(data, &saved) != nil || saved.Code != "claude_next" {
		t.Fatalf("editor could not explicitly change the platform code: %d / %s", code, data)
	}
	if code, _ := call("DELETE", path+"/1", nil); code != 200 {
		t.Fatalf("editor delete failed: %d", code)
	}
	actor, role = 200, "admin"
	if code, _ := call("PATCH", "/api/v1/nasub/model-categories/azure_claude", map[string]string{"name": "Forbidden"}); code != 403 {
		t.Fatalf("supplier profile bypassed category edit boundary: %d", code)
	}
	if code, _ := call("PUT", path+"/1/status", map[string]bool{"enabled": false}); code != 403 {
		t.Fatalf("supplier profile bypassed status boundary with forged admin role: %d", code)
	}
	if code, _ := call("POST", path, input); code != 403 {
		t.Fatalf("supplier profile bypassed hard boundary with forged admin role: %d", code)
	}
	if code, _ := call("POST", path+"/1/categories", custom); code != 403 {
		t.Fatalf("supplier profile bypassed category creation boundary: %d", code)
	}
	if code, _ := call("DELETE", path+"/1/categories/custom", nil); code != 403 {
		t.Fatalf("supplier profile bypassed category removal boundary: %d", code)
	}
}
