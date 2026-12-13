package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
)

func TestConfigurationRoutesRequireLogin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	auth, err := jwt.New(&jwt.GinJWTMiddleware{
		Key: []byte("region-settings-router-test-key"),
		Unauthorized: func(c *gin.Context, code int, message string) {
			c.AbortWithStatus(http.StatusUnauthorized)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	checkRoleRouter(r, auth)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/nasub/aws-regions"},
		{http.MethodPut, "/api/v1/nasub/aws-regions"},
		{http.MethodGet, "/api/v1/nasub/aws-model-redirects"},
		{http.MethodPut, "/api/v1/nasub/aws-model-redirects"},
		{http.MethodGet, "/api/v1/nasub/base-url-allowlist"},
		{http.MethodPut, "/api/v1/nasub/base-url-allowlist/aws_bedrock"},
		{http.MethodGet, "/api/v1/nasub/pools/1/push-rules/history"},
		{http.MethodGet, "/api/v1/nasub/pools/1/upstream-groups"},
		{http.MethodGet, "/api/v1/nasub/channels/lost-sync"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a login: got %d, want 401", route.method, route.path, w.Code)
		}
	}
}

// TestPathShapesRegister checks that the route shapes the module registers do
// not conflict in gin's tree: a static segment next to a parameter at the
// same level (a fixed path beside an ID) panics at registration on older
// routers, and nothing else would say so until the process started.
func TestPathShapesRegister(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	shapes := []struct{ method, path string }{
		// pools（后台）
		{"GET", "/api/v1/nasub/pools"}, {"GET", "/api/v1/nasub/pools/:id"},
		{"POST", "/api/v1/nasub/pools"}, {"PUT", "/api/v1/nasub/pools/:id"},
		{"DELETE", "/api/v1/nasub/pools/:id"},
		{"GET", "/api/v1/nasub/pools/:id/sync"}, {"PUT", "/api/v1/nasub/pools/:id/sync"},
		{"POST", "/api/v1/nasub/pools/:id/sync/reset"},
		{"GET", "/api/v1/nasub/pools/:id/conflicts"}, {"POST", "/api/v1/nasub/pools/:id/conflicts/resolve"},
		// channels（共享）
		{"GET", "/api/v1/nasub/channels"}, {"POST", "/api/v1/nasub/channels"},
		{"GET", "/api/v1/nasub/channels/:id"},
		{"POST", "/api/v1/nasub/channels/:id/test"}, {"POST", "/api/v1/nasub/channels/:id/status"},
		{"DELETE", "/api/v1/nasub/channels/:id"},
		{"POST", "/api/v1/nasub/channels/:id/restore"},
		{"POST", "/api/v1/nasub/channels/:id/placements/:pool_id/retry"},
		{"DELETE", "/api/v1/nasub/channels/:id/placements/:pool_id"},
		{"GET", "/api/v1/nasub/channel-types"}, {"GET", "/api/v1/nasub/pool-names"},
		{"GET", "/api/v1/nasub/type-models"}, {"PUT", "/api/v1/nasub/type-models/:channel_type"},
		{"GET", "/api/v1/nasub/category-model-mappings"}, {"PUT", "/api/v1/nasub/category-model-mappings/:category_code"},
		{"PUT", "/api/v1/nasub/model-platforms/:id/status"},
		{"GET", "/api/v1/nasub/ping"},
	}
	for _, s := range shapes {
		r.Handle(s.method, s.path, func(c *gin.Context) {})
	}
}

func TestRetiredUploadAndBillingRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	auth, err := jwt.New(&jwt.GinJWTMiddleware{Key: []byte("router-test")})
	if err != nil {
		t.Fatal(err)
	}
	checkRoleRouter(r, auth)
	for _, path := range []string{"/channel-groups", "/channel-anomalies", "/rate-applies", "/portal/rate-applies", "/request-logs", "/portal/request-logs", "/users/1/rates", "/settlements/all"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/nasub"+path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", path, w.Code)
		}
	}
}

func TestRemovedInstanceManagementRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	auth, err := jwt.New(&jwt.GinJWTMiddleware{Key: []byte("router-test")})
	if err != nil {
		t.Fatal(err)
	}
	noCheckRoleRouter(engine)
	checkRoleRouter(engine, auth)
	for _, route := range []struct{ method, path string }{
		{"POST", "/pools/test"}, {"GET", "/pool-dialects"}, {"GET", "/pools/1/groups"},
		{"GET", "/templates"}, {"POST", "/templates"}, {"GET", "/templates/1"},
		{"PUT", "/templates/1"}, {"PUT", "/templates/1/status"},
	} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(route.method, "/api/v1/nasub"+route.path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s %s: got %d, want 404", route.method, route.path, w.Code)
		}
	}
}
