package service

import (
	"context"
	"reflect"
	"testing"
	"time"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestSupplierQuoteSummaryUsesTiersAndSeparatesCurrency(t *testing.T) {
	db := familyDB(t)
	if err := db.AutoMigrate(&models.ModelQuote{}); err != nil {
		t.Fatal(err)
	}
	today := time.Now().UTC().Format(pricingDate)
	quotes := []models.ModelQuote{
		{GroupID: 3, ChannelType: 1, Model: "model-x", Rate: 9, EffectiveFrom: today},
		{GroupID: 3, ChannelType: 1, Model: "model-x", PriceMode: "tiered", Rate: .5, Tiers: []models.QuoteTier{{FromAmount: 0, Rate: .5}, {FromAmount: 50, Rate: .3}}, EffectiveFrom: today},
		{GroupID: 3, ChannelType: 1, Model: "model-y", Rate: .82, EffectiveFrom: today},
		{GroupID: 3, ChannelType: 1, Model: "model-z", PriceUnit: "cny_per_usd", Rate: 4, EffectiveFrom: today},
		{GroupID: 3, ChannelType: 1, Model: "*", PriceUnit: "cny_per_usd", Rate: 8, EffectiveFrom: today},
		{GroupID: 3, ChannelType: 1, Model: "currency-tiers", PriceUnit: "cny_per_usd", PriceMode: "tiered", Rate: 6, Tiers: []models.QuoteTier{{FromAmount: 0, Rate: 6}, {FromAmount: 1000, Rate: 12.5}}, EffectiveFrom: today},
	}
	if err := db.Create(&quotes).Error; err != nil {
		t.Fatal(err)
	}
	gid := int64(3)
	rows := []dto.SupplierView{{SupplierGroupID: &gid}, {}}
	s := Suppliers{}
	s.Orm = db
	if err := s.populateGroupQuoteRates(context.Background(), rows); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rows[0].GroupQuoteRates, &dto.GroupQuoteRates{MinRate: .3, MaxRate: .82}) ||
		!reflect.DeepEqual(rows[0].GroupQuoteCNYRates, &dto.GroupQuoteRates{MinRate: 4, MaxRate: 12.5}) ||
		rows[1].GroupQuoteCNYRates != nil || rows[1].GroupQuoteRates != nil {
		t.Fatalf("mixed summaries=%+v", rows)
	}
}

func TestMultiModelPriceAndHistoryAreAtomic(t *testing.T) {
	db := familyDB(t)
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.ModelQuote{}, &models.ModelQuoteHistory{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pricing := SupplierPricing{DB: db}
	if err := db.Create(&[]models.SupplierGroup{{Id: 3, Name: "A"}, {Id: 4, Name: "B"}}).Error; err != nil {
		t.Fatal(err)
	}
	today := time.Now().UTC().Format(pricingDate)
	terms := models.ModelQuote{ChannelType: 1, EffectiveFrom: today, PriceMode: "tiered", Tiers: []models.QuoteTier{{FromAmount: 0, Rate: .9}, {FromAmount: 100, Rate: .8}}}
	rows, err := pricing.CreateQuotes(ctx, terms, []int{3, 4}, []string{"model-a", "*"}, "operator")
	if err != nil || len(rows) != 4 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if err := pricing.ChangeQuoteEndDates(ctx, rows[0].Id, []int{rows[0].Id, rows[2].Id}, &today, "second"); err == nil {
		t.Fatal("mixed groups accepted")
	}
	if err := pricing.ChangeQuoteEndDates(ctx, rows[0].Id, []int{rows[0].Id, rows[1].Id}, &today, "second"); err != nil {
		t.Fatal(err)
	}
	current, err := pricing.Quotes(ctx, 3)
	if err != nil || len(current) != 2 || current[0].Actor != "second" || current[0].BatchID == "" || current[0].BatchID != current[1].BatchID ||
		current[1].EffectiveTo == nil || !reflect.DeepEqual(current[0].Tiers, terms.Tiers) || current[0].Rate != .9 {
		t.Fatalf("read: %+v %v", current, err)
	}
	history, err := pricing.QuoteHistory(ctx, 3)
	if err != nil || len(history) != 4 || history[0].QuoteID != rows[1].Id || history[0].Actor != "second" || history[3].Actor != "operator" ||
		!reflect.DeepEqual(history[0].Tiers, terms.Tiers) {
		t.Fatalf("history: %+v %v", history, err)
	}
	flat := models.ModelQuote{ChannelType: 1, EffectiveFrom: today, PriceUnit: "cny_per_usd", Rate: 15}
	if _, err := pricing.CreateQuotes(ctx, flat, []int{3}, []string{"model-a"}, "operator"); err != nil {
		t.Fatal(err)
	}
	groups := []SupplierGroupView{{ID: 3}, {ID: 4}}
	if err := pricing.PopulateQuoteCounts(ctx, groups); err != nil || groups[0].ModelCount != 2 || groups[0].SeriesCount != 1 {
		t.Fatalf("counts=%+v err=%v", groups, err)
	}
	terms.PriceUnit = "cny_per_usd"
	terms.Tiers = []models.QuoteTier{{FromAmount: 0, Rate: 12.3456}, {FromAmount: 1000, Rate: 3.5}}
	if _, err := pricing.CreateQuotes(ctx, terms, []int{3, 4}, []string{"model-c"}, "operator"); err != nil {
		t.Fatal(err)
	}
	history, err = pricing.QuoteHistory(ctx, 3)
	if err != nil || len(history) != 6 || history[0].PriceMode != terms.PriceMode || history[0].PriceUnit != terms.PriceUnit ||
		history[0].Rate != terms.Tiers[0].Rate || !reflect.DeepEqual(history[0].Tiers, terms.Tiers) {
		t.Fatalf("currency-tier history: %+v %v", history, err)
	}
	for _, rate := range []float64{0, 1000, 1.23456} {
		terms.Tiers[1].Rate = rate
		if _, err := pricing.CreateQuotes(ctx, terms, []int{3}, []string{"model-c"}, "operator"); err == nil {
			t.Fatalf("invalid CNY tier rate accepted: %v", rate)
		}
	}
	terms.PriceUnit = "discount"
	terms.Tiers[1].Rate = 1
	if _, err := pricing.CreateQuotes(ctx, terms, []int{3}, []string{"model-c"}, "operator"); err == nil {
		t.Fatal("discount above 10 accepted")
	}
	if _, err := pricing.CreateQuotes(ctx, flat, []int{3, 9999}, []string{"model-c"}, "operator"); err == nil {
		t.Fatal("missing group accepted")
	}
	var n int64
	if err := db.Model(&models.ModelQuote{}).Count(&n).Error; err != nil || n != 7 {
		t.Fatalf("partial save: %d %v", n, err)
	}
}
