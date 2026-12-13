package channels

import (
	"maps"
	"testing"
	"time"

	"go-admin/app/nasub/models"
)

func TestCategorySpendAcrossGroupedAndFlatPages(t *testing.T) {
	db := seedSubmission(t, false).db
	if err := db.AutoMigrate(&models.RequestLog{}, &models.SettleBillChannel{}); err != nil {
		t.Fatal(err)
	}
	create := func(row any) {
		t.Helper()
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	const day = "2025-01-05"
	start := time.Date(2025, 1, 5, 0, 0, 0, 0, time.UTC).Unix()
	create(&models.Pool{Id: 903, QuotaPerUnit: 100})
	// Two formats share an Azure adapter. The original upload, a historical
	// alias and a legacy intake without an upload code must agree with the list.
	for _, b := range []struct {
		id, owner, intake int
		label, spec       string
		face              float64
	}{
		{51, 8, 3, "blue", `{"upload_category":"azure_claude"}`, 2},
		{52, 8, 3, "gold", `{"upload_category":"azure"}`, 4},
		{53, 8, models.ChannelTypeAzureClaude, "green", `{}`, 8},
		{54, 9, 1, "foreign", `{}`, 99},
	} {
		create(&models.Supply{Id: b.id, OwnerUserId: b.owner, Label: b.label, Type: b.intake, BilledAt: start + 100})
		create(&models.Channel{Id: b.id * 10, SupplyId: &b.id, OwnerUserId: b.owner, Spec: []byte(b.spec)})
		create(&models.SettleBill{Id: b.id, SupplyId: b.id, BillDate: day, Status: models.BillSettled, FaceUsd: b.face})
		create(&models.SettleBillChannel{BillId: b.id, ChannelId: b.id * 10, FaceUsd: b.face})
	}
	log := func(batch, offset, quota int64) {
		create(&models.RequestLog{PoolId: 903, SupplyId: batch, ChannelId: batch * 10, LogId: batch,
			CreatedAt: start + offset, Type: models.RequestLogConsume, Quota: quota})
	}
	log(51, 99, 5000) // Already included in the frozen bill.
	log(51, 100, 125)
	log(54, 101, 9000)
	log(51, 86400, 100)
	log(52, 86400, 200)

	caller := Caller{UserID: 8, Supplier: true}
	svc := Service{}
	all := map[string]float64{"azure_claude": 11.25, "azure_gpt": 4}
	for _, tc := range []struct {
		name, date, category, label string
		page                        int
		count                       int64
		period, total               float64
		byCategory                  map[string]float64
	}{
		{"second page", day, "", "", 2, 3, 15.25, 15.25, all},
		{"selected category", day, "azure_claude", "", 2, 2, 11.25, 15.25, all},
		{"only another owner matches", day, "openai_gpt", "", 1, 0, 0, 15.25, all},
		{"retain label", day, "azure_gpt", "blue", 1, 0, 0, 3.25, map[string]float64{"azure_claude": 3.25}},
		{"next UTC day", "2025-01-06", "", "", 1, 3, 3, 3, map[string]float64{"azure_claude": 1, "azure_gpt": 2}},
		{"no consumption", "2025-01-07", "", "", 1, 3, 0, 0, map[string]float64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check := func(view string, count int64, period float64, spend *CategorySpend) {
				t.Helper()
				if count != tc.count || period != tc.period || spend == nil || spend.TotalDollar != tc.total || !maps.Equal(spend.ByCategory, tc.byCategory) {
					t.Errorf("%s: count=%d period=%v spend=%+v, want %d/%v/%v/%v", view, count, period, spend, tc.count, tc.period, tc.total, tc.byCategory)
				}
			}
			q := SuppliesQuery{Grouped: true, CategoryCode: tc.category, Label: tc.label, PageIndex: tc.page, PageSize: 1}
			rows, count, err := svc.ListSupplies(t.Context(), caller, q)
			if err != nil {
				t.Fatal(err)
			}
			summary, err := svc.PopulateGroupedSupplies(t.Context(), caller, q, rows, tc.date, tc.date)
			if err != nil || summary == nil {
				t.Fatalf("grouped summary: %+v, %v", summary, err)
			}
			check("grouped", count, summary.PeriodUsedDollar, summary.CategorySpend)

			page, err := svc.ListPage(t.Context(), caller, ListQuery{FlatView: true, CategoryCode: tc.category,
				Label: tc.label, PageIndex: tc.page, PageSize: 1, StartDate: tc.date, EndDate: tc.date})
			if err != nil || page == nil || page.Usage == nil || page.Usage.PeriodUsedDollar == nil {
				t.Fatalf("flat page missing usage: %+v, %v", page, err)
			}
			check("flat", page.Count, *page.Usage.PeriodUsedDollar, page.Usage.CategorySpend)
		})
	}
}
