package apis

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"go-admin/app/admin/models"
)

func callSelfPassword(t *testing.T, db *gorm.DB, callerID int, body map[string]interface{}) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/user/pwd/set", bytes.NewReader(raw))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("db", db)
	c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
	c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(callerID), "rolekey": "nasub_portal"})
	SysUser{}.UpdatePwd(c)
	var result struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result.Code
}

func TestSelfPasswordAPIIgnoresBodyUserID(t *testing.T) {
	db, _ := setupPrivescDB(t)
	self := models.SysUser{Username: "password-self", Password: "old-password", RoleId: 3, Status: "2"}
	other := models.SysUser{Username: "password-other", Password: "other-password", RoleId: 1, Status: "2"}
	if err := db.Create(&self).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if code := callSelfPassword(t, db, self.UserId, map[string]interface{}{
		"userId": other.UserId, "oldPassword": "old-password", "newPassword": "new-password",
	}); code != 200 {
		t.Fatalf("code = %d", code)
	}
	var afterSelf, afterOther models.SysUser
	if err := db.First(&afterSelf, self.UserId).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&afterOther, other.UserId).Error; err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(afterSelf.Password), []byte("new-password")) != nil {
		t.Fatal("authenticated caller's password did not change")
	}
	if afterOther.Password != other.Password {
		t.Fatal("body userId changed another user's password")
	}
	if code := callSelfPassword(t, db, 0, map[string]interface{}{
		"userId": self.UserId, "oldPassword": "new-password", "newPassword": "next-password",
	}); code != 403 {
		t.Fatalf("missing authenticated actor code = %d", code)
	}
}

func TestSelfPasswordAPIRejectsWrongOldAndInvalidNewPassword(t *testing.T) {
	db, _ := setupPrivescDB(t)
	self := models.SysUser{Username: "password-validation", Password: "old-password", RoleId: 3, Status: "2"}
	if err := db.Create(&self).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		old, next string
		code      int
	}{
		{"wrong-password", "new-password", 403}, {"old-password", "12345", 400},
		{"old-password", "old-password", 400}, {"", "new-password", 400},
	} {
		if code := callSelfPassword(t, db, self.UserId, map[string]interface{}{
			"oldPassword": tc.old, "newPassword": tc.next,
		}); code != tc.code {
			t.Fatalf("code = %d, want %d", code, tc.code)
		}
	}
	var after models.SysUser
	if err := db.First(&after, self.UserId).Error; err != nil {
		t.Fatal(err)
	}
	if after.Password != self.Password {
		t.Fatal("invalid request changed the password")
	}
}
