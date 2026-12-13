package channels

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/go-admin-team/go-admin-core/v2/sdk"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestGroupedSuppliesScopePeriodAndReceipt(t *testing.T) {
	db := supplyDB(t)
	if err := db.AutoMigrate(&models.SettleBill{}, &models.SettleBillChannel{}, &models.RequestLog{}, &models.ChannelUploadJob{}, &models.Pool{}); err != nil {
		t.Fatal(err)
	}
	sdk.Runtime.SetDbByTenant("*", db)
	t.Cleanup(func() { sdk.Runtime.SetDbByTenant("*", nil) })
	create := func(row any) {
		t.Helper()
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC().Truncate(24 * time.Hour)
	day := now.Format(time.DateOnly)
	const pool = 9
	create(&models.Pool{Id: pool, QuotaPerUnit: 10})
	for _, sp := range []models.Supply{{Id: 71, OwnerUserId: 2, BilledAt: now.Unix() + 100}, {Id: 72, OwnerUserId: 2}, {Id: 73, OwnerUserId: 3}} {
		create(&sp)
		id := sp.Id
		at := now.Unix() + int64(id)
		create(&models.Channel{Id: id * 10, SupplyId: &id, OwnerUserId: sp.OwnerUserId, CachedUpdatedAt: &at})
		create(&models.RequestLog{PoolId: pool, CreatedAt: now.Unix() + 150, LogId: int64(id), SupplyId: int64(id), ChannelId: int64(id) * 10, Type: 2, Quota: 15})
	}
	visibleBatch, deletedAt := 72, now.Unix()+900
	deleted := models.Channel{Id: 799, SupplyId: &visibleBatch, OwnerUserId: 2, CachedUpdatedAt: &deletedAt}
	create(&deleted)
	if err := db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	// The frozen face covers events before the watermark, even if those logs are still stored.
	for _, site := range []int64{9, 10} {
		history := []models.BillingKeyVersion{{Slots: []string{"retired"}}, {From: now.Unix(), Slots: []string{"current-a", "current-b"}}}
		raw, err := json.Marshal(history)
		if err != nil {
			t.Fatal(err)
		}
		create(&models.ChannelPlacement{ChannelId: 710, PoolId: site, State: models.PlacementCreated, BillingKeyHistory: raw})
	}
	create(&models.SettleBill{Id: 1, SupplyId: 71, BillDate: day, Status: models.BillUnsettled, FaceUsd: 3.25})
	create(&models.SettleBillChannel{BillId: 1, ChannelId: 710, FaceUsd: 3.25})
	create(&models.RequestLog{PoolId: pool, CreatedAt: now.Unix() + 50, LogId: 81, SupplyId: 71, ChannelId: 710, Type: 2, Quota: 25})
	// Boundary is inclusive by day; midnight tomorrow must be absent.
	create(&models.RequestLog{PoolId: pool, CreatedAt: now.AddDate(0, 0, 1).Unix(), LogId: 82, SupplyId: 71, ChannelId: 710, Type: 2, Quota: 124})
	job := models.ChannelUploadJob{OwnerID: 2, RequestID: "recent", Status: jobSucceeded, SubmittedAt: now, KeyCount: 4}
	job.Result, _ = json.Marshal(UploadReceipt{SupplyID: 71, IDs: []int{710}, Deduped: 1, Matches: []MatchOutcome{{OK: true, NewAPIID: 1101}, {Msg: duplicateStored}, {Msg: "offline"}}})
	create(&job)
	if err := BackfillGroupUploadCounts(db); err != nil {
		t.Fatal(err)
	}
	if err := writeUploadCounts(db, 71, now.Add(-time.Hour).UnixNano(), &models.SupplyUploadCounts{Failed: 9}); err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&job).Error; err != nil {
		t.Fatal(err)
	}
	caller := Caller{Supplier: true, UserID: 2}
	ctx := context.Background()
	svc := Service{}
	rows, _, err := svc.ListSupplies(ctx, caller, SuppliesQuery{SupplyID: 71, Grouped: true})
	if err != nil || len(rows) != 1 {
		t.Fatalf("list supplies %+v, %v", rows, err)
	}
	summary, err := svc.PopulateGroupedSupplies(ctx, caller, SuppliesQuery{}, rows, day, day)
	if err != nil {
		t.Fatal(err)
	}
	if summary.ChannelCount != 2 || summary.MonthUsedDollar != 6.25 || summary.PeriodUsedDollar != 6.25 ||
		summary.LastSnapshotAt == nil || *summary.LastSnapshotAt != now.Unix()+72 ||
		rows[0].PeriodUsedDollar == nil || *rows[0].PeriodUsedDollar != 4.75 {
		t.Fatalf("grouped summary %+v, row %+v", summary, rows[0])
	}
	if rows[0].CurrentKeyCount == nil || *rows[0].CurrentKeyCount != 2 {
		t.Fatal("expected two current credentials shared across two sites")
	}
	if u := rows[0].LatestUpload; u == nil || *u != (models.SupplyUploadCounts{Submitted: 4, Added: 1, Skipped: 2, Failed: 1}) {
		t.Fatalf("receipt %+v", u)
	}
	children := []ListItem{{Channel: newapi.Channel{ID: 710}}}
	if err := svc.PopulateChannelSpend(ctx, children, day, day); err != nil || *children[0].PeriodUsedDollar != 4.75 {
		t.Fatalf("child amount %+v, %v", children, err)
	}
	for _, foreign := range []int{72, 73} {
		rows = nil
		batch, err := svc.PopulateGroupedSupplies(ctx, caller, SuppliesQuery{SupplyID: foreign}, rows, day, day)
		if err != nil {
			t.Fatal(err)
		}
		wantCount, wantSpend := int64(1), 1.5
		if foreign == 73 {
			wantCount, wantSpend = 0, 0
			if batch.LastSnapshotAt != nil {
				t.Fatalf("snapshot time leaked for inaccessible supply: %+v", batch)
			}
		}
		if batch.ChannelCount != wantCount || batch.PeriodUsedDollar != wantSpend {
			t.Fatalf("scope for %d: %+v", foreign, batch)
		}
	}
	previous := now.AddDate(0, 0, -1).Format(time.DateOnly)
	summary, err = svc.PopulateGroupedSupplies(ctx, caller, SuppliesQuery{}, nil, previous, previous)
	if err != nil || summary.PeriodUsedDollar != 0 || summary.MonthUsedDollar != 6.25 {
		t.Fatalf("different date, summary %+v, %v", summary, err)
	}
	if _, err := parseSpendRange(day, "", now); err == nil {
		t.Fatal("open range accepted")
	}
}
