package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/casbin/casbin/v3"
	"github.com/casbin/casbin/v3/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"go-admin/common/middleware/handler"
)

func TestAuditLoginIdentityRequiresSuccessfulAuthentication(t *testing.T) {
	demoMode(t, "dev", "")
	enabled := config.LoggerConfig.EnabledDB
	config.LoggerConfig.EnabledDB = false
	t.Cleanup(func() { config.LoggerConfig.EnabledDB = enabled })
	t.Setenv(JwtSecretEnv, slidingTestKey)
	mw, err := AuthInit()
	if err != nil {
		t.Fatal(err)
	}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&handler.SysUser{}, &handler.SysRole{}); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("valid"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	role := handler.SysRole{RoleKey: "operator"}
	if err := db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	account := handler.SysUser{Username: "audit-test", Password: string(hash), Status: "2", RoleId: role.RoleId}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}

	login := func(password string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		body := `{"username":"audit-test","password":"` + password + `","code":"0","uuid":"0"}`
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		mw.LoginHandler(c)
		return c
	}

	refused := login("invalid")
	if !refused.IsAborted() || refused.GetInt("status") != http.StatusBadRequest {
		t.Fatal("login refusal did not expose its business status")
	}
	for _, key := range []string{"audit.loginID", "audit.loginName", "audit.loginRole"} {
		if _, ok := refused.Get(key); ok {
			t.Errorf("failed login populated %s", key)
		}
	}
	c := login("valid")
	if c.IsAborted() || c.GetInt("audit.loginID") != account.UserId ||
		c.GetString("audit.loginName") != account.Username || c.GetString("audit.loginRole") != role.RoleKey {
		t.Fatal("successful login did not expose its authenticated identity")
	}
}

func TestAuditStatusMatchesBusinessError(t *testing.T) {
	demoMode(t, "demo", "")
	const host = "audit-status.test"
	m, err := model.NewModelFromString(`[request_definition]
r = sub, obj, act
[policy_definition]
p = sub, obj, act
[policy_effect]
e = some(where (p.eft == allow))
[matchers]
m = r.sub == p.sub && r.obj == p.obj && r.act == p.act`)
	if err != nil {
		t.Fatal(err)
	}
	enforcer, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		t.Fatal(err)
	}
	previous := sdk.Runtime.GetCasbinByTenant(host)
	sdk.Runtime.SetCasbinByTenant(host, enforcer)
	t.Cleanup(func() { sdk.Runtime.SetCasbinByTenant(host, previous) })

	for _, tc := range []struct {
		name   string
		handle gin.HandlerFunc
		want   int
	}{
		{"demo", DemoEvn(), 500},
		{"role", AuthCheckRole(), 403},
		{"expired", func(c *gin.Context) { handler.Unauthorized(c, 6401, "expired") }, 6401},
		{"custom", func(*gin.Context) { panic("CustomError#422#invalid") }, 422},
		{"panic", func(*gin.Context) { panic("unexpected") }, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			var status int
			r.Use(func(c *gin.Context) {
				c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
				c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"rolekey": "operator"})
				c.Next()
				status = c.GetInt("status")
			})
			r.POST("/write", CustomError, tc.handle)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "http://"+host+"/write", nil))
			var body struct{ Code int }
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if w.Code != http.StatusOK || status != tc.want || body.Code != tc.want {
				t.Errorf("HTTP %d, audit status %d, body code %d, want HTTP 200 with business status %d", w.Code, status, body.Code, tc.want)
			}
		})
	}
}
