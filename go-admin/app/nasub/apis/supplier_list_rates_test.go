package apis

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/casbin/casbin/v3"
	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/app/nasub/models"
	"go-admin/common/middleware"
)

func TestSupplierListEmbeddedRatesRequireIndependentTargetAuthorizationAndPreserveScope(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.Supply{}, &models.ChannelGroup{}, &models.RateApply{}, &models.SupplierGroup{}, &models.SupplierGroupMember{}, &models.ModelQuote{}); err != nil {
		t.Fatal(err)
	}
	user := adminmodels.SysUser{UserId: 202, Username: "own-second", NickName: "Own second", Status: "2", RoleId: 1}
	user.CreateBy = 9
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.PortalProfile{UserId: 202, Level: models.LevelMaster}).Error; err != nil {
		t.Fatal(err)
	}
	group := models.ChannelGroup{Name: "Current discount", ChannelType: 1, SettleRate: .8, Enabled: true}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	m, err := casbinmodel.NewModelFromString(`[request_definition]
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
	const tenant = "supplier-list-rates-test"
	previous := sdk.Runtime.GetCasbinByTenant(tenant)
	sdk.Runtime.SetCasbinByTenant(tenant, enforcer)
	t.Cleanup(func() { sdk.Runtime.SetCasbinByTenant(tenant, previous) })
	if _, err := enforcer.AddPolicy("operator", "/api/v1/nasub/users", http.MethodGet); err != nil {
		t.Fatal(err)
	}
	groupReads := 0
	const queryCallback = "test:embedded_rate_group_reads"
	if err := db.Callback().Query().Before("gorm:query").Register(queryCallback, func(tx *gorm.DB) {
		if tx.Statement.Table == "nasub_channel_group" {
			groupReads++
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Query().Remove(queryCallback) })
	roleKey, dataScope := "operator", "5"
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(9), "rolekey": roleKey, "nice": "operator", "datascope": dataScope})
		c.Next()
	})
	r.GET("/api/v1/nasub/users", middleware.AuthCheckRole(), nasubmw.SupplierGuard(), Suppliers{}.ListSuppliers)
	request := func(query string) (int, []map[string]json.RawMessage) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://"+tenant+"/api/v1/nasub/users"+query, nil)
		r.ServeHTTP(w, req)
		var result struct {
			Code int
			Data struct {
				List []map[string]json.RawMessage
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Code, result.Data.List
	}
	if code, rows := request(""); code != 200 || len(rows) != 2 || rows[0]["rates"] != nil || groupReads != 0 {
		t.Fatalf("ordinary list started requiring/reading rates: code=%d rows=%d reads=%d", code, len(rows), groupReads)
	}
	if code, rows := request("?includeRates=true"); code != 403 || len(rows) != 0 || groupReads != 0 {
		t.Fatal("list permission exposed rates or caused their query without the separate grant")
	}
	if code, _ := request("?includeGroupQuoteRates=true"); code != 403 {
		t.Fatal("supplier list grant exposed model quotes")
	}
	if _, err := enforcer.AddPolicy("operator", "/api/v1/nasub/model-quotes", http.MethodGet); err != nil {
		t.Fatal(err)
	}
	if code, rows := request("?includeGroupQuoteRates=true"); code != 200 || len(rows) != 2 || rows[0]["rates"] != nil {
		t.Fatal("model quote access changed account scope or exposed per-user discounts")
	}
	// Exact-id policies prove the check uses the actual page targets, not a
	// made-up representative id or merely the presence of any rates policy.
	if _, err := enforcer.AddPolicy("operator", "/api/v1/nasub/users/200/rates", http.MethodGet); err != nil {
		t.Fatal(err)
	}
	if code, rows := request("?includeRates=true&pageSize=1&pageIndex=1"); code != 200 || len(rows) != 1 || rows[0]["rates"] == nil {
		t.Fatal("permitted page did not receive its embedded discounts")
	}
	readsBeforeDenied := groupReads
	if code, rows := request("?includeRates=true&pageSize=1&pageIndex=2"); code != 403 || len(rows) != 0 || groupReads != readsBeforeDenied {
		t.Fatal("another target borrowed the first target's discount permission")
	}
	if _, err := enforcer.AddPolicy("operator", "/api/v1/nasub/users/202/rates", http.MethodGet); err != nil {
		t.Fatal(err)
	}
	code, rows := request("?includeRates=true")
	if code != 200 || len(rows) != 2 {
		t.Fatal("fully authorized creator-scoped list failed")
	}
	for _, row := range rows {
		var id int
		var rates []struct {
			GroupId   int
			GroupName string
			Rate      float64
		}
		if json.Unmarshal(row["userId"], &id) != nil || id == 201 || json.Unmarshal(row["rates"], &rates) != nil ||
			len(rates) != 1 || rates[0].GroupId != group.Id || rates[0].GroupName != group.Name || rates[0].Rate != .8 {
			t.Fatal("embedded rate changed creator scope, group identity or effective value")
		}
	}
	// All-data scope expands the account set, not the per-target API grants.
	dataScope = "1"
	if code, _ := request("?includeRates=true"); code != 403 {
		t.Fatal("all-data scope bypassed the foreign target's separate API grant")
	}
	roleKey = "admin"
	if code, rows := request("?includeRates=true"); code != 200 || len(rows) != 3 {
		t.Fatal("existing built-in admin authorization no longer works")
	}
}
