package version_local

import (
	"testing"

	"github.com/casbin/casbin/v3"
	casbinmodel "github.com/casbin/casbin/v3/model"
	"github.com/glebarez/sqlite"
	corelogger "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "go-admin/app/admin/models"
	adminservice "go-admin/app/admin/service"
	admindto "go-admin/app/admin/service/dto"
	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

type accountPolicy struct {
	Id                            uint `gorm:"primaryKey"`
	Ptype, V0, V1, V2, V3, V4, V5 string
}

func (accountPolicy) TableName() string { return "casbin_rule" }

func seedAccountRoles(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&adminmodels.SysRole{}, &adminmodels.SysMenu{}, &adminmodels.SysUser{},
		&models.PortalProfile{}, &models.Settlement{}, &models.Supply{}, &common.Migration{}, &accountPolicy{}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"admin", "nasub_portal", "nasub_portal_master", "nasub_portal_sub"} {
		if err := db.Create(&adminmodels.SysRole{RoleId: i + 1, RoleKey: key, RoleName: key, Status: "2", DataScope: "5"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []adminmodels.SysMenu{
		{MenuId: 2, Paths: "/0/2", MenuType: "M"}, {MenuId: 9500, Paths: "/0/9500", MenuType: "M"},
		{MenuId: 9545, Paths: "/0/9545", MenuType: "M"}, {MenuId: 9510, Paths: "/0/9545/9510", MenuType: "C"},
		{MenuId: 9546, Paths: "/0/9546", MenuType: "M"}, {MenuId: 9520, Paths: "/0/9546/9520", MenuType: "C"},
		{MenuId: 9541, Paths: "/0/9546/9541", MenuType: "C"}, {MenuId: 9600, Paths: "/0/9600", MenuType: "M"},
		{MenuId: 9631, Paths: "/0/9631", MenuType: "M"}, {MenuId: 9620, Paths: "/0/9631/9620", MenuType: "C"},
		{MenuId: 9621, Paths: "/0/9631/9620/9621", MenuType: "F"},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int{2, 9600, 9631, 9620, 9621} {
		if err := db.Exec("INSERT INTO sys_role_menu(role_id,menu_id) VALUES(3,?)", id).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, a := range []struct{ method, path string }{
		{"GET", "/board"}, {"GET", "/channels"}, {"GET", "/supplies"}, {"GET", "/channel-types"}, {"GET", "/pool-names"},
		{"GET", "/settlements/all"}, {"GET", "/request-logs"}, {"GET", "/users/:id/settle-items/:billId/channels"},
		{"POST", "/supplies/:id/status"}, {"POST", "/channels/:id/status"}, {"POST", "/channels/:id/test"}, {"POST", "/channels/:id/test-direct"},
		{"GET", "/portal/subs"}, {"POST", "/portal/subs"}, {"PUT", "/portal/subs/:id"},
	} {
		if err := db.Create(&adminmodels.SysApi{Path: "/api/v1/nasub" + a.path, Action: a.method, Type: "SYS"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct{ id, role, parent, level int }{{1, 1, 0, 0}, {100, 2, 1, 1}, {101, 3, 1, 2}, {102, 4, 101, 3}} {
		u := adminmodels.SysUser{UserId: row.id, Username: "account", RoleId: row.role, Status: "2"}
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
	if err := db.Create(&models.Settlement{Model: common.Model{Id: 17}, UserId: 101, AmountUsd: 18.2, Note: "keep"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Supply{Model: common.Model{Id: 21}, OwnerUserId: 102, Label: "child upload"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, p := range []accountPolicy{{Ptype: "p", V0: "nasub_portal_master", V1: "/api/v1/role", V2: "PUT"},
		{Ptype: "p", V0: "nasub_portal_master", V1: "/api/v1/nasub/portal/subs", V2: "GET"}} {
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestLocalAccountPermissionSavePreservesReadsAndRevokesUnselectedMenus(t *testing.T) {
	db := seedAccountRoles(t)
	if err := db.Create(&adminmodels.SysMenu{MenuId: 9531, Paths: "/0/2/9531", ParentId: 2, MenuType: "C", MenuName: "NaSubAdminAuditLogs"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&adminmodels.SysApi{Path: "/api/v1/nasub/auditlogs", Action: "GET", Type: "SYS"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyLocalAccountRoles(db, "1807400000000", "local-navigation"); err != nil {
		t.Fatal(err)
	}
	// Simulate a stale association on a still-active page during an upgrade.
	stale := adminmodels.SysApi{Path: "/api/v1/nasub/channel-anomalies", Action: "GET", Type: "SYS"}
	if err := db.Model(&adminmodels.SysMenu{MenuId: 9531}).Association("SysApi").Append(&stale); err != nil {
		t.Fatal(err)
	}
	previousDriver := config.DatabaseConfig.Driver
	config.DatabaseConfig.Driver = "sqlite3"
	t.Cleanup(func() { config.DatabaseConfig.Driver = previousDriver })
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
	cb, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		t.Fatal(err)
	}
	svc := adminservice.SysRole{Service: coreservice.Service{Orm: db, Log: corelogger.NewHelper(corelogger.DefaultLogger)}}
	var ops adminmodels.SysRole
	if err := db.Where("role_key = 'ops'").First(&ops).Error; err != nil {
		t.Fatal(err)
	}
	menus := []int{9500, 9545, 9510, 9546, 9520, 9541, 2, 9531}
	save := func(key string, roleID int, ids []int) {
		t.Helper()
		if err := svc.Update(&admindto.SysRoleUpdateReq{RoleId: roleID, RoleKey: key, Status: "2", DataScope: "1", MenuIds: ids}, cb); err != nil {
			t.Fatal(err)
		}
	}
	allows := func(key, path, method string, want bool) {
		t.Helper()
		got, err := cb.Enforce(key, "/api/v1/nasub"+path, method)
		if err != nil || got != want {
			t.Fatalf("%s %s %s = %v/%v, want %v", key, method, path, got, err, want)
		}
	}
	// Unchanged save rebuilds every default business read, including the
	// frozen bill detail. It does not invent channel write authority.
	save("ops", ops.RoleId, menus)
	for _, path := range []string{"/board", "/channels", "/supplies", "/channel-types", "/pool-names", "/auditlogs", "/users/:id/settle-items/:billId/channels"} {
		allows("ops", path, "GET", true)
	}
	for _, path := range []string{"/settlements/all", "/request-logs", "/channel-anomalies"} {
		allows("ops", path, "GET", false)
	}
	allows("ops", "/supplies/:id/status", "POST", false)
	// Removing the operation log page revokes its API while retaining others.
	save("ops", ops.RoleId, menus[:len(menus)-1])
	allows("ops", "/auditlogs", "GET", false)
	allows("ops", "/request-logs", "GET", false)
	allows("ops", "/channels", "GET", true)
	// The explicit operation node grants only status/tests and is reversible.
	save("ops", ops.RoleId, append(append([]int{}, menus...), 9700))
	allows("ops", "/supplies/:id/status", "POST", true)
	allows("ops", "/channels/:id/test", "POST", true)
	allows("ops", "/channels/:id/key", "PUT", false)
	allows("ops", "/channels/resync", "POST", false)
	save("ops", ops.RoleId, menus)
	allows("ops", "/supplies/:id/status", "POST", false)
	// Even a corrupted workspace menu/API association cannot grant the
	// supplier a backend-management route when its role is saved.
	bad := adminmodels.SysApi{Path: "/api/v1/nasub/users", Action: "GET", Type: "SYS"}
	if err := db.Create(&bad).Error; err != nil {
		t.Fatal(err)
	}
	var portalMenu adminmodels.SysMenu
	db.First(&portalMenu, "menu_id = 9620")
	if err := db.Model(&portalMenu).Association("SysApi").Append(&bad); err != nil {
		t.Fatal(err)
	}
	save("nasub_portal", 2, []int{9600, 9631, 9620, 9621})
	allows("nasub_portal", "/portal/subs", "GET", true)
	allows("nasub_portal", "/portal/subs", "POST", true)
	allows("nasub_portal", "/users", "GET", false)
	if err := svc.Update(&admindto.SysRoleUpdateReq{RoleId: 2, RoleKey: "nasub_portal", MenuIds: []int{9510}}, cb); err == nil {
		t.Fatal("supplier accepted backend menu")
	}
}

func TestLocalAccountRolesPreserveFamilyAndSeedLeastAuthority(t *testing.T) {
	db := seedAccountRoles(t)
	if err := applyLocalAccountRoles(db, "1807400000000", "local-navigation"); err != nil {
		t.Fatal(err)
	}
	var roles []adminmodels.SysRole
	if err := db.Order("role_sort").Find(&roles).Error; err != nil {
		t.Fatal(err)
	}
	if len(roles) != 4 {
		t.Fatalf("roles = %d, want 4", len(roles))
	}
	for i, key := range []string{"admin", "ops", "nasub_portal", "nasub_portal_sub"} {
		name, _ := adminmodels.AccountRoleName(key)
		if roles[i].RoleKey != key || roles[i].RoleName != name {
			t.Fatalf("role %d = %+v", i, roles[i])
		}
	}
	var parent adminmodels.SysUser
	var child adminmodels.SysUser
	var plain models.PortalProfile
	db.First(&parent, 101)
	db.First(&child, 102)
	db.First(&plain, "user_id = 100")
	if parent.RoleId != 2 || child.RoleId != 4 || child.CreateBy != 101 || plain.Level != models.LevelMaster {
		t.Fatal("identity merge changed parent linkage or did not normalize roles")
	}
	var payment models.Settlement
	var upload models.Supply
	db.First(&payment, 17)
	db.First(&upload, 21)
	if payment.UserId != 101 || payment.AmountUsd != 18.2 || payment.Note != "keep" || upload.OwnerUserId != 102 {
		t.Fatal("financial or upload ownership changed")
	}
	var unsafe int64
	db.Model(&accountPolicy{}).Where("v0 = 'ops' AND (v2 != 'GET' OR v1 NOT LIKE '/api/v1/nasub/%')").Count(&unsafe)
	if unsafe != 0 {
		t.Fatal("ops acquired write or framework policies")
	}
	db.Model(&accountPolicy{}).Where("v0 = 'nasub_portal' AND v1 = '/api/v1/role'").Count(&unsafe)
	if unsafe != 0 {
		t.Fatal("legacy master backend authority leaked into portal")
	}
	db.Table("sys_role_menu").Where("role_id = 2 AND menu_id = 2").Count(&unsafe)
	if unsafe != 0 {
		t.Fatal("legacy master backend menu leaked into portal")
	}
	var childPolicies int64
	db.Model(&accountPolicy{}).Where("v0 = 'nasub_portal' AND v1 LIKE '/api/v1/nasub/portal/subs%'").Count(&childPolicies)
	if childPolicies != 3 {
		t.Fatalf("supplier child-management policies = %d", childPolicies)
	}
}

func TestLocalAccountRolesDoNotOverwriteLaterPermissionEdits(t *testing.T) {
	db := seedAccountRoles(t)
	if err := applyLocalAccountRoles(db, "1807400000000", "local-navigation"); err != nil {
		t.Fatal(err)
	}
	if err := db.Where("v0 = 'ops'").Delete(&accountPolicy{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyLocalAccountRoles(db, "1807400000000", "local-navigation"); err != nil {
		t.Fatal(err)
	}
	var count int64
	db.Model(&accountPolicy{}).Where("v0 = 'ops'").Count(&count)
	if count != 0 {
		t.Fatal("rerun reset operator permission edits")
	}
	db.Model(&common.Migration{}).Count(&count)
	if count != 1 {
		t.Fatalf("migration records = %d", count)
	}
}

func TestLocalAccountRolesRollBackWhenPolicyStorageFails(t *testing.T) {
	db := seedAccountRoles(t)
	if err := db.Migrator().DropTable(&accountPolicy{}); err != nil {
		t.Fatal(err)
	}
	if err := applyLocalAccountRoles(db, "1807400000000", "local-navigation"); err == nil {
		t.Fatal("missing policy table must fail")
	}
	var master int64
	db.Model(&adminmodels.SysRole{}).Where("role_key = 'nasub_portal_master'").Count(&master)
	var plain models.PortalProfile
	db.First(&plain, "user_id = 100")
	if master != 1 || plain.Level != models.LevelSupplier {
		t.Fatal("failed migration left partial identity changes")
	}
	var count int64
	db.Model(&common.Migration{}).Count(&count)
	if count != 0 {
		t.Fatal("failed migration was marked complete")
	}
}
