package apis

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	adminmodels "go-admin/app/admin/models"
	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/app/nasub/models"
	"golang.org/x/crypto/bcrypt"
)

func TestSupplierCreationAPIBindsMetadataAndAuditsNoCredential(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.SupplierGroupMember{}, &models.SupplierGroupChange{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sys_role_menu(role_id,menu_id) VALUES(1,9600)").Error; err != nil {
		t.Fatal(err)
	}
	group := models.SupplierGroup{Name: "API supplier group"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(9), "rolekey": "admin", "nice": "operator", "datascope": "5"})
		c.Next()
	})
	r.POST("/api/v1/nasub/users", nasubmw.Audit(), Suppliers{}.CreateSupplier)
	request := func(body map[string]any) (int, int) {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/nasub/users", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, req)
		var response struct {
			Code int
			Data struct{ Id int }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		return response.Code, response.Data.Id
	}
	const secret = "explicit-supplier-secret"
	code, id := request(map[string]any{"username": "api-created", "nickName": "API created", "password": secret,
		"costPrice": 0, "salePrice": nil, "supplierGroupId": group.Id, "roleId": 3, "createBy": 99})
	if code != 200 || id <= 0 {
		t.Fatalf("valid create response code=%d id=%d", code, id)
	}
	var user adminmodels.SysUser
	var profile models.PortalProfile
	db.First(&user, id)
	db.First(&profile, id)
	if user.CreateBy != 9 || user.RoleId != 1 || profile.CostPrice == nil || *profile.CostPrice != 0 || profile.SalePrice != nil || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(secret)) != nil {
		t.Fatal("API lost optional values/credential or accepted client identity fields")
	}
	for _, body := range []map[string]any{
		{"username": "bad-price", "nickName": "Bad", "password": secret, "costPrice": "0.8"},
		{"username": "bad-group", "nickName": "Bad", "password": secret, "supplierGroupId": group.Id + 10},
	} {
		if code, _ := request(body); code != 400 {
			t.Fatalf("bad creation code=%d, want validation 400", code)
		}
	}
	var events []models.AuditLog
	if err := db.Where("action = ?", "user.create_supplier").Order("id").Find(&events).Error; err != nil || len(events) != 3 {
		t.Fatalf("success/failure audit not preserved: count=%d, err=%v", len(events), err)
	}
	for i, event := range events {
		if event.Success != (i == 0) || event.ActorId != 9 || strings.Contains(string(event.Detail), secret) || strings.Contains(string(event.Detail), user.Password) {
			t.Fatal("creation audit omitted outcome/actor or exposed credentials")
		}
	}
	var total int64
	if err := db.Model(&models.PortalProfile{}).Count(&total).Error; err != nil || total != 3 {
		t.Fatalf("failed creation left a profile: %d, %v", total, err)
	}
}
