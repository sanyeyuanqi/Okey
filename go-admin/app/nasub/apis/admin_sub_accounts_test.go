package apis

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/app/nasub/models"
)

func adminSubAPIDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&adminmodels.SysUser{}, &adminmodels.SysRole{}, &models.PortalProfile{}, &models.Channel{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{models.RoleKeyPortal, models.RoleKeyPortalSub, "admin"} {
		if err := db.Create(&adminmodels.SysRole{RoleId: i + 1, RoleKey: key, RoleName: key, Status: "2"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	menu := adminmodels.SysMenu{MenuId: 9600, MenuType: "M", MenuName: "portal"}
	if err := db.Create(&menu).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sys_role_menu(role_id,menu_id) VALUES(2,9600)").Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ id, role, parent, level int }{{9, 3, 0, 0}, {200, 1, 9, 2}, {201, 1, 99, 2}} {
		u := adminmodels.SysUser{UserId: row.id, Username: fmt.Sprint("user-", row.id), NickName: "name", RoleId: row.role, Status: "2"}
		u.CreateBy = row.parent
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if row.level > 0 {
			if err := db.Create(&models.PortalProfile{UserId: row.id, Level: row.level}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	previous := sdk.Runtime.GetDbByTenant("*")
	sdk.Runtime.SetDbByTenant("*", db)
	t.Cleanup(func() { sdk.Runtime.SetDbByTenant("*", previous) })
	return db
}

func callAdminSubAPI(t *testing.T, db *gorm.DB, method, url, scope, id string, body map[string]any) struct {
	Code int
	Data json.RawMessage
} {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, url, bytes.NewReader(raw))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("db", db)
	c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
	c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(9), "rolekey": "admin", "nice": "actual-admin", "datascope": scope})
	if id != "" {
		c.Params = gin.Params{{Key: "id", Value: id}}
	}
	switch method {
	case http.MethodGet:
		AdminSubAccounts{}.List(c)
	case http.MethodPost:
		AdminSubAccounts{}.Create(c)
	case http.MethodPut:
		AdminSubAccounts{}.Update(c)
	}
	var result struct {
		Code int
		Data json.RawMessage
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid response: %v %s", err, w.Body.String())
	}
	return result
}

func TestAdminSubAccountAPIUsesParentScopeAndIgnoresIdentityFields(t *testing.T) {
	db := adminSubAPIDB(t)
	res := callAdminSubAPI(t, db, http.MethodPost, "/api/v1/nasub/admin/sub-accounts", "5", "", map[string]any{"username": "new-child", "nickName": "child", "parentId": 200, "roleId": 3, "password": "client-ignored", "createBy": 201})
	var id int
	if res.Code != 200 || json.Unmarshal(res.Data, &id) != nil || id <= 0 {
		t.Fatalf("create response=%+v", res)
	}
	var child adminmodels.SysUser
	db.First(&child, id)
	if child.CreateBy != 200 || child.RoleId != 2 || bcrypt.CompareHashAndPassword([]byte(child.Password), []byte("123456")) != nil {
		t.Fatal("client changed creation identity or credential")
	}
	res = callAdminSubAPI(t, db, http.MethodPut, fmt.Sprint("/api/v1/nasub/admin/sub-accounts/", id), "5", fmt.Sprint(id), map[string]any{"nickName": "changed", "status": "1", "parentId": 201, "roleId": 3, "createBy": 201, "userId": 9})
	if res.Code != 200 {
		t.Fatalf("update response=%+v", res)
	}
	db.First(&child, id)
	if child.CreateBy != 200 || child.RoleId != 2 || child.Status != "1" || child.UpdateBy != 9 {
		t.Fatal("update altered role/parent or missed status/actor")
	}
	res = callAdminSubAPI(t, db, http.MethodPost, "/api/v1/nasub/admin/sub-accounts", "5", "", map[string]any{"username": "out-of-scope", "nickName": "child", "parentId": 201})
	if res.Code != 400 {
		t.Fatalf("foreign parent create=%+v", res)
	}
	res = callAdminSubAPI(t, db, http.MethodGet, "/api/v1/nasub/admin/sub-accounts?parentId=200&status=1&pageSize=1", "5", "", nil)
	if res.Code != 200 {
		t.Fatalf("list response=%+v", res)
	}
	var page struct {
		Count int
		List  []struct {
			UserID, ParentID int
			UsedUSD          *float64
		}
	}
	if err := json.Unmarshal(res.Data, &page); err != nil {
		t.Fatal(err)
	}
	if page.Count != 1 || len(page.List) != 1 || page.List[0].UserID != id || page.List[0].ParentID != 200 {
		t.Fatalf("list page=%+v", page)
	}
}

func TestAdminSubAccountSupplierGuardOverridesAdminRoleClaim(t *testing.T) {
	db := adminSubAPIDB(t)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(200), "rolekey": "admin", "nice": "supplier", "datascope": "1"})
		c.Next()
	})
	r.GET("/api/v1/nasub/admin/sub-accounts", nasubmw.SupplierGuard(), func(c *gin.Context) { AdminSubAccounts{}.List(c) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/nasub/admin/sub-accounts", nil))
	var result struct{ Code int }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Code != 403 {
		t.Fatalf("supplier passed backend guard: %s", w.Body.String())
	}
}
