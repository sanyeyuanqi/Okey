package apis

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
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

func TestCategoryModelMappingsAPIInheritsReadEditScopeAndSupplierBoundary(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.CategoryModelMappings{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}); err != nil {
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
	const tenant = "category-model-mappings-api-test"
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
	group := r.Group("/api/v1/nasub/category-model-mappings").Use(nasubmw.SupplierGuard()).Use(nasubmw.Audit())
	group.GET("", CategoryModelMappings{}.List)
	group.PUT("/:category_code", CategoryModelMappings{}.Save)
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
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("no response envelope: %v / %s", err, w.Body.String())
		}
		return res.Code, res.Data
	}
	const path = "/api/v1/nasub/category-model-mappings"
	input := map[string]any{"mappings": []map[string]string{{"model": "public-model", "upstreamModel": "publishers/vendor/model@version"}}, "categoryCode": "vercel_claude"}
	if code, data := call("GET", path, nil); code != 200 {
		t.Fatalf("existing model read grant did not inherit list: %d / %s", code, data)
	} else {
		var list []dto.CategoryModelMappingsView
		if err := json.Unmarshal(data, &list); err != nil || len(list) != len(models.ConfigurableModelCategories()) {
			t.Fatalf("GET did not expose all categories using generic mappings: %+v / %v", list, err)
		}
	}
	if code, _ := call("PUT", path+"/vertexai_claude", input); code != 403 {
		t.Fatalf("reader changed upstream mapping defaults: %d", code)
	}
	role = "narrow"
	if code, _ := call("PUT", path+"/vertexai_claude", input); code != 403 {
		t.Fatalf("an exact numeric type grant authorized generic category configuration: %d", code)
	}
	role = "editor"
	for _, code := range []string{"aws_bedrock", "awsb"} {
		status, data := call("PUT", path+"/"+code, input)
		var saved dto.CategoryModelMappingsView
		if status != 200 || json.Unmarshal(data, &saved) != nil || saved.CategoryCode != "aws_bedrock" || len(saved.Mappings) != 1 {
			t.Fatalf("Bedrock category mapping not saved under its canonical code: %d / %s", status, data)
		}
	}
	code, data := call("PUT", path+"/vertexai_claude", input)
	var saved dto.CategoryModelMappingsView
	if code != 200 || json.Unmarshal(data, &saved) != nil || saved.CategoryCode != "google_vt_claude" || len(saved.Mappings) != 1 || saved.Mappings[0].Model != "public-model" {
		t.Fatalf("pattern edit grant failed or body redirected URI target: %d / %s", code, data)
	}
	var successAudit int64
	if err := db.Model(&models.AuditLog{}).Where("action = ? AND success = ?", "category_model_mapping.save", true).Count(&successAudit).Error; err != nil || successAudit != 3 {
		t.Fatalf("mapping save success audit was absent or duplicated: %d / %v", successAudit, err)
	}
	for _, input := range []any{map[string]any{}, map[string]any{"mappings": nil}} {
		if code, _ := call("PUT", path+"/google_vt_claude", input); code != 400 {
			t.Fatalf("missing/null mapping array cleared configuration: %d", code)
		}
	}
	if code, _ := call("PUT", path+"/openrouter_gpt", input); code != 400 {
		t.Fatalf("retired category was accepted: %d", code)
	}
	if code, data := call("PUT", path+"/google_vt_claude", map[string]any{"mappings": []any{}}); code != 200 || json.Unmarshal(data, &saved) != nil || saved.Mappings == nil || len(saved.Mappings) != 0 {
		t.Fatalf("explicit [] did not clear the category: %d / %s", code, data)
	}
	actor, role = 200, "admin"
	for _, method := range []string{"GET", "PUT"} {
		target := path
		if method == "PUT" {
			target += "/openai_gpt"
		}
		if code, _ := call(method, target, input); code != 403 {
			t.Fatalf("supplier profile bypassed administrative boundary: %s %d", method, code)
		}
	}
}
