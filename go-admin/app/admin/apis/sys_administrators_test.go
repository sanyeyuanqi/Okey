package apis

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	contractactions "github.com/go-admin-team/go-admin-core/v2/sdk/contract/actions"
	"github.com/go-admin-team/go-admin-core/v2/sdk/pkg"

	"go-admin/app/admin/models"
	"go-admin/common/actions"
)

func TestAdministratorsEndpointForcesAccountBoundaryAndRetainsPagingAndScope(t *testing.T) {
	db, tenant := setupPrivescDB(t)
	if err := db.AutoMigrate(&models.SysRole{}, &models.SysDept{}); err != nil {
		t.Fatal(err)
	}
	keys := []string{"admin", "ops", models.CustomAccountRolePrefix + "valid", "nasub_portal", "nasub_portal_sub", "nasub_portal_master", "nasubXcustomYlookalike", models.CustomAccountRolePrefix}
	for i, key := range keys {
		role := models.SysRole{RoleId: i + 1, RoleKey: key, RoleName: key, Status: "2"}
		if err := db.Create(&role).Error; err != nil {
			t.Fatal(err)
		}
		account := models.SysUser{UserId: 101 + i, Username: fmt.Sprintf("account-%d", i), NickName: key, RoleId: i + 1, Status: "2"}
		account.CreateBy = 7
		if i == 2 {
			account.CreateBy = 8
		}
		if err := db.Create(&account).Error; err != nil {
			t.Fatal(err)
		}
	}
	deleted := models.SysUser{UserId: 109, Username: "removed-admin", RoleId: 1, Status: "2"}
	if err := db.Create(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	previousDP := config.ApplicationConfig.EnableDP
	config.ApplicationConfig.EnableDP = true
	t.Cleanup(func() { config.ApplicationConfig.EnableDP = previousDP })

	for _, tc := range []struct {
		name, query, scope, claim string
		wantIDs                   []int
		wantCount                 int
		legacy                    bool
	}{
		{name: "custom caller without filter", scope: actions.DataScopeAll, claim: models.CustomAccountRolePrefix + "reader", wantIDs: []int{101, 102, 103}, wantCount: 3},
		{name: "builtin operator ignores forged filter", query: "?accountType=anything", scope: actions.DataScopeAll, claim: "ops", wantIDs: []int{101, 102, 103}, wantCount: 3},
		{name: "supplier role filter cannot widen boundary", query: "?roleId=4", scope: actions.DataScopeAll, claim: "admin", wantCount: 0},
		{name: "custom role remains selectable", query: "?roleId=3", scope: actions.DataScopeAll, claim: "admin", wantIDs: []int{103}, wantCount: 1},
		{name: "paging counts only administrators", query: "?pageIndex=2&pageSize=1&userIdOrder=asc", scope: actions.DataScopeAll, claim: "admin", wantIDs: []int{102}, wantCount: 3},
		{name: "self scope retained", scope: actions.DataScopeSelf, claim: "ops", wantIDs: []int{101, 102}, wantCount: 2},
		{name: "legacy endpoint remains compatible", scope: actions.DataScopeAll, claim: "admin", legacy: true, wantIDs: []int{101, 102, 103, 104, 105, 106, 107, 108}, wantCount: 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			path := "/api/v1/sys-user/administrators"
			if tc.legacy {
				path = "/api/v1/sys-user"
			}
			c.Request = httptest.NewRequest(http.MethodGet, path+tc.query, nil)
			c.Request.Host = tenant
			c.Set("db", db)
			c.Set(pkg.LoggerKey, logger.NewHelper(logger.DefaultLogger))
			c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(7), "rolekey": tc.claim})
			c.Set(contractactions.PermissionKey, &actions.DataPermission{UserId: 7, DataScope: tc.scope})
			if tc.legacy {
				SysUser{}.GetPage(c)
			} else {
				SysUser{}.GetAdministrators(c)
			}
			var response struct {
				Code int `json:"code"`
				Data struct {
					Count int              `json:"count"`
					List  []models.SysUser `json:"list"`
				} `json:"data"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Code != 200 {
				t.Fatalf("list failed: %v, %s", err, w.Body.String())
			}
			if response.Data.Count != tc.wantCount || len(response.Data.List) != len(tc.wantIDs) {
				t.Fatalf("count/list = %d/%d, want %d/%d", response.Data.Count, len(response.Data.List), tc.wantCount, len(tc.wantIDs))
			}
			want := make(map[int]bool, len(tc.wantIDs))
			for _, id := range tc.wantIDs {
				want[id] = true
			}
			for _, account := range response.Data.List {
				if !want[account.UserId] {
					t.Fatalf("unexpected account %d on administrator list", account.UserId)
				}
				delete(want, account.UserId)
			}
		})
	}
}
