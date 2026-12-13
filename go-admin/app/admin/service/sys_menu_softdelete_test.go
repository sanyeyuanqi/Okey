package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/admin/models"
)

// getByRoleName used to serve "admin" from a bare query whose where clause
// carried "deleted_at is null". GORM adds that condition itself for a model
// with a DeletedAt field, so the clause was a duplicate — and one written in
// terms of a column being null, which stops being true the moment the column
// stops being nullable. The admin branch is gone entirely (menus come from
// sys_role_menu like every other role), so this now pins the same behaviour
// through the role path: an associated-but-soft-deleted menu must not leak.
func TestSoftDeletedMenusAreNotReturned(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.AutoMigrate(&models.SysMenu{}, &models.SysRole{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	live := models.SysMenu{MenuName: "live", MenuType: "M"}
	gone := models.SysMenu{MenuName: "gone", MenuType: "M"}
	if err := db.Create(&live).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := db.Create(&gone).Error; err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := db.Delete(&gone).Error; err != nil {
		t.Fatalf("delete: %v", err)
	}

	role := models.SysRole{RoleName: "admin", RoleKey: "admin"}
	if err := db.Create(&role).Error; err != nil {
		t.Fatalf("create role: %v", err)
	}
	// Direct join rows rather than the Association API: Append would try to
	// save the already-soft-deleted row and panic on it.
	for _, m := range []models.SysMenu{live, gone} {
		if err := db.Exec("INSERT INTO sys_role_menu (role_id, menu_id) VALUES (?, ?)",
			role.RoleId, m.MenuId).Error; err != nil {
			t.Fatalf("grant menu %d: %v", m.MenuId, err)
		}
	}

	// Through getByRoleName rather than a copy of its query: a test that
	// reissues the statement passes whether or not the production line still
	// says what it is supposed to, which is what the first version of this
	// test did.
	e := &SysMenu{}
	e.Orm = db
	got, err := e.getByRoleName("admin")
	if err != nil {
		t.Fatalf("getByRoleName: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("got %d rows, want 1", len(got))
	}
	if got[0].MenuName != "live" {
		t.Errorf("got %q, want the row that was not deleted", got[0].MenuName)
	}
}

func TestRoleMenuLabelsKeepFolderPageAndActionTypes(t *testing.T) {
	db := accountServiceDB(t)
	menus := []models.SysMenu{
		{MenuId: 9101, Title: "日志目录", MenuType: "M"},
		{MenuId: 9102, Title: "日志页面", MenuType: "C", ParentId: 9101},
		{MenuId: 9103, Title: "导出日志", MenuType: "F", ParentId: 9102},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}

	svc := SysMenu{Service: accountService(db)}
	tree, err := svc.SetLabel(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 1 || tree[0].MenuType != "M" || len(tree[0].Children) != 1 {
		t.Fatalf("expected one directory with one page, got %+v", tree)
	}
	page := tree[0].Children[0]
	if page.MenuType != "C" || len(page.Children) != 1 || page.Children[0].MenuType != "F" {
		t.Fatalf("expected one page with one action, got %+v", page)
	}
}
