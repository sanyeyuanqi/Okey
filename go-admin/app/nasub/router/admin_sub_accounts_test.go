package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"testing"
)

func TestAdminSubAccountRoutesExposeOnlyListCreateAndEdit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	registerAdminSubAccountsRouter(r.Group("/api/v1"), &jwt.GinJWTMiddleware{})
	seen := make(map[string]bool)
	for _, route := range r.Routes() {
		seen[route.Method+" "+route.Path] = true
	}
	for _, want := range []string{"GET /api/v1/nasub/admin/sub-accounts", "POST /api/v1/nasub/admin/sub-accounts", "PUT /api/v1/nasub/admin/sub-accounts/:id"} {
		if !seen[want] {
			t.Fatalf("missing route %s", want)
		}
	}
	if len(seen) != 3 {
		t.Fatalf("unexpected lifecycle routes: %+v", seen)
	}
}
