package apis

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	"go-admin/app/admin/models"
)

func customRoleAPIDB(t *testing.T) (*gorm.DB, string) {
	t.Helper()
	db, tenant := setupPrivescDB(t)
	if err := db.AutoMigrate(&models.SysRole{}, &models.SysMenu{}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"admin", "ops"} {
		if err := db.Create(&models.SysRole{RoleId: i + 1, RoleKey: key, RoleName: key, Status: "2"}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.SysUser{UserId: i + 1, Username: key, RoleId: i + 1, Status: "2"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db, tenant
}

func callRoleMutation(t *testing.T, db *gorm.DB, tenant string, actor int, claim string, roleID int, method string, body map[string]any) struct {
	Code int
	Data json.RawMessage
	Msg  string
} {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, "/api/v1/role", bytes.NewReader(raw))
	c.Request.Host = tenant
	c.Request.Header.Set("Content-Type", "application/json")
	if roleID > 0 {
		c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(roleID)}}
	}
	c.Set("db", db)
	c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
	c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(actor), "rolekey": claim})
	if method == http.MethodPost {
		SysRole{}.Insert(c)
	} else {
		SysRole{}.Update(c)
	}
	var result struct {
		Code int
		Data json.RawMessage
		Msg  string
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatalf("missing role error/success envelope: %v, response %s", err, w.Body.String())
	}
	return result
}

func TestCustomRoleAPINameOnlyCreationReturnsNumericIDWithoutGrants(t *testing.T) {
	db, tenant := customRoleAPIDB(t)
	res := callRoleMutation(t, db, tenant, 1, "admin", 0, http.MethodPost, map[string]any{"roleName": "  业务审核  "})
	if res.Code != 200 {
		t.Fatalf("name-only create = %d %s", res.Code, res.Msg)
	}
	var id int
	if err := json.Unmarshal(res.Data, &id); err != nil || id <= 2 {
		t.Fatalf("creation did not return a numeric id: %s / %v", res.Data, err)
	}
	var role models.SysRole
	if err := db.First(&role, id).Error; err != nil {
		t.Fatal(err)
	}
	if role.RoleName != "业务审核" || !models.IsCustomAccountRole(role.RoleKey) || role.Admin || role.DataScope != "5" || role.Status != "2" {
		t.Fatalf("invalid created metadata: %+v", role)
	}
	var count int64
	db.Table("sys_role_menu").Where("role_id = ?", id).Count(&count)
	if count != 0 {
		t.Fatal("create granted menus")
	}
	db.Table("casbin_rule").Where("v0 = ?", role.RoleKey).Count(&count)
	if count != 0 {
		t.Fatal("create granted API policies")
	}
	for _, req := range []struct {
		actor int
		claim string
	}{{2, "ops"}, {2, "admin"}, {0, "admin"}} {
		res := callRoleMutation(t, db, tenant, req.actor, req.claim, 0, http.MethodPost, map[string]any{"roleName": "unauthorized"})
		if res.Code != 403 {
			t.Fatalf("unauthorized actor %d claim %s create = %d", req.actor, req.claim, res.Code)
		}
	}
}

func TestCustomRoleAPIUpdateFailuresReturnApplicationEnvelope(t *testing.T) {
	db, tenant := customRoleAPIDB(t)
	res := callRoleMutation(t, db, tenant, 1, "admin", 0, http.MethodPost, map[string]any{"roleName": "custom-update"})
	var id int
	if res.Code != 200 || json.Unmarshal(res.Data, &id) != nil {
		t.Fatal("setup create failed")
	}
	var role models.SysRole
	db.First(&role, id)
	menu := models.SysMenu{MenuId: 801, MenuName: "forbidden-user-create", Title: "创建管理员", MenuType: "F", Paths: "/0/2/3/801",
		SysApi: []models.SysApi{{Path: "/api/v1/sys-user", Action: "POST", Type: "SYS"}}}
	if err := db.Create(&menu).Error; err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"roleKey": role.RoleKey, "roleName": role.RoleName, "status": "2", "dataScope": "5", "menuIds": []int{menu.MenuId}}
	res = callRoleMutation(t, db, tenant, 1, "admin", id, http.MethodPut, body)
	if res.Code != 400 || res.Msg == "" {
		t.Fatalf("protected grant did not return a useful error: %+v", res)
	}
	body["menuIds"] = []int{}
	res = callRoleMutation(t, db, tenant, 2, "ops", id, http.MethodPut, body)
	if res.Code != 403 {
		t.Fatalf("non-superadmin changed custom role: %+v", res)
	}
}
