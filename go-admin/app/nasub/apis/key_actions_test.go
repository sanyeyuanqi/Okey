package apis

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
)

func TestManagedKeyActionsRequireFullDataSuperAdmin(t *testing.T) {
	db := adminSubAPIDB(t)
	for _, action := range []struct {
		name, method string
		handler      func(Channels, *gin.Context)
	}{
		{"delete", http.MethodDelete, Channels.DeleteManagedKey},
		{"redirect", http.MethodPost, Channels.ResetManagedRedirects},
	} {
		for _, tt := range []struct {
			name, role, scope, id string
			user                  float64
			code                  int
		}{
			{"scoped admin", "admin", "5", "100", 9, http.StatusForbidden},
			{"staff", "ops", "1", "100", 9, http.StatusForbidden},
			{"supplier with admin claim", "admin", "1", "100", 200, http.StatusForbidden},
			{"invalid id", "admin", "1", "0", 9, http.StatusBadRequest},
		} {
			t.Run(action.name+"/"+tt.name, func(t *testing.T) {
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(action.method, "/", nil)
				c.Set("db", db)
				c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
				c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": tt.user, "rolekey": tt.role, "datascope": tt.scope})
				c.Params = gin.Params{{Key: "id", Value: tt.id}}
				action.handler(Channels{}, c)
				var result struct{ Code int }
				if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != tt.code {
					t.Fatalf("want status %d: %s (%v)", tt.code, w.Body.String(), err)
				}
			})
		}
	}
}
