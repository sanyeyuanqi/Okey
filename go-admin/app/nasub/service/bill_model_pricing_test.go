package service

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func modelBillDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := familyDB(t)
	if err := db.AutoMigrate(&models.SupplierGroupChange{}, &models.ModelQuote{}, &models.RequestLog{}, &models.Pool{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestDailyBillsFreezeReconciledModelQuotesByEventDayAndSupplierHistory(t *testing.T) {
	db := modelBillDB(t)
	ctx := context.Background()
	seedFamilyUser(t, db, 201, "priced-supplier", 7)
	seedFamilyProfile(t, db, 201, models.LevelMaster)
	seedFamilyUser(t, db, 202, "priced-child", 201)
	seedFamilyProfile(t, db, 202, models.LevelSub)
	tpl := seedBillTemplate(t, db, "quoted-template", 1, .8)
	group := templateGroupID(t, db, tpl)
	_, channelIDs := seedBillBatch(t, db, 21, 202, group, "model-priced", 40, 20, 10)
	_, noLogChannels := seedBillBatch(t, db, 22, 201, group, "fallback-only", 6)
	dayStart := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	for _, change := range []models.SupplierGroupChange{
		{UserID: 201, GroupID: 11, StartsAt: dayStart.Unix()},
		{UserID: 201, GroupID: 12, StartsAt: dayStart.Add(12 * time.Hour).Unix()},
		// A child's accidental membership must not override its supplier.
		{UserID: 202, GroupID: 99, StartsAt: dayStart.Unix()},
	} {
		if err := db.Create(&change).Error; err != nil {
			t.Fatal(err)
		}
	}
	end := "2026-12-03"
	for _, quote := range []models.ModelQuote{
		{Id: 1, GroupID: 11, ChannelType: 1, Model: "gpt-a", Rate: .3, EffectiveFrom: "2026-12-01"},
		{Id: 2, GroupID: 11, ChannelType: 1, Model: "gpt-a", Rate: .25, EffectiveFrom: "2026-12-03", EffectiveTo: &end},
		{Id: 3, GroupID: 11, ChannelType: 1, Model: "gpt-a", Rate: .2, EffectiveFrom: "2026-12-03", EffectiveTo: &end,
			UpdatedAt: dayStart.Add(23 * time.Hour)}, // Later creation/update does not exclude same-day earlier requests.
		{Id: 4, GroupID: 11, ChannelType: 1, Model: "*", Rate: .9, EffectiveFrom: "2026-12-03"},
		{Id: 5, GroupID: 12, ChannelType: 1, Model: "gpt-a", Rate: .5, EffectiveFrom: "2026-12-03"},
		{Id: 6, GroupID: 12, ChannelType: 1, Model: "gpt-a", Rate: .1, EffectiveFrom: "2026-12-04"},
		{Id: 7, GroupID: 99, ChannelType: 1, Model: "*", Rate: 3, EffectiveFrom: "2026-12-03"},
	} {
		if err := db.Create(&quote).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, pool := range []models.Pool{
		{Id: 1, Name: "quote-pool-a", BaseUrl: "https://example.invalid/a", QuotaPerUnit: 2},
		{Id: 2, Name: "quote-pool-b", BaseUrl: "https://example.invalid/b", QuotaPerUnit: 4},
	} {
		if err := db.Create(&pool).Error; err != nil {
			t.Fatal(err)
		}
	}
	logs := []models.RequestLog{
		{PoolId: 1, LogId: 1, ChannelId: int64(channelIDs[0]), Quota: 20, ModelName: "gpt-a", CreatedAt: dayStart.Add(2 * time.Hour).Unix()},  // $10 at group11=.2
		{PoolId: 2, LogId: 1, ChannelId: int64(channelIDs[0]), Quota: 40, ModelName: "gpt-a", CreatedAt: dayStart.Add(14 * time.Hour).Unix()}, // $10 at group12=.5
		{PoolId: 1, LogId: 2, ChannelId: int64(channelIDs[1]), Quota: 20, ModelName: "gpt-b", CreatedAt: dayStart.Add(4 * time.Hour).Unix()},  // $10 wildcard=.9
		{PoolId: 1, LogId: 3, ChannelId: int64(channelIDs[2]), Quota: 5, ModelName: "gpt-a", CreatedAt: dayStart.Add(5 * time.Hour).Unix()},   // Partial $2.5 vs $5: retain .8
	}
	for i := range logs {
		logs[i].SupplyId, logs[i].OwnerUserId, logs[i].Type = 21, 202, models.RequestLogConsume
		if err := db.Create(&logs[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	previousClock := dailyNow
	now := dayStart.Add(24*time.Hour + 5*time.Minute)
	dailyNow = func() time.Time { return now }
	t.Cleanup(func() { dailyNow = previousClock })
	if created, err := FreezeDailyBills(ctx, db); err != nil || created != 2 {
		t.Fatalf("freeze created=%d: %v", created, err)
	}
	bill := latestBill(t, db, 21)
	if bill.FaceUsd != 35 || bill.QuotaStart != 0 || bill.QuotaEnd != 70 || math.Abs(bill.PayableUsd-20) > 1e-9 || math.Abs(bill.Rate-20.0/35) > 1e-9 {
		t.Fatalf("authoritative face/watermarks or blended payable changed incorrectly: %+v", bill)
	}
	if supply := batchOf(t, db, 21); supply.BilledQuota != 70 || supply.BilledAt != now.Unix() {
		t.Fatalf("quoted bill did not preserve watermark advancement: %+v", supply)
	}
	if bill.ModelQuoteBreakdown == nil {
		t.Fatal("quoted bill has no frozen explanation")
	}
	var explanation billQuoteExplanation
	if err := json.Unmarshal([]byte(*bill.ModelQuoteBreakdown), &explanation); err != nil {
		t.Fatal(err)
	}
	if len(explanation.Channels) != 3 || explanation.Channels[2].Fallback != "usage_face_mismatch" {
		t.Fatalf("fallback explanation lost: %+v", explanation)
	}
	if parts := explanation.Channels[0].Parts; len(parts) != 2 || parts[0].QuoteID != 3 || parts[1].QuoteID != 5 {
		t.Fatalf("date/version/history precedence lost: %+v", parts)
	}
	svc := &Suppliers{}
	svc.Orm = db
	var detailRows []dto.SettleBillChannelRow
	if err := svc.SettleBillChannels(ctx, channels.Caller{UserID: 7, AllData: true}, 202, bill.Id, &detailRows); err != nil {
		t.Fatal(err)
	}
	wantPayable := map[int]float64{channelIDs[0]: 7, channelIDs[1]: 9, channelIDs[2]: 4}
	total := 0.0
	for _, detail := range detailRows {
		if math.Abs(detail.PayableUsd-wantPayable[detail.ChannelId]) > 1e-9 {
			t.Fatalf("channel was priced using the bill's blended rate: %+v", detail)
		}
		total += detail.PayableUsd
	}
	if total != bill.PayableUsd {
		t.Fatalf("channel payable total %v != bill %v", total, bill.PayableUsd)
	}
	legacy := latestBill(t, db, 22)
	if math.Abs(legacy.PayableUsd-2.4) > 1e-9 || legacy.Rate != .8 {
		t.Fatalf("missing logs changed the old discount: %+v", legacy)
	}
	var noLogDetail models.SettleBillChannel
	if err := db.Where("bill_id = ? AND channel_id = ?", legacy.Id, noLogChannels[0]).First(&noLogDetail).Error; err != nil || noLogDetail.ModelPayableUsd != nil {
		t.Fatalf("fully fallback bill should preserve the old detail representation: %+v / %v", noLogDetail, err)
	}
	if err := db.Model(&models.ModelQuote{}).Where("id IN ?", []int{3, 5}).Update("rate", 9).Error; err != nil {
		t.Fatal(err)
	}
	if created, err := FreezeDailyBills(ctx, db); err != nil || created != 0 {
		t.Fatalf("same-day retry created=%d: %v", created, err)
	}
	if again := latestBill(t, db, 21); again.PayableUsd != bill.PayableUsd || *again.ModelQuoteBreakdown != *bill.ModelQuoteBreakdown {
		t.Fatal("quote edits repriced an already frozen bill")
	}
	// The following bill uses only its increment and next UTC day's quote.
	setChannelQuota(t, db, channelIDs[0], 50)
	if err := db.Create(&models.RequestLog{PoolId: 2, CreatedAt: dayStart.Add(26 * time.Hour).Unix(), LogId: 2,
		OwnerUserId: 202, SupplyId: 21, ChannelId: int64(channelIDs[0]), Type: models.RequestLogConsume, ModelName: "gpt-a", Quota: 20}).Error; err != nil {
		t.Fatal(err)
	}
	now = now.Add(24 * time.Hour)
	if created, err := FreezeDailyBills(ctx, db); err != nil || created != 1 {
		t.Fatalf("next-day freeze created=%d: %v", created, err)
	}
	if next := latestBill(t, db, 21); next.QuotaStart != 70 || next.QuotaEnd != 80 || next.FaceUsd != 5 || math.Abs(next.PayableUsd-.5) > 1e-9 {
		t.Fatalf("next bill was not priced on its own day/window: %+v", next)
	}
}

func TestModelQuoteChannelRequiresCompleteNormalizedUsage(t *testing.T) {
	day := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC).Unix()
	quotes := []models.ModelQuote{{Id: 1, GroupID: 11, ChannelType: 1, Model: "*", Rate: .2, EffectiveFrom: "2026-12-03"}}
	base := billQuoteUsage{SupplyID: 1, ChannelID: 1, PoolID: 1, QuoteGroupID: 11, DayStart: day, ModelName: "gpt-a", Quota: 20}
	for _, tc := range []struct {
		name   string
		usage  []billQuoteUsage
		units  map[int64]float64
		reason string
	}{
		{name: "missing logs", reason: "missing_usage"},
		{name: "missing pool unit", usage: []billQuoteUsage{base}, units: map[int64]float64{}, reason: "pool_unit_unknown"},
		{name: "incomplete quota", usage: []billQuoteUsage{base}, units: map[int64]float64{1: 4}, reason: "usage_face_mismatch"},
		{name: "excess quota", usage: []billQuoteUsage{base}, units: map[int64]float64{1: 1}, reason: "usage_face_mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, quoted := priceBillChannel(models.SettleBillChannel{ChannelId: 1, FaceUsd: 10}, 1, .8, tc.usage, tc.units, quotes)
			if quoted || got.PayableUSD != 8 || got.Fallback != tc.reason {
				t.Fatalf("unsafe repricing: %+v, quoted=%v", got, quoted)
			}
		})
	}
	negative := base
	negative.Negative = 1
	if got, quoted := priceBillChannel(models.SettleBillChannel{ChannelId: 1, FaceUsd: 10}, 1, .8, []billQuoteUsage{negative}, map[int64]float64{1: 2}, quotes); quoted || got.Fallback != "invalid_usage_quota" {
		t.Fatalf("negative source quota was used: %+v / %v", got, quoted)
	}
	if got, quoted := priceBillChannel(models.SettleBillChannel{ChannelId: 1, FaceUsd: 10}, 1, .8, []billQuoteUsage{base}, map[int64]float64{1: 2}, quotes); !quoted || got.PayableUSD != 2 {
		t.Fatalf("reconciled quota not priced: %+v / %v", got, quoted)
	}
}

func TestModelQuoteUsagePreservesCaseAndSameSecondAffiliationOrdering(t *testing.T) {
	db := modelBillDB(t)
	start := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC).Unix()
	seedFamilyUser(t, db, 201, "case-sensitive", 7)
	seedFamilyProfile(t, db, 201, models.LevelMaster)
	if err := db.Create(&models.Supply{Id: 21, OwnerUserId: 201, AdminId: 7, Type: 1}).Error; err != nil {
		t.Fatal(err)
	}
	for _, group := range []int{11, 12} {
		if err := db.Create(&models.SupplierGroupChange{UserID: 201, GroupID: group, StartsAt: start}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for i, model := range []string{"Model-A", "model-a"} {
		if err := db.Create(&models.RequestLog{PoolId: 1, CreatedAt: start + 1, LogId: int64(i + 1), OwnerUserId: 201, SupplyId: 21,
			ChannelId: 31, Type: models.RequestLogConsume, ModelName: model, Quota: 10}).Error; err != nil {
			t.Fatal(err)
		}
	}
	rows, err := billQuoteUsageRows(context.Background(), db, []models.SettleBill{{SupplyId: 21, WindowStart: start, WindowEnd: start + 100}})
	if err != nil || len(rows) != 2 || rows[0].ModelName == rows[1].ModelName || rows[0].QuoteGroupID != 12 || rows[1].QuoteGroupID != 12 {
		t.Fatalf("case/group history aggregate: %+v / %v", rows, err)
	}
	quotes := []models.ModelQuote{
		{Id: 2, GroupID: 12, ChannelType: 1, Model: "Model-A", Rate: .2, EffectiveFrom: "2026-12-03"},
		{Id: 1, GroupID: 12, ChannelType: 1, Model: "model-a", Rate: .5, EffectiveFrom: "2026-12-03"},
	}
	priced, quoted := priceBillChannel(models.SettleBillChannel{ChannelId: 31, FaceUsd: 10}, 1, .8, rows, map[int64]float64{1: 2}, quotes)
	if !quoted || priced.PayableUSD != 3.5 || len(priced.Parts) != 2 {
		t.Fatalf("case-specific models merged into one quote: %+v / %v", priced, quoted)
	}
}
