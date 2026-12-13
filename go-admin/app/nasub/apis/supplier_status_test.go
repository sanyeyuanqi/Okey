package apis

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
)

func callSupplierStatusAPI(t *testing.T, db *gorm.DB, scope string, id int, body map[string]any) int {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/nasub/users/%d", id), bytes.NewReader(raw))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("db", db)
	c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
	c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(9), "rolekey": "admin", "nice": "operator", "datascope": scope})
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprint(id)}}
	handler := Suppliers{}
	handler.UpdateSupplier(c)
	var result struct{ Code int }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Code
}

func TestSupplierStatusAPIKeepsCreatorScopeAndDetails(t *testing.T) {
	db := adminSubAPIDB(t)
	var before adminmodels.SysUser
	if err := db.First(&before, 200).Error; err != nil {
		t.Fatal(err)
	}
	if code := callSupplierStatusAPI(t, db, "5", 200, map[string]any{"status": "1"}); code != 200 {
		t.Fatalf("own supplier status response=%d", code)
	}
	var after adminmodels.SysUser
	db.First(&after, 200)
	if after.Status != "1" || after.NickName != before.NickName || after.RoleId != before.RoleId || after.CreateBy != before.CreateBy || after.Password != before.Password {
		t.Fatal("status-only handler changed more than account availability")
	}
	if code := callSupplierStatusAPI(t, db, "5", 201, map[string]any{"status": "1"}); code != 400 {
		t.Fatalf("foreign supplier response=%d, want refused", code)
	}
	if code := callSupplierStatusAPI(t, db, "1", 201, map[string]any{"status": "1"}); code != 200 {
		t.Fatalf("all-data supplier response=%d", code)
	}
	for _, body := range []map[string]any{{"status": "wrong"}, {"status": 2}, {"status": "2", "nickName": "mixed"}} {
		if code := callSupplierStatusAPI(t, db, "1", 200, body); code != 400 {
			t.Fatalf("invalid status body response=%d", code)
		}
	}
	// Existing account-detail calls that omit status remain valid.
	if err := db.Exec("INSERT INTO sys_role_menu(role_id,menu_id) VALUES(1,9600)").Error; err != nil {
		t.Fatal(err)
	}
	if code := callSupplierStatusAPI(t, db, "5", 200, map[string]any{"nickName": "renamed"}); code != 200 {
		t.Fatalf("legacy detail update=%d", code)
	}
	db.First(&after, 200)
	if after.NickName != "renamed" || after.Status != "1" {
		t.Fatal("legacy detail update altered status")
	}
}
