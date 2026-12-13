package service

import (
	"slices"
	"testing"

	"go-admin/app/admin/models"
	"go-admin/app/admin/service/dto"
)

func TestPageGrantUpdates(t *testing.T) {
	db, service, cb := customRoleTestService(t)
	menus := []models.SysMenu{
		{MenuId: 9500, MenuType: "M", Visible: "0"},
		{MenuId: 3, MenuType: "C", ParentId: 9500, Visible: "1"},
		{MenuId: 501, MenuType: "C", ParentId: 9500, Visible: "0"},
		{MenuId: 502, MenuType: "F", ParentId: 501, Visible: "0"},
		{MenuId: 503, MenuType: "F", ParentId: 501, Visible: "0"},
		{MenuId: 504, MenuType: "C", ParentId: 9500, Visible: "0"},
		{MenuId: 505, MenuType: "F", ParentId: 504, Visible: "0", Permission: "test:account:edit"},
		{MenuId: 506, MenuType: "C", ParentId: 9500, Visible: "0"},
		{MenuId: 507, MenuType: "F", ParentId: 506, Visible: "0"},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	// Hidden compatibility page, partial grants and a legacy button-only grant.
	if err := replaceAccountRoleMenus(db, 2, []int{3, 501, 502, 507}); err != nil {
		t.Fatal(err)
	}
	save := func(pages []int, want ...int) {
		t.Helper()
		req := dto.SysRoleUpdateReq{RoleId: 2, RoleKey: "ops", PageIds: pages, DataScope: "5"}
		if err := service.Update(&req, cb); err != nil {
			t.Fatal(err)
		}
		got, err := service.GetRoleMenuId(2)
		slices.Sort(got)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("pages %v produced %v, %v; want %v", pages, got, err, want)
		}
	}
	save([]int{501, 506}, 3, 501, 502, 507)
	save([]int{501, 504, 506}, 3, 501, 502, 504, 505, 507)
	save([]int{504, 9500}, 3, 504, 505, 9500)
	for _, invalid := range []int{3, 505, 999} {
		if err := service.Update(&dto.SysRoleUpdateReq{RoleId: 2, PageIds: []int{invalid}}, cb); err == nil {
			t.Fatalf("accepted hidden, button or unknown page %d", invalid)
		}
	}
	save([]int{}, 3)
}

func TestPageGrantsStayInRoleDomain(t *testing.T) {
	db, svc, cb := customRoleTestService(t)
	menus := []models.SysMenu{
		{MenuId: 9500, MenuType: "M", Visible: "0"},
		{MenuId: 501, MenuType: "C", ParentId: 9500, Visible: "0"},
		{MenuId: 502, MenuType: "F", ParentId: 501, Visible: "0", SysApi: []models.SysApi{{Path: "/api/v1/sys-user", Action: "POST"}}},
		{MenuId: 9600, MenuType: "M", Visible: "0"},
		{MenuId: 9610, MenuType: "C", ParentId: 9600, Paths: "/0/9600/9610", Visible: "0"},
		{MenuId: 9631, MenuType: "M", Visible: "0"},
		{MenuId: 9620, MenuType: "C", ParentId: 9631, Paths: "/0/9631/9620", Visible: "0"},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]int{{1, 501}, {2, 9610}, {3, 501}, {4, 9620}, {4, 9500}} {
		if err := svc.Update(&dto.SysRoleUpdateReq{RoleId: pair[0], PageIds: []int{pair[1]}}, cb); err == nil {
			t.Fatalf("role %d could select page %d", pair[0], pair[1])
		}
	}
	for _, pair := range [][2]int{{3, 9620}, {4, 9610}} {
		if err := svc.Update(&dto.SysRoleUpdateReq{RoleId: pair[0], PageIds: []int{pair[1]}}, cb); err != nil {
			t.Fatal(err)
		}
	}
	custom := createTestCustomRole(t, svc, "reviewer")
	req := customRoleUpdate(custom, "reviewer", nil, 1)
	req.PageIds = []int{501}
	if err := svc.Update(req, cb); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.GetRoleMenuId(custom.RoleId); err != nil || !slices.Equal(got, []int{501}) {
		t.Fatalf("custom role gained restricted button grants: %v, %v", got, err)
	}
}

func TestPageChangesKeepBuiltInPagesUsableWithoutLegacyBindings(t *testing.T) {
	db, svc, cb := customRoleTestService(t)
	menus := []models.SysMenu{
		{MenuId: 9500, MenuType: "M", Visible: "0"},
		{MenuId: 3, MenuName: "SysUserManage", MenuType: "C", Visible: "1", ParentId: 9500},
		{MenuId: 43, MenuType: "F", ParentId: 3},
		{MenuId: 9701, MenuName: "SysAdminAccounts", MenuType: "C", Visible: "0", ParentId: 9500},
		{MenuId: 9528, MenuName: "NaSubTypeModels", MenuType: "C", Visible: "0", ParentId: 9500},
		{MenuId: 9529, MenuName: "NaSubTypeModelsEdit", MenuType: "F", ParentId: 9528},
		{MenuId: 9600, MenuType: "M", Visible: "0"},
		{MenuId: 9631, MenuType: "M", Visible: "0"},
		{MenuId: 9620, MenuName: "NaSubPortalSubs", MenuType: "C", Visible: "0", ParentId: 9631, Paths: "/0/9631/9620"},
		{MenuId: 9621, MenuName: "NaSubPortalSubsManage", MenuType: "F", ParentId: 9620, Paths: "/0/9631/9620/9621"},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	save := func(role int, pages []int) {
		t.Helper()
		if err := svc.Update(&dto.SysRoleUpdateReq{RoleId: role, PageIds: pages}, cb); err != nil {
			t.Fatal(err)
		}
	}
	assertPolicy := func(role, path, method string, allowed bool) {
		t.Helper()
		if ok, err := cb.Enforce(role, path, method); err != nil || ok != allowed {
			t.Fatalf("role %s %s %s: %v %v", role, method, path, ok, err)
		}
	}
	if err := replaceAccountRoleMenus(db, 2, []int{3, 43, 9701}); err != nil {
		t.Fatal(err)
	}
	save(2, []int{9528})
	if got, err := svc.GetRoleMenuId(2); err != nil || !slices.Equal(got, []int{9528, 9529}) {
		t.Fatalf("admin alias still enabled: %v %v", got, err)
	}
	assertPolicy("ops", "/api/v1/nasub/type-models", "GET", true)
	assertPolicy("ops", "/api/v1/nasub/type-models/:channel_type", "PUT", true)
	save(3, []int{9620, 9600})
	save(3, []int{9620})
	assertPolicy("nasub_portal", "/api/v1/nasub/portal/subs", "GET", true)
	assertPolicy("nasub_portal", "/api/v1/nasub/portal/subs", "POST", true)
	assertPolicy("nasub_portal", "/api/v1/nasub/portal/subs/:id", "PUT", true)
	save(3, []int{})
	assertPolicy("nasub_portal", "/api/v1/nasub/portal/subs", "GET", false)
	assertPolicy("nasub_portal", "/api/v1/nasub/portal/subs", "POST", false)
}
