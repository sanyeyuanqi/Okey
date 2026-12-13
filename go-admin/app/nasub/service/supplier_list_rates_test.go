package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

type supplierRatesQueryCounter struct {
	logger.Interface
	count int
}

func (c *supplierRatesQueryCounter) Trace(context.Context, time.Time, func() (string, int64), error) {
	c.count++
}

func TestSupplierListRatesExactlyMatchCurrentDiscountDialogAndRemainBatched(t *testing.T) {
	db := familyDB(t)
	ctx := context.Background()
	for _, owner := range []struct{ id, parent, level int }{
		{201, 9, models.LevelMaster}, {202, 9, models.LevelMaster}, {203, 201, models.LevelSub}, {204, 8, models.LevelMaster},
	} {
		seedFamilyUser(t, db, owner.id, fmt.Sprintf("rates-%d", owner.id), owner.parent)
		seedFamilyProfile(t, db, owner.id, owner.level)
	}
	for _, group := range []models.ChannelGroup{
		{Name: "OpenAI折扣", ChannelType: 1, Enabled: true, SettleRate: .9},
		{Name: "其他折扣", ChannelType: 2, Enabled: true, SettleRate: .8},
		{Name: "停用分组", ChannelType: 1, Enabled: false, SettleRate: .1},
		{Name: "删除分组", ChannelType: 1, Enabled: true, SettleRate: .2},
		{Name: "回落面额", ChannelType: 2, Enabled: true, SettleRate: 1},
	} {
		if err := db.Create(&group).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&models.ChannelGroup{}, 4).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.ChannelGroup{}).Where("id = 5").Update("settle_rate", 0).Error; err != nil {
		t.Fatal(err)
	}
	for _, apply := range []models.RateApply{
		{OwnerUserId: 9, ChannelGroupId: 1, Rate: .6, Status: models.RateApplyApproved},
		{OwnerUserId: 9, ChannelGroupId: 2, Rate: .7, Status: models.RateApplyApproved},
		{OwnerUserId: 201, ChannelGroupId: 1, Rate: .5, Status: models.RateApplyApproved},
		{OwnerUserId: 201, ChannelGroupId: 1, Rate: .75, Status: models.RateApplyApproved, Source: models.RateSourceAdmin},
		{OwnerUserId: 201, ChannelGroupId: 2, Rate: .4, Status: models.RateApplyApproved},
		{OwnerUserId: 201, ChannelGroupId: 2, Rate: 0, Status: models.RateApplyApproved},
		{OwnerUserId: 201, ChannelGroupId: 1, Rate: .01, Status: models.RateApplyPending},
		{OwnerUserId: 201, ChannelGroupId: 2, Rate: .02, Status: models.RateApplyRejected},
		{OwnerUserId: 202, ChannelGroupId: 1, Rate: .03, Status: models.RateApplyVoided},
		{OwnerUserId: 203, ChannelGroupId: 1, Rate: .25, Status: models.RateApplyApproved},
		{OwnerUserId: 201, ChannelGroupId: 3, Rate: .04, Status: models.RateApplyApproved},
		{OwnerUserId: 201, ChannelGroupId: 4, Rate: .05, Status: models.RateApplyApproved},
	} {
		if err := db.Create(&apply).Error; err != nil {
			t.Fatal(err)
		}
	}
	deleted := models.RateApply{OwnerUserId: 201, ChannelGroupId: 1, Rate: .06, Status: models.RateApplyApproved}
	if err := db.Create(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	counter := &supplierRatesQueryCounter{Interface: logger.Discard}
	svc := &Suppliers{}
	svc.Orm = db.Session(&gorm.Session{Logger: counter})
	list := []dto.SupplierView{{UserId: 201}, {UserId: 202}, {UserId: 203}}
	if err := svc.PopulateSupplierRates(ctx, channels.Caller{AllData: true}, list); err != nil {
		t.Fatal(err)
	}
	if counter.count != 3 {
		t.Fatalf("loading three supplier panoramas took %d queries, want 3", counter.count)
	}
	dialog := &RateApplies{}
	dialog.Orm = db
	for _, supplier := range list {
		var panorama []dto.UserRateGroupRow
		if err := dialog.UserGroups(ctx, channels.Caller{AllData: true}, supplier.UserId, &panorama); err != nil {
			t.Fatal(err)
		}
		if supplier.Rates == nil || len(*supplier.Rates) != 3 || len(*supplier.Rates) != len(panorama) {
			t.Fatal("supplier row does not contain exactly the dialog's enabled groups")
		}
		for i, compact := range *supplier.Rates {
			if compact.GroupId != panorama[i].GroupId || compact.GroupName != panorama[i].GroupName || compact.Rate != panorama[i].Rate {
				t.Fatalf("supplier %d group %d differs from its discount dialog", supplier.UserId, compact.GroupId)
			}
		}
	}
	if (*list[0].Rates)[0].Rate != .75 || (*list[0].Rates)[1].Rate != .7 || (*list[0].Rates)[2].Rate != 1 ||
		(*list[1].Rates)[0].Rate != .6 || (*list[2].Rates)[0].Rate != .25 {
		t.Fatal("latest approved / family / face-value precedence changed")
	}
	counter.count = 0
	if err := svc.PopulateSupplierRates(ctx, channels.Caller{UserID: 9}, list[:1]); err != nil || counter.count != 3 {
		t.Fatalf("one supplier should also use 3 queries: %d, %v", counter.count, err)
	}
	for _, foreign := range []int{203, 204, 999} {
		rows := []dto.SupplierView{{UserId: foreign}}
		if err := svc.PopulateSupplierRates(ctx, channels.Caller{UserID: 9}, rows); err == nil || rows[0].Rates != nil {
			t.Fatal("batch rates crossed creator scope or accepted a missing supplier")
		}
	}
	if err := db.Delete(&adminmodels.SysUser{}, 204).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.PopulateSupplierRates(ctx, channels.Caller{AllData: true}, []dto.SupplierView{{UserId: 204}}); err == nil {
		t.Fatal("deleted account still returned embedded rates")
	}
}

func TestSupplierListRatesOptInShapeAndFailures(t *testing.T) {
	db := familyDB(t)
	seedFamilyUser(t, db, 201, "empty-rates", 9)
	seedFamilyProfile(t, db, 201, models.LevelMaster)
	svc := &Suppliers{}
	svc.Orm = db
	list := []dto.SupplierView{{UserId: 201}}
	raw, err := json.Marshal(list[0])
	if err != nil || strings.Contains(string(raw), `"rates"`) {
		t.Fatal("legacy supplier rows started returning unrequested rates")
	}
	if err := svc.PopulateSupplierRates(context.Background(), channels.Caller{UserID: 9}, list); err != nil {
		t.Fatal(err)
	}
	raw, err = json.Marshal(list[0])
	if err != nil || !strings.Contains(string(raw), `"rates":[]`) {
		t.Fatal("opt-in no-enabled-groups must be an explicit empty array")
	}
	const callback = "test:rates_read_failure"
	if err := db.Callback().Query().Before("gorm:query").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "nasub_channel_group" {
			tx.AddError(errors.New("group read unavailable"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Query().Remove(callback) })
	list[0].Rates = nil
	if err := svc.PopulateSupplierRates(context.Background(), channels.Caller{UserID: 9}, list); err == nil || list[0].Rates != nil {
		t.Fatal("a failed rate read fabricated a fallback or empty result")
	}
}
