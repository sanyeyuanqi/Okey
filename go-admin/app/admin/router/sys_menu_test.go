package router

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
)

func TestMenuRoutesKeepNavigationAndRoleSelectionOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	auth := &jwt.GinJWTMiddleware{}
	InitSysRouter(r, auth)
	InitExamplesRouter(r, auth)

	required := map[string]bool{
		"/api/v1/menurole":                   false,
		"/api/v1/roleMenuTreeselect/:roleId": false,
	}
	for _, route := range r.Routes() {
		base, _, _ := strings.Cut(strings.TrimPrefix(route.Path, "/api/v1/"), "/")
		if base == "menu" || base == "sys-api" {
			t.Errorf("obsolete management route registered: %s %s", route.Method, route.Path)
		}
		if _, ok := required[route.Path]; ok {
			if route.Method != "GET" {
				t.Errorf("unexpected menu operation: %s %s", route.Method, route.Path)
			} else {
				required[route.Path] = true
			}
		}
	}
	for path, found := range required {
		if !found {
			t.Errorf("missing GET %s", path)
		}
	}
}
