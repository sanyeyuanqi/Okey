package service

import (
	"encoding/json"
	"testing"

	"go-admin/app/admin/models"
)

func TestRoleMenuLabelsIncludePageMetadata(t *testing.T) {
	db := accountServiceDB(t)
	menus := []models.SysMenu{
		{MenuId: 801, Title: "系统", MenuName: "System", MenuType: "M", Visible: "0", Sort: 10},
		{MenuId: 802, ParentId: 801, Title: "旧页面", MenuName: "Legacy", MenuType: "C", Visible: "1"},
		{MenuId: 803, ParentId: 802, Title: "修改", MenuName: "LegacyEdit", MenuType: "F", Visible: "0", Sort: 3},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	svc := SysMenu{Service: accountService(db)}
	for _, custom := range []bool{false, true} {
		tree, err := svc.SetLabel(custom)
		if err != nil {
			t.Fatal(err)
		}
		want := menus
		if custom {
			// Buttons without an explicitly allowed API are still excluded.
			want = menus[:2]
		}
		for _, menu := range want {
			if len(tree) != 1 {
				t.Fatalf("custom=%t expected menu %d, got %+v", custom, menu.MenuId, tree)
			}
			data, err := json.Marshal(tree[0])
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(data, &got); err != nil {
				t.Fatal(err)
			}
			if got["id"] != float64(menu.MenuId) || got["label"] != menu.Title || got["menuType"] != menu.MenuType ||
				got["menuName"] != menu.MenuName || got["visible"] != menu.Visible || got["sort"] != float64(menu.Sort) {
				t.Fatalf("custom=%t unexpected metadata for menu %d: %s", custom, menu.MenuId, data)
			}
			tree = tree[0].Children
		}
		if len(tree) != 0 {
			t.Fatalf("custom=%t unexpected extra permissions: %+v", custom, tree)
		}
	}
}
