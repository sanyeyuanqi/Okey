package apis

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/app/nasub/models"
)

func TestKeySettlementNoteWriteIsAdminOnlyAndAuditedWithoutText(t *testing.T) {
	db := adminSubAPIDB(t)
	row := models.Channel{Id: 42, OwnerUserId: 200, AdminId: 9}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	const path = "/api/v1/nasub/key-management/42/settlement-note"
	engine := gin.New()
	actor, role, scope := 9, "custom_admin", "1"
	engine.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(actor), "rolekey": role, "datascope": scope})
		c.Next()
	})
	engine.POST("/api/v1/nasub/key-management/:id/settlement-note", nasubmw.SupplierGuard(), nasubmw.Audit(), Channels{}.SetKeySettlementNote)
	call := func(url, body string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, url, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		engine.ServeHTTP(w, req)
		var res struct{ Code int }
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != status {
			t.Fatalf("response code %d, want %d: %v", res.Code, status, err)
		}
		if strings.Contains(w.Body.String(), "billing note") {
			t.Fatal("write response contains note text")
		}
	}
	const note = `{"settlement_note":"  billing note  "}`
	call(path, note, http.StatusForbidden)
	role, scope = "admin", "2"
	call(path, note, http.StatusForbidden)
	actor, scope = 200, "1"
	call(path, note, http.StatusForbidden)
	actor = 9
	call(path, "{}", http.StatusBadRequest)
	call(path, `{"settlement_note":"`+strings.Repeat("字", 501)+`"}`, http.StatusBadRequest)
	call("/api/v1/nasub/key-management/404/settlement-note", note, http.StatusNotFound)
	call(path, note, http.StatusOK)
	if err := db.First(&row, row.Id).Error; err != nil || row.SettlementNote != "billing note" {
		t.Fatalf("failed to persist note, err %v", err)
	}
	call(path, `{"settlement_note":""}`, http.StatusOK)
	if err := db.First(&row, row.Id).Error; err != nil || row.SettlementNote != "" {
		t.Fatalf("failed to clear note, err %v", err)
	}
	var entries []models.AuditLog
	if err := db.Where("target_id = ?", "42").Find(&entries).Error; err != nil || len(entries) < 2 {
		t.Fatalf("missing audit records: %d, %v", len(entries), err)
	}
	for _, entry := range entries {
		if strings.Contains(string(entry.Detail), "billing note") {
			t.Fatal("audit contains settlement note text")
		}
	}
	if err := db.Delete(&row).Error; err != nil {
		t.Fatal(err)
	}
	call(path, note, http.StatusNotFound)
}
