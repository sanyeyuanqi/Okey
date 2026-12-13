package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"testing"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func TestSupplierListKeywordStatusAndExistingFiltersComposeWithinScope(t *testing.T) {
	db := familyDB(t)
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.SupplierGroupMember{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		id, by, level              int
		username, nickname, status string
	}{
		{201, 7, models.LevelMaster, "alpha", "北区", "2"},
		{202, 7, models.LevelMaster, "beta201", "南区", "1"},
		{203, 8, models.LevelMaster, "alpha-foreign", "北区", "2"},
		{204, 7, models.LevelSub, "child", "北区子账号", "2"},
	} {
		seedFamilyUser(t, db, row.id, row.username, row.by)
		seedFamilyProfile(t, db, row.id, row.level)
		if err := db.Model(&adminmodels.SysUser{}).Where("user_id = ?", row.id).
			Updates(map[string]any{"nick_name": row.nickname, "status": row.status}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.SupplierGroup{Id: 11, Name: "分组一"}).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{201, 203} {
		if err := db.Create(&models.SupplierGroupMember{UserID: id, GroupID: 11}).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := &Suppliers{}
	svc.Orm = db
	for _, tc := range []struct {
		name  string
		query dto.SuppliersGetPageReq
		want  []int
	}{
		{name: "exact id or fuzzy text", query: dto.SuppliersGetPageReq{Keyword: " 201 "}, want: []int{201, 202}},
		{name: "nickname text", query: dto.SuppliersGetPageReq{Keyword: "北区"}, want: []int{201, 204}},
		{name: "username text", query: dto.SuppliersGetPageReq{Keyword: "alpha"}, want: []int{201}},
		{name: "enabled tier", query: dto.SuppliersGetPageReq{Keyword: "北区", Status: "2", Level: models.LevelMaster}, want: []int{201}},
		{name: "disabled", query: dto.SuppliersGetPageReq{Status: "1"}, want: []int{202}},
		{name: "old username and nickname filters", query: dto.SuppliersGetPageReq{Keyword: "北区", Username: "alpha", NickName: "北", Level: models.LevelMaster}, want: []int{201}},
		{name: "contradictory filters remain and", query: dto.SuppliersGetPageReq{Keyword: "201", Username: "child"}},
		{name: "numeric keyword cannot escape scope", query: dto.SuppliersGetPageReq{Keyword: "203"}},
		{name: "no integer overflow", query: dto.SuppliersGetPageReq{Keyword: "999999999999999999999999999999"}},
		{name: "group preserves scope", query: dto.SuppliersGetPageReq{SupplierGroupID: 11}, want: []int{201}},
		{name: "unassigned", query: dto.SuppliersGetPageReq{SupplierGroupID: -1}, want: []int{202, 204}},
		{name: "group and other filters compose", query: dto.SuppliersGetPageReq{SupplierGroupID: 11, Status: "1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var list []dto.SupplierView
			var count int64
			if err := svc.List(context.Background(), channels.Caller{UserID: 7}, tc.query, &list, &count); err != nil {
				t.Fatal(err)
			}
			if len(list) != len(tc.want) || count != int64(len(tc.want)) {
				t.Fatalf("rows/count = %d/%d, want %v", len(list), count, tc.want)
			}
			for i, row := range list {
				if row.UserId != tc.want[i] {
					t.Fatalf("unexpected account %d, want %v", row.UserId, tc.want)
				}
			}
		})
	}
	for _, status := range []string{"0", "3", "enabled"} {
		err := svc.List(context.Background(), channels.Caller{UserID: 7}, dto.SuppliersGetPageReq{Status: status}, &[]dto.SupplierView{}, new(int64))
		var validation ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("invalid status %q did not return ValidationError: %v", status, err)
		}
	}
	var page []dto.SupplierView
	var count int64
	q := dto.SuppliersGetPageReq{Keyword: "北区"}
	q.PageSize, q.PageIndex = 1, 2
	if err := svc.List(context.Background(), channels.Caller{UserID: 7}, q, &page, &count); err != nil || count != 2 || len(page) != 1 || page[0].UserId != 204 {
		t.Fatalf("filtered pagination = %+v/%d: %v", page, count, err)
	}
}

func TestSupplierListOptInStatsUseFrozenFamilyBillsAndActualChannels(t *testing.T) {
	db := familyDB(t)
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.SupplierGroupMember{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.SupplierGroup{Id: 11, Name: "展示组"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.SupplierGroupMember{UserID: 201, GroupID: 11}).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ id, by, level int }{
		{201, 7, models.LevelMaster}, {202, 201, models.LevelSub},
		{203, 201, models.LevelSub}, {204, 201, models.LevelSub},
		{205, 8, models.LevelMaster}, {206, 7, models.LevelMaster},
	} {
		seedFamilyUser(t, db, row.id, fmt.Sprintf("stats-%d", row.id), row.by)
		seedFamilyProfile(t, db, row.id, row.level)
	}
	if err := db.Model(&adminmodels.SysUser{}).Where("user_id = 203").Update("status", "1").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&adminmodels.SysUser{}, 204).Error; err != nil {
		t.Fatal(err)
	}
	for i, owner := range []int{201, 202, 202, 203, 204, 201, 205} {
		seedFamilyChannel(t, db, 301+i, owner, 999999)
	}
	if err := db.Model(&models.Channel{}).Where("id = 304").Update("want_status", 2).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&models.Channel{}, 306).Error; err != nil {
		t.Fatal(err)
	}
	for i, owner := range []int{201, 201, 202} {
		if err := db.Create(&models.Supply{Id: 401 + i, OwnerUserId: owner}).Error; err != nil {
			t.Fatal(err)
		}
	}
	bills := []models.SettleBill{
		{OwnerUserId: 201, SupplyId: 401, BillDate: "2026-01-01", FaceUsd: 10, PayableUsd: 5, Status: models.BillSettled},
		{OwnerUserId: 202, SupplyId: 403, BillDate: "2026-01-01", FaceUsd: 20, PayableUsd: 4, Status: models.BillUnsettled},
		{OwnerUserId: 203, SupplyId: 404, BillDate: "2026-01-01", FaceUsd: 30, PayableUsd: 12, Status: models.BillSettled},
		{OwnerUserId: 204, SupplyId: 405, BillDate: "2026-01-01", FaceUsd: 40, PayableUsd: 8, Status: models.BillSettled},
		{OwnerUserId: 201, SupplyId: 406, BillDate: "2026-01-01", FaceUsd: 1000, PayableUsd: 1000, Status: models.BillRolled},
		{OwnerUserId: 201, SupplyId: 407, BillDate: "2026-01-01", FaceUsd: 1000, PayableUsd: 1000, Status: models.BillSettled},
		{OwnerUserId: 205, SupplyId: 408, BillDate: "2026-01-01", FaceUsd: 500, PayableUsd: 500, Status: models.BillSettled},
		{OwnerUserId: 201, SupplyId: 0, ChannelId: 301, BillDate: "2025-01-01", FaceUsd: 7, PayableUsd: 3.5, Status: models.BillSettled},
	}
	for i := range bills {
		if err := db.Create(&bills[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&bills[5]).Error; err != nil {
		t.Fatal(err)
	}
	svc := &Suppliers{}
	svc.Orm = db
	query := dto.SuppliersGetPageReq{IncludeStats: true, Level: models.LevelMaster}
	var list []dto.SupplierView
	var count int64
	if err := svc.List(context.Background(), channels.Caller{UserID: 7}, query, &list, &count); err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || count != 2 {
		t.Fatalf("list leaked another scope or child row: %+v, %d", list, count)
	}
	parent := list[0]
	if parent.SupplierGroupID == nil || *parent.SupplierGroupID != 11 || parent.SupplierGroupName == nil || *parent.SupplierGroupName != "展示组" {
		t.Fatalf("supplier grouping was not returned: %+v", parent)
	}
	if parent.UserId != 201 || parent.Channels != 3 || parent.SubAccountCount == nil || *parent.SubAccountCount != 2 || parent.ChannelCount == nil || *parent.ChannelCount != 5 {
		t.Fatalf("family counts incorrect: %+v", parent)
	}
	if parent.FrozenFaceUSD == nil || *parent.FrozenFaceUSD != 107 || parent.SettledPayableUSD == nil || math.Abs(*parent.SettledPayableUSD-28.5) > 1e-9 {
		t.Fatalf("frozen totals must ignore live snapshots, rolled/deleted bills, and unrelated families: %+v", parent)
	}
	zero := list[1]
	if zero.SupplierGroupID == nil || *zero.SupplierGroupID != 0 || zero.SupplierGroupName == nil || *zero.SupplierGroupName != "" {
		t.Fatalf("unassigned grouping must be explicit: %+v", zero)
	}
	if zero.SubAccountCount == nil || *zero.SubAccountCount != 0 || zero.ChannelCount == nil || *zero.ChannelCount != 0 || zero.FrozenFaceUSD == nil || *zero.FrozenFaceUSD != 0 || zero.SettledPayableUSD == nil || *zero.SettledPayableUSD != 0 {
		t.Fatalf("known zero stats must be explicit: %+v", zero)
	}
	query.IncludeStats = false
	if err := svc.List(context.Background(), channels.Caller{UserID: 7}, query, &list, &count); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(list[0])
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"subAccountCount", "channelCount", "frozenFaceUsd", "settledPayableUsd", "supplierGroupId", "supplierGroupName"} {
		if _, exists := fields[key]; exists {
			t.Fatalf("legacy list unexpectedly included opt-in field %s", key)
		}
	}
	if err := db.Migrator().DropTable(&models.SettleBill{}); err != nil {
		t.Fatal(err)
	}
	if err := svc.List(context.Background(), channels.Caller{UserID: 7}, query, &list, &count); err != nil {
		t.Fatalf("legacy list began querying frozen bills: %v", err)
	}
	query.IncludeStats = true
	if err := svc.List(context.Background(), channels.Caller{UserID: 7}, query, &list, &count); err == nil {
		t.Fatal("failed ledger read silently became zero statistics")
	}
}
