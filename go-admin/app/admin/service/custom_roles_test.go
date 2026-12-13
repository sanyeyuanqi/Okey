package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/casbin/casbin/v3"
	casbinmodel "github.com/casbin/casbin/v3/model"
	"gorm.io/gorm"

	"go-admin/app/admin/models"
	"go-admin/app/admin/service/dto"
)

func customRoleTestService(t *testing.T) (*gorm.DB, *SysRole, *casbin.SyncedEnforcer) {
	t.Helper()
	db := accountServiceDB(t)
	if err := db.AutoMigrate(&accountRolePolicyRow{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE UNIQUE INDEX custom_role_key_unique ON sys_role(role_key)").Error; err != nil {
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
	cb, err := casbin.NewSyncedEnforcer(m)
	if err != nil {
		t.Fatal(err)
	}
	return db, &SysRole{Service: accountService(db)}, cb
}

func createTestCustomRole(t *testing.T, svc *SysRole, name string) dto.SysRoleInsertReq {
	t.Helper()
	req := dto.SysRoleInsertReq{RoleName: name, RoleKey: "admin", RoleId: 1, Admin: true, Status: "1", DataScope: "1", MenuIds: []int{2}, DeptIds: []int{1}}
	req.CreateBy = 1
	if err := svc.Insert(&req, nil); err != nil {
		t.Fatal(err)
	}
	return req
}

func customRoleMenu(t *testing.T, db *gorm.DB, id int, title, method, path string) models.SysMenu {
	t.Helper()
	menu := models.SysMenu{MenuId: id, MenuName: title, Title: title, MenuType: "F", Paths: "/0/9500/" + title,
		SysApi: []models.SysApi{{Path: path, Action: method, Type: "SYS"}}}
	if err := db.Create(&menu).Error; err != nil {
		t.Fatal(err)
	}
	return menu
}

func customRoleUpdate(req dto.SysRoleInsertReq, name string, ids []int, actor int) *dto.SysRoleUpdateReq {
	update := &dto.SysRoleUpdateReq{RoleId: req.RoleId, RoleKey: req.RoleKey, RoleName: name, DataScope: "5", Status: "2", MenuIds: ids}
	update.UpdateBy = actor
	return update
}

func TestCustomRoleCreationUsesStableServerIdentityAndNoGrants(t *testing.T) {
	db, svc, _ := customRoleTestService(t)
	one := createTestCustomRole(t, svc, "  独立运营  ")
	two := createTestCustomRole(t, svc, "另一运营")
	if one.RoleId <= 4 || two.RoleId == one.RoleId || one.RoleKey == two.RoleKey {
		t.Fatal("custom role identities did not remain distinct")
	}
	if one.RoleName != "独立运营" || !models.IsCustomAccountRole(one.RoleKey) || len(one.RoleKey) != len(models.CustomAccountRolePrefix)+32 {
		t.Fatalf("invalid generated identity: %+v", one)
	}
	for _, req := range []dto.SysRoleInsertReq{one, two} {
		var stored models.SysRole
		if err := db.First(&stored, req.RoleId).Error; err != nil {
			t.Fatal(err)
		}
		if stored.Admin || stored.Status != "2" || stored.DataScope != "5" {
			t.Fatal("client authority fields affected the created role")
		}
		var menus, policies int64
		db.Table("sys_role_menu").Where("role_id = ?", stored.RoleId).Count(&menus)
		db.Model(&accountRolePolicyRow{}).Where("v0 = ?", stored.RoleKey).Count(&policies)
		if menus != 0 || policies != 0 {
			t.Fatal("creation granted authority")
		}
	}
	duplicate := dto.SysRoleInsertReq{RoleName: "独立运营"}
	duplicate.CreateBy = 1
	if err := svc.Insert(&duplicate, nil); !errors.Is(err, ErrRoleNameTaken) {
		t.Fatalf("duplicate active name = %v", err)
	}
	for _, name := range []string{"", "   ", strings.Repeat("中", 41), "超级管理员"} {
		req := dto.SysRoleInsertReq{RoleName: name}
		req.CreateBy = 1
		if err := svc.Insert(&req, nil); err == nil {
			t.Fatalf("invalid name %q accepted", name)
		}
	}
	for _, actor := range []int{0, 2, 3, 5, 999} {
		req := dto.SysRoleInsertReq{RoleName: "unauthorized"}
		req.CreateBy = actor
		if err := svc.Insert(&req, nil); !errors.Is(err, ErrRoleForbidden) {
			t.Fatalf("actor %d create = %v", actor, err)
		}
	}
}

func TestCustomRoleUpdatesAreSuperadminOnlyAndRestrictedByExactDomain(t *testing.T) {
	db, svc, cb := customRoleTestService(t)
	req := createTestCustomRole(t, svc, "business-operator")
	read := customRoleMenu(t, db, 701, "业务读取", "GET", "/api/v1/nasub/channels")
	operate := customRoleMenu(t, db, 702, "启停", "POST", "/api/v1/nasub/supplies/:id/status")
	protected := customRoleMenu(t, db, 703, "创建管理员", "POST", "/api/v1/sys-user")
	config := customRoleMenu(t, db, 704, "修改站点", "PUT", "/api/v1/nasub/pools/:id")
	portal := customRoleMenu(t, db, 705, "门户", "GET", "/api/v1/nasub/portal/subs")
	retired := customRoleMenu(t, db, 706, "已退役读取", "GET", "/api/v1/nasub/request-logs")
	portal.Paths = "/0/9631/705"
	db.Model(&portal).Update("paths", portal.Paths)
	if err := svc.Update(customRoleUpdate(req, "renamed", []int{read.MenuId}, 2), cb); !errors.Is(err, ErrRoleForbidden) {
		t.Fatalf("operator changed custom role: %v", err)
	}
	for _, menu := range []models.SysMenu{protected, config, portal, retired} {
		if CanGrantMenuToCustomRole(menu) {
			t.Fatalf("protected node %s was selectable", menu.Title)
		}
		if err := svc.Update(customRoleUpdate(req, "renamed", []int{menu.MenuId}, 1), cb); !errors.Is(err, ErrCustomRoleGrant) {
			t.Fatalf("protected grant %s = %v", menu.Title, err)
		}
	}
	update := customRoleUpdate(req, "  renamed  ", []int{read.MenuId, operate.MenuId}, 1)
	update.Admin = true
	update.DataScope = "1"
	if err := svc.Update(update, cb); err != nil {
		t.Fatal(err)
	}
	var stored models.SysRole
	db.First(&stored, req.RoleId)
	if stored.RoleKey != req.RoleKey || stored.RoleName != "renamed" || stored.Admin || stored.DataScope != "1" {
		t.Fatal("custom metadata update violated identity or scope contract")
	}
	for _, want := range []struct {
		method, path string
		allow        bool
	}{
		{"GET", "/api/v1/nasub/channels", true}, {"POST", "/api/v1/nasub/supplies/:id/status", true},
		{"POST", "/api/v1/sys-user", false}, {"PUT", "/api/v1/nasub/pools/:id", false}, {"POST", "/api/v1/role", false},
	} {
		got, err := cb.Enforce(req.RoleKey, want.path, want.method)
		if err != nil || got != want.allow {
			t.Fatalf("authority %s %s = %v/%v", want.method, want.path, got, err)
		}
	}
	if err := svc.Update(customRoleUpdate(req, "renamed", []int{read.MenuId}, 1), cb); err != nil {
		t.Fatal(err)
	}
	if got, err := cb.Enforce(req.RoleKey, "/api/v1/nasub/supplies/:id/status", "POST"); err != nil || got {
		t.Fatal("unselected operation retained authority")
	}
	changedKey := customRoleUpdate(req, "rename", []int{}, 1)
	changedKey.RoleKey = "admin"
	if err := svc.Update(changedKey, cb); err == nil {
		t.Fatal("custom role key was mutable")
	}
}

func TestRoleSaveDoesNotRestoreRetiredPageAPIs(t *testing.T) {
	db, svc, cb := customRoleTestService(t)
	req := createTestCustomRole(t, svc, "site-operator")
	active := "/api/v1/nasub/pools"
	retiredTemplates := "/api/v1/nasub/templates"
	retiredAnomalies := "/api/v1/nasub/channel-anomalies"
	retired := "/api/v1/nasub/channel-groups"
	menu := models.SysMenu{MenuId: 709, MenuType: "C", MenuName: "Pools", Path: "/nasub/pools",
		SysApi: []models.SysApi{
			{Path: active, Action: "GET"}, {Path: retired, Action: "GET"},
			{Path: retiredTemplates, Action: "GET"}, {Path: retiredAnomalies, Action: "GET"},
		}}
	if err := db.Create(&menu).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.Update(customRoleUpdate(req, req.RoleName, []int{menu.MenuId}, 1), cb); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{active: true, retired: false, retiredTemplates: false, retiredAnomalies: false} {
		if allowed, err := cb.Enforce(req.RoleKey, path, "GET"); err != nil || allowed != want {
			t.Fatalf("saved authority for %s = %v, %v", path, allowed, err)
		}
	}
}

func TestCustomRolePolicyFailureRollsBackMetadataAndMenuSelection(t *testing.T) {
	db, svc, cb := customRoleTestService(t)
	req := createTestCustomRole(t, svc, "before")
	menu := customRoleMenu(t, db, 711, "只读", "GET", "/api/v1/nasub/board")
	sentinel := errors.New("isolated policy write failure")
	if err := db.Callback().Create().Before("gorm:create").Register("test:custom-policy-failure", func(tx *gorm.DB) {
		if tx.Statement.Table == "casbin_rule" {
			tx.AddError(sentinel)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.Update(customRoleUpdate(req, "after", []int{menu.MenuId}, 1), cb); !errors.Is(err, sentinel) {
		t.Fatalf("write failure = %v", err)
	}
	var stored models.SysRole
	db.First(&stored, req.RoleId)
	var menus int64
	db.Table("sys_role_menu").Where("role_id = ?", req.RoleId).Count(&menus)
	if stored.RoleName != "before" || menus != 0 {
		t.Fatal("failed policy write partially changed role")
	}
	if allowed, _ := cb.Enforce(req.RoleKey, "/api/v1/nasub/board", "GET"); allowed {
		t.Fatal("failed transaction changed live authority")
	}
}

func TestAssignedCustomRolesCannotBeDeletedOrDisabledAndScopesNeedAdmin(t *testing.T) {
	db, svc, cb := customRoleTestService(t)
	req := createTestCustomRole(t, svc, "assigned")
	account := models.SysUser{Username: "assigned-account", RoleId: req.RoleId, Status: "1"}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.Remove(&dto.SysRoleDeleteReq{Ids: []int{req.RoleId}, ActorID: 1}, cb); !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("delete assigned = %v", err)
	}
	status := &dto.UpdateStatusReq{RoleId: req.RoleId, Status: "1"}
	status.UpdateBy = 1
	if err := svc.UpdateStatus(status); !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("disable assigned = %v", err)
	}
	update := customRoleUpdate(req, "assigned", []int{}, 1)
	update.Status = "1"
	if err := svc.Update(update, cb); !errors.Is(err, ErrRoleInUse) {
		t.Fatalf("disable through edit = %v", err)
	}
	if err := svc.UpdateDataScope(&dto.RoleDataScopeReq{RoleId: req.RoleId, DataScope: "1", ActorID: 2}).Error; !errors.Is(err, ErrRoleForbidden) {
		t.Fatalf("operator scope update = %v", err)
	}
	// AddError accumulates on this service; use a fresh service for each failed
	// data-scope request so the assertion measures the current operation.
	svc = &SysRole{Service: accountService(db)}
	if err := svc.UpdateDataScope(&dto.RoleDataScopeReq{RoleId: req.RoleId, DataScope: "2", ActorID: 1}).Error; !errors.Is(err, ErrCustomRoleScope) {
		t.Fatalf("custom department scope = %v", err)
	}
	svc = &SysRole{Service: accountService(db)}
	if err := svc.UpdateDataScope(&dto.RoleDataScopeReq{RoleId: req.RoleId, DataScope: "1", ActorID: 1}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&account).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.Remove(&dto.SysRoleDeleteReq{Ids: []int{req.RoleId}, ActorID: 2}, cb); !errors.Is(err, ErrRoleForbidden) {
		t.Fatalf("operator custom delete = %v", err)
	}
	if err := svc.Remove(&dto.SysRoleDeleteReq{Ids: []int{req.RoleId}, ActorID: 1}, cb); err != nil {
		t.Fatal(err)
	}
	var count int64
	db.Model(&models.SysRole{}).Where("role_id = ?", req.RoleId).Count(&count)
	if count != 0 {
		t.Fatal("unassigned custom role was not removed")
	}
}
