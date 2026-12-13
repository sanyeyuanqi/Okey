package middleware

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
)

// testAuditDSNRun 让每次开库（含 -count=N 的重跑）都拿一份全新的共享内存
// 库：名字固定时第二遍会撞上第一遍写入的审计行。
var testAuditDSNRun atomic.Int64

func testAuditDSN(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("file:%s-%d?mode=memory&cache=shared", t.Name(), testAuditDSNRun.Add(1))
}

// newAuditTestEnv 建一台挂了 Audit() 的 gin 引擎 + 一个 sqlite 内存库：
// sdk.Runtime 的 "*" 租户槽指到它，middleware 里 runtime.Orm() 就落在测试库。
func newAuditTestEnv(t *testing.T) (*gin.Engine, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(testAuditDSN(t)), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	sdk.Runtime.SetDbByTenant("*", db)

	r := gin.New()
	// 身份中间件：模拟 JWT 之后的状态（claims 键与框架一致：identity/nice）
	r.Use(func(c *gin.Context) {
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(7), "nice": "tester", "rolekey": "admin"})
		c.Next()
	})
	write := func(c *gin.Context) {
		Audit()(c)
		c.JSON(http.StatusOK, gin.H{"code": 200})
	}
	r.POST("/api/v1/nasub/channels", write)
	r.POST("/api/v1/nasub/channels/:id/test", write)
	r.POST("/api/v1/nasub/supplier-groups", write)
	r.GET("/api/v1/nasub/channels", write)
	r.POST("/api/v1/nasub/other", write)
	return r, db
}

func TestAuditMiddleware(t *testing.T) {
	r, db := newAuditTestEnv(t)
	do := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest(method, path, nil)
		r.ServeHTTP(w, req)
		return w
	}
	count := func(t *testing.T) int {
		t.Helper()
		var n int64
		if err := db.Model(&models.AuditLog{}).Count(&n).Error; err != nil {
			t.Fatalf("count: %v", err)
		}
		return int(n)
	}

	if w := do("GET", "/api/v1/nasub/channels"); w.Code != 200 {
		t.Fatalf("GET status = %d", w.Code)
	}
	if n := count(t); n != 0 {
		t.Fatalf("GET recorded %d rows, want 0 (只记写操作)", n)
	}

	// 未埋点路由（supplier_group.create）与完全未映射的新写路由都要有行
	do("POST", "/api/v1/nasub/supplier-groups")
	do("POST", "/api/v1/nasub/other?x=1")
	if n := count(t); n != 2 {
		t.Fatalf("uncovered writes recorded %d rows, want 2", n)
	}

	rows := []models.AuditLog{}
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("find: %v", err)
	}
	if rows[0].ActorId != 7 || rows[0].ActorName != "tester" {
		t.Errorf("actor = %d/%q, want 7/tester", rows[0].ActorId, rows[0].ActorName)
	}
	if rows[0].Action != "supplier_group.create" || rows[0].TargetType != "supplier_group" {
		t.Errorf("supplier_group.create row = %s/%s, want supplier_group.create/supplier_group", rows[0].Action, rows[0].TargetType)
	}
	if rows[1].Action != "http.post" {
		t.Errorf("unmapped action = %s, want http.post (降级)", rows[1].Action)
	}
	var d map[string]any
	if err := json.Unmarshal(rows[1].Detail, &d); err != nil {
		t.Fatalf("detail json: %v", err)
	}
	if d["http_route"] != "/api/v1/nasub/other" || d["query"] != "x=1" {
		t.Errorf("detail route/query = %v/%v", d["http_route"], d["query"])
	}
	if ok, _ := d["http_status"].(float64); ok != 200 {
		t.Errorf("detail http_status = %v, want 200", d["http_status"])
	}
	if d["role"] != "admin" || d["http_method"] != http.MethodPost {
		t.Errorf("fallback request metadata = %v", d)
	}
}

func TestAuditServiceRequestInfo(t *testing.T) {
	r, db := newAuditTestEnv(t)
	const route = "/api/v1/nasub/channels/:id/key"
	detail := audit.Detail{"changed": true}
	r.PUT(route, Audit(), func(c *gin.Context) {
		// 系统事件可能沿用请求上下文，不能继承操作人的元数据。
		for _, record := range []audit.Record{
			{ActorID: 7, ActorName: "tester", Action: "channel.edit", Detail: detail, Success: true},
			{ActorName: "system", Action: "worker.sync", Detail: detail, Success: true},
		} {
			if err := audit.Write(c.Request.Context(), db, record); err != nil {
				t.Fatal(err)
			}
		}
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/nasub/channels/17/key", nil)
	req.RemoteAddr = "192.0.2.16:1234"
	r.ServeHTTP(httptest.NewRecorder(), req)
	if len(detail) != 1 {
		t.Fatalf("service input map was mutated: %v", detail)
	}
	var rows []models.AuditLog
	if err := db.Order("id").Find(&rows).Error; err != nil || len(rows) != 2 {
		t.Fatalf("expected only the two service records, got %d, %v", len(rows), err)
	}
	var d audit.Detail
	if err := json.Unmarshal(rows[0].Detail, &d); err != nil {
		t.Fatal(err)
	}
	if d["http_route"] != route || d["http_method"] != http.MethodPut || d["role"] != "admin" || d["ip"] != "192.0.2.16" || d["changed"] != true {
		t.Errorf("service request metadata = %v", d)
	}
	if d["http_status"] != float64(http.StatusOK) {
		t.Error("service record missing final response status")
	}
	var system audit.Detail
	if err := json.Unmarshal(rows[1].Detail, &system); err != nil || len(system) != 1 || system["changed"] != true {
		t.Errorf("system record should contain only its own detail: %v, %v", system, err)
	}
}

func TestAuditGuardRefusalMetadata(t *testing.T) {
	r, db := newAuditTestEnv(t)
	const route = "/api/v1/nasub/users/:id"
	r.PUT(route, func(c *gin.Context) { c.Set(supplierKey, true) }, SupplierGuard(), Audit(), func(c *gin.Context) {
		t.Fatal("guard should have denied the request")
	})
	req := httptest.NewRequest(http.MethodPut, "/api/v1/nasub/users/17", nil)
	req.RemoteAddr = "192.0.2.17:1234"
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var row models.AuditLog
	if err := db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	var d audit.Detail
	if err := json.Unmarshal(row.Detail, &d); err != nil {
		t.Fatal(err)
	}
	if row.Success || w.Code != http.StatusOK || d["http_status"] != float64(w.Code) || d["business_status"] != float64(http.StatusForbidden) {
		t.Errorf("guard should return business 403 over HTTP 200: %v", d)
	}
	if d["http_route"] != route || d["http_method"] != http.MethodPut || d["role"] != "admin" || d["ip"] != "192.0.2.17" {
		t.Errorf("guard request metadata = %v", d)
	}
}

// 目标 id 从映射表声明的路径参数取；业务失败（response 助手写入的
// "status" 非 200）记成功=false。
func TestAuditMiddlewareTargetIDAndFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(testAuditDSN(t)), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	sdk.Runtime.SetDbByTenant("*", db)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(7), "nice": "tester"})
		c.Next()
	})
	r.POST("/api/v1/nasub/supplier-groups", func(c *gin.Context) {
		// response.Error 先把业务码写进 "status"，Audit 的后置阶段才读得到
		// （真链路里 handler 在 c.Next() 内跑，顺序天然如此）
		c.Set("status", 500)
		Audit()(c)
		c.JSON(http.StatusOK, gin.H{"code": 500, "msg": "boom"})
	})
	w := httptest.NewRecorder()
	req, _ := http.NewRequest("POST", "/api/v1/nasub/supplier-groups", nil)
	r.ServeHTTP(w, req)

	var row models.AuditLog
	if err := db.First(&row).Error; err != nil {
		t.Fatalf("audit row missing: %v", err)
	}
	if row.Success {
		t.Error("business 500 recorded as success, want false")
	}
}

// covered 路由（服务层已埋点）的失败由中间件补记：服务层只在成功时落笔，
// 连失败一并跳过的话，被拒的敏感写——改密钥被远端拒、越权 404、参数校验
// 不过——在审计表里查无此事。成功照旧只留服务层那一行。
func TestAuditMiddlewareRecordsCoveredFailures(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(testAuditDSN(t)), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	sdk.Runtime.SetDbByTenant("*", db)

	// 处理函数的业务结果由 refused 决定：response.Error 会把业务码留在
	// "status"，Audit 的后置阶段读它（真链路里 handler 在 c.Next() 内跑）
	refused := false
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(7), "nice": "tester"})
		c.Next()
	})
	handle := func(c *gin.Context) {
		if refused {
			c.Set("status", 500)
		}
		Audit()(c)
		c.JSON(http.StatusOK, gin.H{"code": 200})
	}
	r.POST("/api/v1/nasub/channels", handle)
	r.POST("/api/v1/nasub/channels/:id/test", handle)
	r.POST("/api/v1/nasub/channels/:id/test-direct", handle)
	r.PUT("/api/v1/nasub/channels/:id/key", handle)
	r.PUT("/api/v1/nasub/pools/:id", handle)

	do := func(method, path string) {
		w := httptest.NewRecorder()
		req, _ := http.NewRequest(method, path, nil)
		r.ServeHTTP(w, req)
	}
	count := func(t *testing.T) int64 {
		t.Helper()
		var n int64
		if err := db.Model(&models.AuditLog{}).Count(&n).Error; err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}

	// 服务层未实际落笔时，即使路由已映射也必须补记。
	do("POST", "/api/v1/nasub/channels")
	do("POST", "/api/v1/nasub/channels/9/test")
	do("PUT", "/api/v1/nasub/channels/9/key")
	do("POST", "/api/v1/nasub/channels/9/test-direct")
	if n := count(t); n != 4 {
		t.Fatalf("successful writes without domain events left %d rows, want 4", n)
	}

	// 被拒绝的操作各补一行，动作名与目标 id 取自映射表。
	refused = true
	do("POST", "/api/v1/nasub/channels/77/test")
	do("POST", "/api/v1/nasub/channels/77/test-direct")
	do("PUT", "/api/v1/nasub/channels/8/key")
	do("PUT", "/api/v1/nasub/pools/4")

	var rows []models.AuditLog
	if err := db.Where("success = ?", false).Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("find: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("%d rows for four refused covered writes, want 4", len(rows))
	}
	for i, want := range []struct{ action, target, id string }{
		{"channel.test", "channel", "77"},
		{"channel.test_direct", "channel", "77"},
		{"channel.edit", "channel", "8"},
		{"pool.update", "pool", "4"},
	} {
		if rows[i].Success {
			t.Errorf("%s: a refused write recorded as success", want.action)
		}
		if rows[i].Action != want.action || rows[i].TargetType != want.target || rows[i].TargetId != want.id {
			t.Errorf("row %d = %s/%s/%q, want %s/%s/%q", i, rows[i].Action, rows[i].TargetType, rows[i].TargetId,
				want.action, want.target, want.id)
		}
	}
	var d map[string]any
	if err := json.Unmarshal(rows[0].Detail, &d); err != nil {
		t.Fatalf("detail json: %v", err)
	}
	status, _ := d["http_status"].(float64)
	if d["http_route"] != "/api/v1/nasub/channels/:id/test" || status != 200 {
		t.Errorf("detail = %v; want the route and the HTTP status alongside", d)
	}
}
