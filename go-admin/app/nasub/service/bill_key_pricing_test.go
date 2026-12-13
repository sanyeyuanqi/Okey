package service

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"go-admin/app/nasub/models"
)

func TestFreezeExclusiveQuoteModesPerKeyAcrossBills(t *testing.T) {
	db := modelBillDB(t)
	ctx := context.Background()
	seedFamilyUser(t, db, 901, "multi-key-supplier", 7)
	seedFamilyProfile(t, db, 901, models.LevelMaster)
	template := seedBillTemplate(t, db, "multi-key-pricing", 1, 1)
	group := templateGroupID(t, db, template)
	_, channels := seedBillBatch(t, db, 41, 901, group, "mixed", 16, 0)
	if err := db.Model(&models.Supply{}).Where("id = 41").Updates(map[string]any{"mode": "multi_to_single", "key_count": 2}).Error; err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	if err := db.Create(&models.SupplierGroupChange{UserID: 901, GroupID: 12, StartsAt: start.Unix()}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Pool{Id: 1, Name: "billing-pool", BaseUrl: "https://example.invalid", QuotaPerUnit: 2}).Error; err != nil {
		t.Fatal(err)
	}
	add := func(at time.Time, id, ch, slot int, model string, quota int64) {
		t.Helper()
		r := models.RequestLog{PoolId: 1, LogId: int64(id), CreatedAt: at.Unix(), OwnerUserId: 901, SupplyId: 41,
			ChannelId: int64(channels[ch]), Type: models.RequestLogConsume, ModelName: model, Quota: quota}
		if slot >= 0 {
			r.KeyIndex = &slot
		}
		if err := db.Create(&r).Error; err != nil {
			t.Fatal(err)
		}
	}
	now := start.Add(24*time.Hour + 5*time.Minute)
	oldClock := dailyNow
	dailyNow = func() time.Time { return now }
	t.Cleanup(func() { dailyNow = oldClock })
	freeze := func(count int) {
		t.Helper()
		if n, err := FreezeDailyBills(ctx, db); err != nil || n != count {
			t.Fatalf("freeze=%d,%v want %d", n, err, count)
		}
	}
	add(start.Add(time.Hour), 1, 0, 0, "ordinary", 16)
	freeze(1)
	previous := latestBill(t, db, 41)
	if previous.KeyUsageTotals == nil || previous.PayableUsd != 8 {
		t.Fatalf("first bill: %+v", previous)
	}
	if err := db.Where("supply_id = ?", 41).Delete(&models.RequestLog{}).Error; err != nil {
		t.Fatal(err)
	}
	// Retention removed yesterday's logs. Its frozen key usage still carries forward.
	for _, quote := range []models.ModelQuote{
		{GroupID: 12, ChannelType: 1, Model: "currency", Rate: 12, PriceUnit: models.QuoteUnitCNYPerUSD, EffectiveFrom: "2026-12-03"},
		{GroupID: 12, ChannelType: 1, Model: "tier", Rate: .8, PriceMode: models.QuoteModeTiered, EffectiveFrom: "2026-12-03",
			Tiers: []models.QuoteTier{{FromAmount: 0, Rate: .8}, {FromAmount: 10, Rate: .5}}},
		// A newer default covers both unlisted models but does not replace the explicit quotes.
		{GroupID: 12, ChannelType: 1, Model: "*", Rate: 3.5, PriceUnit: models.QuoteUnitCNYPerUSD, PriceMode: models.QuoteModeTiered, EffectiveFrom: "2026-12-04",
			Tiers: []models.QuoteTier{{FromAmount: 0, Rate: 3.5}, {FromAmount: 12, Rate: 4.25}, {FromAmount: 15, Rate: 5.25}}},
		{GroupID: 12, ChannelType: 1, Model: "unlisted-a", Rate: .1, EffectiveFrom: "2026-12-05"},
		{GroupID: 13, ChannelType: 1, Model: "*", Rate: .2, EffectiveFrom: "2026-12-04"},
		{GroupID: 12, ChannelType: 2, Model: "*", Rate: .3, EffectiveFrom: "2026-12-04"},
	} {
		if err := db.Create(&quote).Error; err != nil {
			t.Fatal(err)
		}
	}
	add(now.Add(time.Hour), 2, 1, 0, "currency", 6)         // 3 USD at 12 CNY/USD. Key 0 moves from 8 to 11.
	add(now.Add(90*time.Minute), 6, 1, 0, "unlisted-a", 10) // 11 to 16: 1×3.5 + 3×4.25 + 1×5.25 CNY.
	add(now.Add(2*time.Hour), 3, 0, 0, "tier", 8)           // Entire 4 USD above threshold: 2 USD.
	add(now.Add(3*time.Hour), 4, 0, 1, "tier", 24)          // Separate key: 10×.8 + 2×.5 = 9 USD.
	add(now.Add(4*time.Hour), 7, 1, 1, "unlisted-b", 6)     // Exactly 12 to 15: all 3 USD at 4.25 CNY/USD.
	setChannelQuota(t, db, channels[0], 48)
	setChannelQuota(t, db, channels[1], 22)
	now = now.Add(24 * time.Hour)
	freeze(1)
	bill := latestBill(t, db, 41)
	if bill.FaceUsd != 27 || bill.PayableUsd != 11 || bill.PayableCNY != 70.25 {
		t.Fatalf("mixed-unit bill: %+v", bill)
	}
	if run := latestRun(t, db, bill.BillDate); run.PayableCNY != 70.25 || run.PayableUsd != 11 {
		t.Fatalf("run totals: %+v", run)
	}
	var ds []models.SettleBillChannel
	if err := db.Where("bill_id = ?", bill.Id).Order("channel_id").Find(&ds).Error; err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 || ds[0].ModelPayableUsd == nil || *ds[0].ModelPayableUsd != 11 || ds[0].PayableCNY != 0 ||
		ds[1].ModelPayableUsd == nil || *ds[1].ModelPayableUsd != 0 || ds[1].PayableCNY != 70.25 {
		t.Fatalf("channel charges: %+v", ds)
	}
	var breakdown billQuoteExplanation
	if bill.ModelQuoteBreakdown == nil {
		t.Fatal("missing frozen breakdown")
	}
	if err := json.Unmarshal([]byte(*bill.ModelQuoteBreakdown), &breakdown); err != nil {
		t.Fatal(err)
	}
	seen := map[float64][]billTierAmount{}
	for _, channel := range breakdown.Channels {
		for _, part := range channel.Parts {
			if part.Model != "unlisted-a" && part.Model != "unlisted-b" {
				continue
			}
			if part.PriceUnit != models.QuoteUnitCNYPerUSD || part.PriceMode != models.QuoteModeTiered || part.PayableUSD != 0 {
				t.Fatalf("wrong unit or mode in frozen breakdown: %+v", part)
			}
			seen[part.PayableCNY] = part.TierAmounts
		}
	}
	want := map[float64][]billTierAmount{
		21.5:  {{FromAmount: 0, Rate: 3.5, FaceUSD: 1}, {FromAmount: 12, Rate: 4.25, FaceUSD: 3}, {FromAmount: 15, Rate: 5.25, FaceUSD: 1}},
		12.75: {{FromAmount: 12, Rate: 4.25, FaceUSD: 3}},
	}
	if !reflect.DeepEqual(seen, want) {
		t.Fatalf("frozen CNY breakdown: %+v, want %+v", seen, want)
	}
	freeze(0)
	// With two keys, an unattributed request cannot establish a tier. Retry on a
	// later run after reconciliation; never freeze an invented charge or move the watermark.
	add(now.Add(time.Hour), 5, 0, -1, "tier", 2)
	setChannelQuota(t, db, channels[0], 50)
	now = now.Add(24 * time.Hour)
	freeze(0)
	if b := batchOf(t, db, 41); b.BilledQuota != 70 {
		t.Fatalf("unresolved keys advanced watermark: %+v", b)
	}
}
