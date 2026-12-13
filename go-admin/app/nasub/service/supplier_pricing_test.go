package service

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func TestSupplierListGroupQuoteRatesUseWinningCurrentModelQuotes(t *testing.T) {
	db := familyDB(t)
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.SupplierGroupMember{}, &models.ModelQuote{}); err != nil {
		t.Fatal(err)
	}
	for _, g := range []models.SupplierGroup{{Id: 11, Name: "multiple"}, {Id: 12, Name: "single"}, {Id: 13, Name: "empty"}} {
		if err := db.Create(&g).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, groupID := range []int{11, 11, 12, 13, 0} {
		userID := i + 1
		seedFamilyUser(t, db, userID, fmt.Sprintf("supplier-%d", userID), 100)
		seedFamilyProfile(t, db, userID, models.LevelMaster)
		if groupID > 0 {
			if err := db.Create(&models.SupplierGroupMember{UserID: userID, GroupID: groupID}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	now := time.Now().UTC()
	today := now.Format(pricingDate)
	yesterday := now.AddDate(0, 0, -1).Format(pricingDate)
	tomorrow := now.AddDate(0, 0, 1).Format(pricingDate)
	tiers := []models.QuoteTier{{FromAmount: 0, Rate: 4}, {FromAmount: 1000.25, Rate: 3.5}}
	quotes := []models.ModelQuote{
		{GroupID: 11, ChannelType: 2, Model: "*", PriceUnit: models.QuoteUnitCNYPerUSD, EffectiveFrom: today, Rate: 6},
		{GroupID: 11, ChannelType: 2, Model: "*", PriceUnit: models.QuoteUnitCNYPerUSD, PriceMode: models.QuoteModeTiered, Tiers: tiers, EffectiveFrom: today, EffectiveTo: &today, Rate: 4},
		{GroupID: 11, ChannelType: 1, Model: "model", EffectiveFrom: yesterday, Rate: .1},
		{GroupID: 11, ChannelType: 1, Model: "model", EffectiveFrom: today, Rate: .9},
		{GroupID: 11, ChannelType: 1, Model: "model", EffectiveFrom: today, EffectiveTo: &today, Rate: .4},
		{GroupID: 11, ChannelType: 2, Model: "model", EffectiveFrom: today, Rate: .7},
		{GroupID: 11, ChannelType: 1, Model: "*", EffectiveFrom: yesterday, Rate: .8},
		{GroupID: 11, ChannelType: 1, Model: "*", EffectiveFrom: tomorrow, Rate: .95},
		{GroupID: 11, ChannelType: 2, Model: "expired", EffectiveFrom: yesterday, EffectiveTo: &yesterday, Rate: .01},
		{GroupID: 11, ChannelType: 3, Model: "*", EffectiveFrom: yesterday, EffectiveTo: &yesterday, Rate: .01},
		{GroupID: 12, ChannelType: 1, Model: "single", EffectiveFrom: today, Rate: .75},
	}
	if err := db.Create(&quotes).Error; err != nil {
		t.Fatal(err)
	}
	s := Suppliers{}
	s.Orm = db
	req := dto.SuppliersGetPageReq{IncludeGroupQuoteRates: true}
	var rows []dto.SupplierView
	var count int64
	if err := s.List(context.Background(), channels.Caller{UserID: 100}, req, &rows, &count); err != nil {
		t.Fatal(err)
	}
	if count != 5 || len(rows) != 5 {
		t.Fatalf("rows/count = %d/%d, want 5/5", len(rows), count)
	}
	for i, want := range []*dto.GroupQuoteRates{{MinRate: .4, MaxRate: .8}, {MinRate: .4, MaxRate: .8}, {MinRate: .75, MaxRate: .75}, nil, nil} {
		if got := rows[i].GroupQuoteRates; !reflect.DeepEqual(got, want) {
			t.Fatalf("supplier %d: got %+v, want %+v", rows[i].UserId, got, want)
		}
	}
	defaults := []dto.GroupDefaultQuote{
		{ChannelType: 1, PriceUnit: models.QuoteUnitDiscount, PriceMode: models.QuoteModeFlat, Rate: .8},
		{ChannelType: 2, PriceUnit: models.QuoteUnitCNYPerUSD, PriceMode: models.QuoteModeTiered, Rate: 4, Tiers: tiers},
	}
	for i, want := range [][]dto.GroupDefaultQuote{defaults, defaults, nil, nil, nil} {
		if got := rows[i].GroupDefaultQuotes; !reflect.DeepEqual(got, want) {
			t.Fatalf("supplier %d: default quotes = %+v, want %+v", rows[i].UserId, got, want)
		}
	}
}

func TestSupplierPricingRecordsGroupChangesAndQuoteVersions(t *testing.T) {
	ctx := context.Background()
	db := familyDB(t)
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.SupplierGroupMember{}, &models.SupplierGroupChange{},
		&models.ModelQuote{}, &models.ModelQuoteHistory{}); err != nil {
		t.Fatal(err)
	}
	s := SupplierPricing{DB: db}
	group, err := s.SaveGroup(ctx, 0, " 合作商 ")
	if err != nil || group.Name != "合作商" || group.Id <= 0 {
		t.Fatalf("group = %+v, err = %v", group, err)
	}
	if _, err := s.SaveGroup(ctx, 0, group.Name); err == nil {
		t.Fatal("duplicate supplier group was accepted")
	}
	seedFamilyUser(t, db, 21, "supplier", 9)
	seedFamilyProfile(t, db, 21, models.LevelMaster)
	seedFamilyUser(t, db, 22, "child", 21)
	seedFamilyProfile(t, db, 22, models.LevelSub)
	caller := channels.Caller{UserID: 9}
	if err := s.AssignGroup(ctx, channels.Caller{UserID: 10}, 21, group.Id); err == nil {
		t.Fatal("unrelated admin assigned the supplier")
	}
	if err := s.AssignGroup(ctx, channels.Caller{AllData: true}, 22, group.Id); err == nil {
		t.Fatal("the child account must inherit its supplier's group")
	}
	for _, id := range []int{group.Id, group.Id, 0, group.Id} {
		if err := s.AssignGroup(ctx, caller, 21, id); err != nil {
			t.Fatal(err)
		}
	}
	groups, err := s.Groups(ctx, caller)
	if err != nil || len(groups) != 1 || groups[0].SupplierCount != 1 {
		t.Fatalf("group membership = %+v, err = %v", groups, err)
	}
	var changes []models.SupplierGroupChange
	if err := db.Order("id").Find(&changes).Error; err != nil || len(changes) != 3 ||
		changes[0].GroupID != group.Id || changes[1].GroupID != 0 || changes[2].GroupID != group.Id {
		t.Fatalf("group changes = %+v, err = %v", changes, err)
	}

	now := time.Now().UTC()
	today, tomorrow := now.Format(pricingDate), now.AddDate(0, 0, 1).Format(pricingDate)
	base := models.ModelQuote{GroupID: group.Id, ChannelType: 1, Model: "gpt-example", Rate: .8, EffectiveFrom: today}
	old, err := s.CreateQuote(ctx, base, "finance")
	if err != nil {
		t.Fatal(err)
	}
	base.Rate, base.EffectiveFrom = .75, tomorrow
	newer, err := s.CreateQuote(ctx, base, "finance")
	if err != nil || newer.Id == old.Id {
		t.Fatalf("new quote = %+v, err = %v", newer, err)
	}
	if err := s.ChangeEndDate(ctx, old.Id, &today, "finance"); err != nil {
		t.Fatal(err)
	}
	if err := s.ChangeEndDate(ctx, newer.Id, &today, "finance"); err == nil {
		t.Fatal("accepted an end date before the start")
	}
	rows, err := s.Quotes(ctx, group.Id)
	if err != nil || len(rows) != 2 || rows[0].Id != newer.Id || rows[1].Rate != .8 ||
		rows[1].EffectiveTo == nil || *rows[1].EffectiveTo != today {
		t.Fatalf("quote versions = %+v, err = %v", rows, err)
	}
	history, err := s.QuoteHistory(ctx, group.Id)
	if err != nil || len(history) != 3 || history[0].Action != "end_date" || history[0].Actor != "finance" ||
		history[1].QuoteID != newer.Id || history[2].EffectiveTo != nil {
		t.Fatalf("quote history = %+v, err = %v", history, err)
	}
	base.Rate = .12345
	if _, err := s.CreateQuote(ctx, base, "finance"); err == nil {
		t.Fatal("accepted a model rate with excess precision")
	}
}
