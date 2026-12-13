package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/response"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
)

func TestWriteAuditSurvivesHandlerFailureAndReplay(t *testing.T) {
	_, db := newAuditTestEnv(t)
	r := gin.New()
	r.Use(Audit(), func(c *gin.Context) {
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(7), "nice": "tester", "rolekey": "admin"})
		c.Next()
	}, Audit())
	r.POST("/api/v1/nasub/channels", func(c *gin.Context) {
		c.Set(UploadTaskAccepted, int64(54))
		response.OK(c, nil, "ok")
	})
	r.PUT("/api/v1/nasub/pools/:id", func(c *gin.Context) {
		if c.Param("id") == "1" {
			panic(errors.New("private-error"))
		}
		if err := audit.Write(c.Request.Context(), db, audit.Record{
			ActorID: 7, ActorName: "tester", Action: "pool.update", Target: "pool", TargetID: "2", Success: true,
		}); err != nil {
			t.Fatal(err)
		}
		c.Set("status", http.StatusConflict)
		c.AbortWithStatusJSON(http.StatusOK, gin.H{"code": http.StatusConflict})
	})
	func() {
		defer func() {
			if recover() == nil {
				t.Error("audit middleware swallowed a panic")
			}
		}()
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("PUT", "/api/v1/nasub/pools/1", nil))
	}()
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("PUT", "/api/v1/nasub/pools/2", nil))
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/nasub/channels?async=1", nil))
	rows, n, err := audit.Page(db, audit.PageQuery{WritesOnly: true})
	if err != nil || n != 3 || len(rows) != 3 {
		t.Fatalf("write records: count=%d err=%v", n, err)
	}
	if rows[0].Action != "channel.upload_replay" || rows[0].TargetId != "54" || !rows[0].Success {
		t.Errorf("replay: %+v", rows[0])
	}
	if rows[1].Success || !strings.Contains(string(rows[1].Detail), `"business_status":409`) {
		t.Errorf("service logged success before handler failure: %+v", rows[1])
	}
	if rows[2].Success || rows[2].Action != "pool.update" || strings.Contains(string(rows[2].Detail), "private-error") ||
		!strings.Contains(string(rows[2].Detail), `"business_status":500`) || strings.Contains(string(rows[2].Detail), "http_status") {
		t.Errorf("uncaught exception: %+v", rows[2])
	}
}

func TestSystemWriteAudit(t *testing.T) {
	_, db := newAuditTestEnv(t)
	r := gin.New()
	r.Use(Audit())
	auth := func(c *gin.Context) {
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(7), "nice": "tester", "rolekey": "admin"})
		c.Next()
	}
	r.POST("/api/v1/login", func(c *gin.Context) {
		c.Set("audit.loginID", 7)
		c.Set("audit.loginName", "tester")
		c.Set("audit.loginRole", "admin")
		c.JSON(200, gin.H{"token": "private-result"})
	})
	r.PUT("/api/v1/role/:id", auth, func(c *gin.Context) { response.OK(c, nil, "ok") })
	r.DELETE("/api/v1/sys-user", auth, func(c *gin.Context) {
		c.Set("status", 403)
		c.AbortWithStatusJSON(200, gin.H{"code": 403})
	})
	r.PATCH("/api/v1/other", auth, func(c *gin.Context) { c.Status(204) })
	r.POST("/api/v1/no-auth", func(c *gin.Context) { c.AbortWithStatus(401) })
	r.GET("/api/v1/role", auth, func(c *gin.Context) { c.Status(200) })
	r.GET("/api/channel/test/:id", func(c *gin.Context) {
		c.Request = c.Request.WithContext(audit.WithRequestInfo(c.Request.Context(), audit.RequestInfo{
			ActorID: 9, ActorName: "owner", Role: "supplier", IP: c.ClientIP(), Method: c.Request.Method, Route: c.FullPath(),
		}))
		c.Status(404)
	})
	var queued context.Context
	nasub := r.Group("/api/v1/nasub", auth, Audit())
	nasub.POST("/channels", func(c *gin.Context) {
		if c.Query("upload_task") != "" {
			c.Set(UploadTaskRead, true)
		} else {
			if err := audit.Write(c.Request.Context(), db, audit.Record{
				ActorID: 7, ActorName: "tester", Action: "channel.upload_submit", Target: "upload_job", TargetID: "15",
				Success: true, Detail: audit.Detail{"job_id": 15},
			}); err != nil {
				t.Fatal(err)
			}
			c.Set(UploadTaskAccepted, int64(15))
			queued = audit.AcceptedJobContext(c.Request.Context(), http.StatusOK)
		}
		response.OK(c, nil, "ok")
	})
	nasub.POST("/channels/resync", func(c *gin.Context) {
		if err := audit.Write(c.Request.Context(), db, audit.Record{
			ActorID: 7, ActorName: "tester", Action: "channel.resync", Success: true, Detail: audit.Detail{"job_id": 19},
		}); err != nil {
			t.Fatal(err)
		}
		response.OK(c, nil, "ok")
	})
	nasub.DELETE("/pools/:id", func(c *gin.Context) {
		_ = db.Transaction(func(tx *gorm.DB) error {
			if err := audit.Write(c.Request.Context(), tx, audit.Record{
				ActorID: 7, ActorName: "tester", Action: "pool.delete", Success: true,
			}); err != nil {
				t.Fatal(err)
			}
			return errors.New("rollback")
		})
		c.Set("status", 500)
		c.AbortWithStatus(200)
	})
	for _, path := range []string{
		"POST /api/v1/login", "PUT /api/v1/role/55", "DELETE /api/v1/sys-user", "PATCH /api/v1/other",
		"POST /api/v1/no-auth", "GET /api/v1/role", "GET /api/channel/test/22",
		"POST /api/v1/nasub/channels/resync", "DELETE /api/v1/nasub/pools/7",
		"POST /api/v1/nasub/channels?async=1", "POST /api/v1/nasub/channels?upload_task=42",
	} {
		method, url, _ := strings.Cut(path, " ")
		req := httptest.NewRequest(method, url, strings.NewReader(`{"password":"private-value","key":"private-value"}`))
		req.RemoteAddr = "192.0.2.29:8888"
		r.ServeHTTP(httptest.NewRecorder(), req)
	}
	if queued == nil {
		t.Fatal("no background task")
	}
	if err := audit.Write(queued, db, audit.Record{ActorID: 7, ActorName: "tester", Action: "channel.create", Success: true}); err != nil {
		t.Fatal(err)
	}
	var rows []models.AuditLog
	if err := db.Order("id").Find(&rows).Error; err != nil || len(rows) != 10 {
		t.Fatalf("expected one event for each write, got %d, err=%v", len(rows), err)
	}
	for i, expected := range []struct {
		action, actor, role, method, route string
		status                             int
		ok                                 bool
	}{
		{"user.login", "tester", "admin", "POST", "/api/v1/login", 200, true},
		{"role.update", "tester", "admin", "PUT", "/api/v1/role/:id", 200, true},
		{"account.delete", "tester", "admin", "DELETE", "/api/v1/sys-user", 200, false},
		{"http.patch", "tester", "admin", "PATCH", "/api/v1/other", 204, true},
		{"http.post", "anonymous", "anonymous", "POST", "/api/v1/no-auth", 401, false},
		{"channel.test", "owner", "supplier", "GET", "/api/channel/test/:id", 404, false},
		{"channel.resync", "tester", "admin", "POST", "/api/v1/nasub/channels/resync", 200, true},
		{"pool.delete", "tester", "admin", "DELETE", "/api/v1/nasub/pools/:id", 200, false},
		{"channel.upload_submit", "tester", "admin", "POST", "/api/v1/nasub/channels", 200, true},
		{"channel.create", "tester", "admin", "POST", "/api/v1/nasub/channels", 200, true},
	} {
		row := rows[i]
		var d audit.Detail
		if err := json.Unmarshal(row.Detail, &d); err != nil {
			t.Fatal(err)
		}
		if row.Action != expected.action || row.ActorName != expected.actor || row.Success != expected.ok || d["role"] != expected.role ||
			d["ip"] != "192.0.2.29" || d["http_method"] != expected.method || d["http_route"] != expected.route ||
			d["http_status"] != float64(expected.status) || strings.Contains(string(row.Detail), "private-") {
			t.Errorf("event %d: %s %s success=%t detail=%v", i, row.Action, row.ActorName, row.Success, d)
		}
	}
	if !strings.Contains(string(rows[6].Detail), `"job_id":19`) {
		t.Error("lost business details")
	}
	got, n, err := audit.Page(db, audit.PageQuery{WritesOnly: true, Method: "GET"})
	if err != nil || n != 1 || got[0].Action != "channel.test" {
		t.Errorf("compatibility test missing: %d, %v", n, err)
	}
}
