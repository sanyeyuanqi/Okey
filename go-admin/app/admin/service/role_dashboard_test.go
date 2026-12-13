package service

import (
	"testing"

	"go-admin/app/admin/models"
)

func TestDashboardAccessRequiresDirectRoleMenu(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysRole{Service: accountService(db)}
	roles := []models.SysRole{
		{RoleId: 5, RoleKey: "nasub_custom_reviewer", Status: "2"},
		{RoleId: 6, RoleKey: "legacy", Status: "2"},
	}
	if err := db.Create(&roles).Error; err != nil {
		t.Fatal(err)
	}
	menus := []models.SysMenu{
		{MenuId: 9500, MenuType: "M"},
		{MenuId: 9600, MenuType: "M"},
		{MenuId: 9516, MenuType: "C", ParentId: 9500, Permission: "users:list"},
		{MenuId: 9601, MenuType: "C", ParentId: 9600, Permission: "channels:list"},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		role, page, root, otherRoot int
		wantPermission              string
	}{
		{2, 9516, 9500, 9600, "users:list"},
		{3, 9601, 9600, 9500, "channels:list"},
		{4, 9601, 9600, 9500, "channels:list"},
		{5, 9516, 9500, 9600, "users:list"},
	} {
		for _, grant := range []int{tc.page, tc.otherRoot, tc.root} {
			if err := db.Exec("INSERT INTO sys_role_menu (role_id, menu_id) VALUES (?, ?)", tc.role, grant).Error; err != nil {
				t.Fatal(err)
			}
			perms, allowed, err := svc.GetLoginPermissions(tc.role)
			if err != nil || allowed != (grant == tc.root) || len(perms) != 1 || perms[0] != tc.wantPermission {
				t.Fatalf("role %d after grant %d: permissions=%v dashboard=%t err=%v", tc.role, grant, perms, allowed, err)
			}
		}
	}
	for _, id := range []int{1, 6} {
		perms, allowed, err := svc.GetLoginPermissions(id)
		if err != nil || !allowed || len(perms) != 0 {
			t.Fatalf("role %d must retain its default dashboard: permissions=%v dashboard=%t err=%v", id, perms, allowed, err)
		}
	}
}
