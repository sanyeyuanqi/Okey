package router

import (
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
)

func TestAdministratorListHasDedicatedReadOnlyRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerSysUserRouter(r.Group("/api/v1"), &jwt.GinJWTMiddleware{})
	found := false
	for _, route := range r.Routes() {
		if route.Path != "/api/v1/sys-user/administrators" {
			continue
		}
		if route.Method != "GET" {
			t.Fatalf("administrator list exposed a mutation: %s", route.Method)
		}
		found = true
	}
	if !found {
		t.Fatal("missing dedicated administrator list route")
	}
}
