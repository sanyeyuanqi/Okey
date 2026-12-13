package apis

import (
	"encoding/json"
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

func TestPoolRuleHistoryIsPaginatedAndScopedToInstance(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.Pool{}, &models.PoolPushRuleHistory{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second"} {
		pool := models.Pool{Name: name, BaseUrl: "https://" + name + ".example", IntakeRevision: 2}
		if err := db.Create(&pool).Error; err != nil {
			t.Fatal(err)
		}
		for _, revision := range []int{1, 2} {
			if err := db.Create(&models.PoolPushRuleHistory{PoolID: pool.Id, Revision: revision, ChangedBy: name}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	actor := 9
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(actor), "rolekey": "admin", "nice": "operator"})
	})
	group := router.Group("/api/v1/nasub/pools").Use(nasubmw.SupplierGuard(), nasubmw.Audit())
	group.GET("/:id/push-rules/history", Pools{}.PushRuleHistory)
	group.GET("/:id/upstream-groups", Pools{}.UpstreamGroups)
	group.PUT("/:id", Pools{}.Update)
	call := func(method, path, body string, wantCode int) json.RawMessage {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "/api/v1/nasub/pools/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, req)
		var res struct {
			Code int
			Data json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Code != wantCode {
			t.Fatalf("%s %s expected code %d: %s", method, path, wantCode, w.Body.String())
		}
		return res.Data
	}
	data := call("GET", "1/push-rules/history?pageIndex=2&pageSize=1", "", 200)
	var page struct {
		Count, PageIndex, PageSize int
		List                       []models.PoolPushRuleHistory
	}
	if err := json.Unmarshal(data, &page); err != nil || page.Count != 2 || page.PageIndex != 2 || page.PageSize != 1 ||
		len(page.List) != 1 || page.List[0].Revision != 1 || page.List[0].ChangedBy != "first" {
		t.Fatalf("wrong history page: %s", data)
	}
	call("GET", "10/push-rules/history", "", 404)
	call("GET", "1/push-rules/history?pageIndex=bad", "", 400)
	call("GET", "0/push-rules/history", "", 400)
	call("GET", "0/upstream-groups", "", 400)
	call("GET", "10/upstream-groups", "", 404)
	call("PUT", "1", `{"intake_revision":1,"category_rules":{}}`, 409)
	call("PUT", "1", `{"category_rules":{"openai_gpt":{"discount":"bad"}}}`, 400)
	for _, invalid := range []string{"1", `"true"`, "null"} {
		call("PUT", "1", `{"category_rules":{"openai_gpt":{"discount":1,"rejectDuplicateKey":`+invalid+`}}}`, 400)
	}
	var rejected int64
	if err := db.Model(&models.AuditLog{}).Where("action = ? AND target_id = ? AND success = ?", "pool.update", "1", false).Count(&rejected).Error; err != nil || rejected != 5 {
		t.Fatalf("rejected rule edits audit count=%d err=%v", rejected, err)
	}
	actor = 200
	call("GET", "1/push-rules/history", "", 403)
	call("GET", "1/upstream-groups", "", 403)
}
