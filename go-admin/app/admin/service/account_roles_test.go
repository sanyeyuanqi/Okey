package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	corelogger "github.com/go-admin-team/go-admin-core/v2/logger"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-admin/app/admin/models"
	"go-admin/app/admin/service/dto"
	"go-admin/common/actions"
)

func accountServiceDB(t *testing.T) *gorm.DB {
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
	if err := db.AutoMigrate(&models.SysRole{}, &models.SysUser{}, &models.SysMenu{}, &models.SysDept{}); err != nil {
		t.Fatal(err)
	}
	for i, key := range []string{"admin", "ops", "nasub_portal", "nasub_portal_sub"} {
		if err := db.Create(&models.SysRole{RoleId: i + 1, RoleKey: key, RoleName: key, Status: "2"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct {
		id, role int
		name     string
	}{{1, 1, "admin"}, {2, 2, "operator"}, {3, 3, "supplier"}, {4, 1, "second-admin"}, {5, 4, "child"}, {6, 1, "removed-admin"}} {
		if err := db.Create(&models.SysUser{UserId: row.id, Username: row.name, RoleId: row.role, Status: "2"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&models.SysUser{}, 6).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func accountService(db *gorm.DB) coreservice.Service {
	return coreservice.Service{Orm: db, Log: corelogger.NewHelper(corelogger.DefaultLogger)}
}

func TestAdministratorAccountFilterRunsBeforePagination(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysUser{Service: accountService(db)}
	req := &dto.SysUserGetPageReq{AccountType: "admin"}
	req.PageIndex, req.PageSize, req.UserIdOrder = 2, 1, "asc"
	var rows []models.SysUser
	var count int64
	if err := svc.GetPage(req, &actions.DataPermission{DataScope: "1"}, &rows, &count); err != nil {
		t.Fatal(err)
	}
	if count != 3 || len(rows) != 1 || rows[0].UserId != 2 {
		t.Fatalf("page rows=%+v total=%d, want second admin account and total 3", rows, count)
	}
	if err := svc.GetPage(&dto.SysUserGetPageReq{AccountType: "unknown"}, &actions.DataPermission{DataScope: "1"}, &rows, &count); err == nil {
		t.Fatal("unknown account filter must not silently expose all accounts")
	}
}

func TestRoleUserCountsExcludeDeletedAccounts(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysRole{Service: accountService(db)}
	var rows []models.SysRole
	var count int64
	if err := svc.GetPage(&dto.SysRoleGetPageReq{}, &rows, &count); err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"admin": 2, "ops": 1, "nasub_portal": 1, "nasub_portal_sub": 1}
	if count != 4 {
		t.Fatalf("roles = %d", count)
	}
	for _, row := range rows {
		if row.UserCount != want[row.RoleKey] {
			t.Fatalf("%s user count = %d", row.RoleKey, row.UserCount)
		}
	}
}

func TestFixedRolesCannotBeAddedDeletedOrRekeyed(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysRole{Service: accountService(db)}
	if err := svc.Insert(&dto.SysRoleInsertReq{RoleName: "fifth", RoleKey: "fifth"}, nil); err == nil {
		t.Fatal("a fifth role was accepted")
	}
	for _, id := range []int{1, 2, 3, 4} {
		if err := svc.Remove(&dto.SysRoleDeleteReq{Ids: []int{id}}, nil); err == nil {
			t.Fatalf("fixed role %d was deletable", id)
		}
	}
	if err := svc.Update(&dto.SysRoleUpdateReq{RoleId: 2, RoleKey: "admin"}, nil); err == nil {
		t.Fatal("operator role could be rekeyed as admin")
	}
	if err := svc.Update(&dto.SysRoleUpdateReq{RoleId: 1}, nil); err == nil {
		t.Fatal("super administrator preset was editable")
	}
	if err := svc.UpdateStatus(&dto.UpdateStatusReq{RoleId: 1, Status: "1"}); err == nil {
		t.Fatal("super administrator preset could be disabled")
	}
	if err := svc.UpdateDataScope(&dto.RoleDataScopeReq{RoleId: 1, DataScope: "5"}).Error; err == nil {
		t.Fatal("super administrator scope was mutable")
	}
}

func TestAdministratorAPIKeepsWorkspaceIdentityPaired(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysUser{Service: accountService(db)}
	for _, id := range []int{3, 4} {
		if err := svc.Insert(&dto.SysUserInsertReq{Username: "naked-portal", RoleId: id, Status: "2"}); err == nil {
			t.Fatal("workspace role could be created without a profile")
		}
	}
	for _, pair := range [][2]int{{4, 3}, {3, 2}} {
		if err := svc.Update(&dto.SysUserUpdateReq{UserId: pair[0], RoleId: pair[1], Status: "2"}, &actions.DataPermission{DataScope: "1"}, 99); err == nil {
			t.Fatal("framework edit changed workspace/admin identity")
		}
	}
	if err := svc.Insert(&dto.SysUserInsertReq{Username: "new-operator", RoleId: 2, Status: "2"}); err != nil {
		t.Fatalf("valid operator create failed: %v", err)
	}
}

func TestInitialAdministratorCannotBeDisabledDemotedOrDeleted(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysUser{Service: accountService(db)}
	p := &actions.DataPermission{DataScope: "1"}
	if err := svc.Update(&dto.SysUserUpdateReq{UserId: 1, RoleId: 2, Status: "2"}, p, 99); err == nil {
		t.Fatal("initial admin was demoted")
	}
	if err := svc.Update(&dto.SysUserUpdateReq{UserId: 1, RoleId: 1, Status: "1"}, p, 99); err == nil {
		t.Fatal("initial admin was disabled through edit")
	}
	if err := svc.UpdateStatus(&dto.UpdateSysUserStatusReq{UserId: 1, Status: "1"}, p); err == nil {
		t.Fatal("initial admin was disabled through status")
	}
	req := &dto.SysUserById{}
	req.Ids = []int{2, 1}
	if err := svc.Remove(req, p); err == nil {
		t.Fatal("bulk remove deleted initial admin")
	}
	var n int64
	db.Model(&models.SysUser{}).Where("user_id IN ?", []int{1, 2}).Count(&n)
	if n != 2 {
		t.Fatal("rejected bulk remove partially applied")
	}
}

func TestAdministratorAccountFilterIncludesOnlyValidCustomRoles(t *testing.T) {
	db := accountServiceDB(t)
	for _, row := range []struct {
		id  int
		key string
	}{
		{10, models.CustomAccountRolePrefix + "auditor"},
		{11, "editor"},
		{12, models.CustomAccountRolePrefix},
		{13, "nasubXcustomYlookalike"},
	} {
		if err := db.Create(&models.SysRole{RoleId: row.id, RoleKey: row.key, RoleName: row.key, Status: "2"}).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.SysUser{UserId: row.id, Username: row.key, RoleId: row.id, Status: "2"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := SysUser{Service: accountService(db)}
	req := &dto.SysUserGetPageReq{AccountType: "admin"}
	req.PageIndex, req.PageSize, req.UserIdOrder = 1, 20, "asc"
	var rows []models.SysUser
	var count int64
	if err := svc.GetPage(req, &actions.DataPermission{DataScope: "1"}, &rows, &count); err != nil {
		t.Fatal(err)
	}
	if count != 4 || len(rows) != 4 {
		t.Fatalf("rows=%+v count=%d, want three fixed administrators and one custom-role account", rows, count)
	}
	for _, row := range rows {
		if row.UserId != 1 && row.UserId != 2 && row.UserId != 4 && row.UserId != 10 {
			t.Fatalf("non-administrator identity leaked into account list: %+v", row)
		}
	}
	// The role constraint composes with paging, rather than filtering a page
	// after it has already been read.
	req.PageIndex, req.PageSize = 4, 1
	if err := svc.GetPage(req, &actions.DataPermission{DataScope: "1"}, &rows, &count); err != nil {
		t.Fatal(err)
	}
	if count != 4 || len(rows) != 1 || rows[0].UserId != 10 {
		t.Fatalf("custom-role page=%+v total=%d", rows, count)
	}
}

func TestAdministratorAccountsAcceptCustomRoleAssignmentWithoutChangingCredentials(t *testing.T) {
	db := accountServiceDB(t)
	for _, role := range []models.SysRole{
		{RoleId: 10, RoleKey: models.CustomAccountRolePrefix + "support", RoleName: "Support", Status: "2"},
		{RoleId: 11, RoleKey: models.CustomAccountRolePrefix + "audit", RoleName: "Audit", Status: "2"},
		{RoleId: 12, RoleKey: "legacy", RoleName: "Legacy", Status: "2"},
	} {
		if err := db.Create(&role).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := SysUser{Service: accountService(db)}
	if err := svc.Insert(&dto.SysUserInsertReq{Username: "custom-account", RoleId: 10, Status: "2"}); err != nil {
		t.Fatalf("valid custom-role create failed: %v", err)
	}
	var account models.SysUser
	if err := db.Where("username = ?", "custom-account").First(&account).Error; err != nil {
		t.Fatal(err)
	}
	if account.RoleId != 10 {
		t.Fatalf("created role=%d, want 10", account.RoleId)
	}
	originalPassword := account.Password
	p := &actions.DataPermission{DataScope: "1"}
	if err := svc.Update(&dto.SysUserUpdateReq{UserId: account.UserId, RoleId: 11, Status: "2"}, p, 99); err != nil {
		t.Fatalf("custom-to-custom role change failed: %v", err)
	}
	if err := db.First(&account, account.UserId).Error; err != nil {
		t.Fatal(err)
	}
	if account.RoleId != 11 || account.Password != originalPassword {
		t.Fatalf("role update changed credential or lost assignment: role=%d", account.RoleId)
	}
	for _, targetRole := range []int{3, 4, 12} {
		if err := svc.Update(&dto.SysUserUpdateReq{UserId: account.UserId, RoleId: targetRole, Status: "2"}, p, 99); err == nil {
			t.Fatalf("custom account accepted workspace/legacy role %d", targetRole)
		}
	}
	if err := svc.Update(&dto.SysUserUpdateReq{UserId: 3, RoleId: 10, Status: "2"}, p, 99); err == nil {
		t.Fatal("custom role detached a supplier account from its workspace identity")
	}
	if err := svc.Update(&dto.SysUserUpdateReq{UserId: 1, RoleId: 10, Status: "2"}, p, 99); err == nil {
		t.Fatal("initial super administrator was demoted to a custom role")
	}
}

func TestDisabledCustomRolesCannotReceiveAccountAssignments(t *testing.T) {
	db := accountServiceDB(t)
	if err := db.Create(&models.SysRole{RoleId: 10, RoleKey: models.CustomAccountRolePrefix + "disabled", RoleName: "Disabled", Status: "1"}).Error; err != nil {
		t.Fatal(err)
	}
	svc := SysUser{Service: accountService(db)}
	if err := svc.Insert(&dto.SysUserInsertReq{Username: "inactive-custom", RoleId: 10, Status: "2"}); err == nil {
		t.Fatal("account was created with a disabled custom role")
	}
	p := &actions.DataPermission{DataScope: "1"}
	if err := svc.Update(&dto.SysUserUpdateReq{UserId: 2, RoleId: 10, Status: "2"}, p, 99); err == nil {
		t.Fatal("existing administrator was assigned a disabled custom role")
	}
	var count int64
	if err := db.Model(&models.SysUser{}).Where("role_id = ?", 10).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatal("rejected role assignment still wrote an account")
	}
	var account models.SysUser
	if err := db.First(&account, 2).Error; err != nil {
		t.Fatal(err)
	}
	if account.RoleId != 2 || account.Status != "2" {
		t.Fatal("rejected role assignment modified the existing account")
	}
}
