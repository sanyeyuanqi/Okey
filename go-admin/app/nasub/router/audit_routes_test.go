package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	"github.com/go-admin-team/go-admin-core/v2/sdk/runtime"
	"gorm.io/gorm"

	admin "go-admin/app/admin/router"
	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/programapi"
	other "go-admin/app/other/router"
	common "go-admin/common/middleware"
)

// 用真实注册表枚举写入口，在业务处理前统一拒绝，验证没有服务层埋点时
// 仍能按路由识别操作。这里只注册路由，不启动后台任务或连接上游。
func TestRegisteredWritesHaveAuditActions(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}

	previous := sdk.Runtime
	t.Cleanup(func() { sdk.Runtime = previous })
	sdk.Runtime = runtime.NewConfig()
	sdk.Runtime.SetDbByTenant("*", db)
	t.Setenv(common.JwtSecretEnv, "test-key-for-registered-route-audit-only")
	r := gin.New()
	sdk.Runtime.SetEngine(r)
	r.Use(nasubmw.Audit(), func(c *gin.Context) { c.AbortWithStatus(http.StatusForbidden) })
	common.InitMiddleware(r)
	admin.InitRouter()
	other.InitRouter()
	programapi.Register(r)
	noCheckRoleRouter(r)
	checkRoleRouter(r, common.GetAuthMiddleware())

	expected := map[string]string{
		"POST /api/v1/login":                                    "user.login",
		"POST /api/v1/public/uploadFile":                        "file.upload",
		"GET /api/channel/test/:id":                             "channel.test",
		"POST /api/v1/nasub/channels/resync":                    "channel.resync",
		"POST /api/v1/nasub/channels/:id/adopt-remote":          "channel.adopt_remote",
		"POST /api/v1/nasub/channels/:id/reassert":              "channel.reassert",
		"POST /api/v1/nasub/supplies/:id/status":                "supply.status",
		"POST /api/v1/nasub/key-management/amount-sync":         "amount_sync.start",
		"POST /api/v1/nasub/key-management/:id/settlement-note": "channel.settlement_note",
		"POST /api/v1/nasub/portal/subs":                        "user.create_sub_supplier",
		"PUT /api/v1/nasub/portal/subs/:id":                     "user.update_sub_supplier",
	}
	params := regexp.MustCompile(`:[^/]+`)
	var writes []string
	for _, route := range r.Routes() {
		switch route.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		case http.MethodGet:
			if route.Path != "/api/channel/test/:id" {
				continue
			}
		default:
			continue
		}
		key := route.Method + " " + route.Path
		writes = append(writes, key)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(route.Method, params.ReplaceAllString(route.Path, "17"), nil))
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s: unexpected HTTP status %d", key, w.Code)
		}
	}

	var rows []models.AuditLog
	if err := db.Order("id").Find(&rows).Error; err != nil || len(rows) != len(writes) {
		t.Fatalf("got %d events for %d writes, err=%v", len(rows), len(writes), err)
	}
	for i, row := range rows {
		var detail struct {
			Method string `json:"http_method"`
			Route  string `json:"http_route"`
		}
		if err := json.Unmarshal(row.Detail, &detail); err != nil {
			t.Fatal(err)
		}
		key := writes[i]
		if detail.Method+" "+detail.Route != key || row.Success || row.Action == "" || strings.HasPrefix(row.Action, "http.") {
			t.Errorf("%s: unexpected refusal event %+v", key, row)
		}
		if want, ok := expected[key]; ok && row.Action != want {
			t.Errorf("%s: action %q, want %q", key, row.Action, want)
		}
		delete(expected, key)
	}
	if len(expected) > 0 {
		t.Errorf("missing route registrations: %v", expected)
	}
}
