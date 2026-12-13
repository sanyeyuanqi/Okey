package service

import (
	"context"
	"testing"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func TestSupplierParentOptionsExcludeDeletedUsersWithoutHidingDisabledSuppliers(t *testing.T) {
	db := familyDB(t)
	for _, id := range []int{201, 202, 203, 204} {
		seedFamilyUser(t, db, id, "supplier-list-"+string(rune('a'+id-201)), 7)
		seedFamilyProfile(t, db, id, models.LevelMaster)
	}
	if err := db.Model(&adminmodels.SysUser{}).Where("user_id = ?", 202).Update("status", "1").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&adminmodels.SysUser{}, 203).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&adminmodels.SysUser{}).Where("user_id = ?", 204).Update("create_by", 8).Error; err != nil {
		t.Fatal(err)
	}
	svc := &Suppliers{}
	svc.Orm = db
	for _, tc := range []struct {
		name   string
		caller channels.Caller
		want   int
	}{
		{name: "all data", caller: channels.Caller{UserID: 7, AllData: true}, want: 3},
		{name: "own data", caller: channels.Caller{UserID: 7}, want: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var list []dto.SupplierView
			var count int64
			if err := svc.List(context.Background(), tc.caller, dto.SuppliersGetPageReq{Level: models.LevelMaster}, &list, &count); err != nil {
				t.Fatal(err)
			}
			if len(list) != tc.want || count != int64(tc.want) {
				t.Fatalf("rows/count = %d/%d, want %d", len(list), count, tc.want)
			}
			seenDisabled := false
			for _, item := range list {
				if item.UserId == 203 {
					t.Fatal("deleted supplier remained selectable")
				}
				seenDisabled = seenDisabled || item.UserId == 202 && item.Status == "1"
			}
			if !seenDisabled {
				t.Fatal("soft-delete filtering unexpectedly hid disabled suppliers")
			}
		})
	}
}
