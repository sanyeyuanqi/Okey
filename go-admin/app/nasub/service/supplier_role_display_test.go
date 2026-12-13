package service

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func TestSupplierListDisplaysActualAccountNamesAndAssignedRoleWithoutChangingScope(t *testing.T) {
	db := familyDB(t)
	roles := []adminmodels.SysRole{
		{RoleKey: models.RoleKeyPortal, RoleName: "合作方权限", Status: "2"},
		{RoleKey: "ops", RoleName: "运营权限", Status: "1"},
		{RoleKey: models.RoleKeyPortalSub, RoleName: "子账户权限", Status: "2"},
		{RoleKey: models.RoleKeyPortalMaster, RoleName: "已删除的历史权限", Status: "2"},
	}
	for i := range roles {
		if err := db.Create(&roles[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, seed := range []struct{ id, by, level, role int }{
		{201, 7, models.LevelMaster, roles[0].RoleId},
		// A mismatched legacy identity must show its actual assignment, not a
		// label inferred from profile.level. Displaying it grants no new rights.
		{202, 7, models.LevelMaster, roles[1].RoleId},
		{203, 201, models.LevelSub, roles[2].RoleId},
		{204, 7, models.LevelMaster, 999},
		{205, 8, models.LevelMaster, roles[0].RoleId},
		{206, 7, models.LevelMaster, roles[0].RoleId},
		{207, 7, models.LevelSupplier, roles[3].RoleId},
	} {
		seedFamilyUser(t, db, seed.id, fmt.Sprintf("login-%d", seed.id), seed.by)
		seedFamilyProfile(t, db, seed.id, seed.level)
		if err := db.Model(&adminmodels.SysUser{}).Where("user_id = ?", seed.id).
			Updates(map[string]any{"role_id": seed.role, "nick_name": fmt.Sprintf("显示名-%d", seed.id)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&adminmodels.SysRole{}, roles[3].RoleId).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&adminmodels.SysUser{}, 206).Error; err != nil {
		t.Fatal(err)
	}
	var before []adminmodels.SysUser
	if err := db.Unscoped().Order("user_id").Find(&before).Error; err != nil {
		t.Fatal(err)
	}
	svc := &Suppliers{}
	svc.Orm = db
	var rows []dto.SupplierView
	var count int64
	if err := svc.List(context.Background(), channels.Caller{UserID: 7}, dto.SuppliersGetPageReq{}, &rows, &count); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 || count != 4 {
		t.Fatalf("role projection changed scoped rows/count: rows=%d count=%d", len(rows), count)
	}
	byID := make(map[int]dto.SupplierView, len(rows))
	for _, row := range rows {
		byID[row.UserId] = row
		if row.Username != fmt.Sprintf("login-%d", row.UserId) || row.NickName != fmt.Sprintf("显示名-%d", row.UserId) {
			t.Fatalf("username and nickname were conflated: id=%d username=%q nickname=%q", row.UserId, row.Username, row.NickName)
		}
	}
	for _, tc := range []struct {
		id, role  int
		key, name string
	}{
		{201, roles[0].RoleId, roles[0].RoleKey, roles[0].RoleName},
		{202, roles[1].RoleId, roles[1].RoleKey, roles[1].RoleName},
		{204, 999, "", ""},
		{207, roles[3].RoleId, "", ""},
	} {
		row := byID[tc.id]
		if row.RoleId != tc.role || row.RoleKey != tc.key || row.RoleName != tc.name {
			t.Fatalf("actual/unknown role metadata incorrect: id=%d roleId=%d key=%q name=%q", row.UserId, row.RoleId, row.RoleKey, row.RoleName)
		}
	}
	// The shared portal sub-account projection follows the same real assignment.
	var children []dto.SupplierView
	if err := svc.ListSubSuppliers(context.Background(), 201, dto.SubSuppliersGetPageReq{}, &children, &count); err != nil || len(children) != 1 || count != 1 {
		t.Fatalf("own sub-account list changed: count=%d rows=%d err=%v", count, len(children), err)
	}
	child := children[0]
	if child.UserId != 203 || child.RoleId != roles[2].RoleId || child.RoleKey != roles[2].RoleKey || child.RoleName != roles[2].RoleName {
		t.Fatalf("sub-account list did not return its actual role: %+v", child)
	}
	raw, err := json.Marshal(byID[201])
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil || wire["username"] != "login-201" || wire["nickName"] != "显示名-201" || wire["roleId"] != float64(roles[0].RoleId) || wire["roleKey"] != roles[0].RoleKey || wire["roleName"] != roles[0].RoleName {
		t.Fatalf("supplier JSON field contract changed: %s / %v", raw, err)
	}
	var after []adminmodels.SysUser
	if err := db.Unscoped().Order("user_id").Find(&after).Error; err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatal("list projection changed existing account data")
	}
}
