package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSupplierCredentialsNeverReachOperationLogBody(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range []string{
		"/api/v1/nasub/users", "/api/v1/nasub/users/42", "/api/v1/nasub/users?source=create",
		"/api/v1/nasub/portal/subs", "/api/v1/nasub/portal/subs/42",
		"/api/v1/nasub/admin/sub-accounts", "/api/v1/nasub/admin/sub-accounts/42",
	} {
		for _, method := range []string{http.MethodPost, http.MethodPut} {
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			const raw = `{"username":"supplier","password":"private-selected-secret","costPrice":0.8}`
			c.Request = httptest.NewRequest(method, path, strings.NewReader(raw))
			if !sensitiveBodyPath(path) {
				t.Fatalf("credential endpoint is not marked sensitive: %s", path)
			}
			if logged := readOperParam(c, nil); logged != "" {
				t.Fatal("credential endpoint body entered the operation log")
			}
			received, err := io.ReadAll(c.Request.Body)
			if err != nil || string(received) != raw {
				t.Fatalf("secret suppression consumed or changed handler body: %v", err)
			}
		}
	}
	if sensitiveBodyPath("/api/v1/nasub/supplier-groups") {
		t.Fatal("unrelated group actions lost their normal operation metadata")
	}
}
