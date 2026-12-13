package channels

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"go-admin/app/nasub/models"
)

func TestFlatListFiltersAndTotalsShareChannelScope(t *testing.T) {
	env := seedSubmission(t, false)
	if err := env.db.AutoMigrate(&models.RequestLog{}, &models.SettleBillChannel{}); err != nil {
		t.Fatal(err)
	}
	create := func(row any) {
		t.Helper()
		if err := env.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	day := time.Now().UTC().Format(time.DateOnly)
	for _, batch := range []models.Supply{
		{Id: 51, Label: "blue", Type: 14, OwnerUserId: 8, AdminId: 7, Remark: "private batch note"},
		{Id: 52, Label: "blue-two", Type: 14, OwnerUserId: 8},
		{Id: 53, Label: "foreign", Type: 14, OwnerUserId: 9, AdminId: 6, Remark: "different admin note"},
	} {
		create(&batch)
		create(&models.SettleBill{Id: batch.Id, SupplyId: batch.Id, BillDate: day, Status: models.BillSettled, FaceUsd: 50})
	}
	for _, row := range []struct{ id, batch, owner, status int }{
		{515, 51, 8, 1}, {516, 51, 8, 3}, {521, 52, 8, 1}, {531, 53, 9, 1},
	} {
		quota := 500000.0
		at := int64(row.id)
		create(&models.Channel{Id: row.id, SupplyId: &row.batch, OwnerUserId: row.owner, AdminId: 7,
			Name: "channel", Label: "old", CachedStatus: &row.status, CachedUsedQuota: &quota, CachedUpdatedAt: &at})
		create(&models.SettleBillChannel{BillId: row.batch, ChannelId: row.id, FaceUsd: 2.5})
	}
	blue, deletedAt := 51, int64(600)
	deleted := models.Channel{Id: 600, SupplyId: &blue, OwnerUserId: 8, CachedUpdatedAt: &deletedAt}
	create(&deleted)
	if err := env.db.Delete(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	svc := Service{}
	list := func(q ListQuery) *ChannelPage {
		t.Helper()
		q.FlatView, q.PageSize = true, 1
		page, err := svc.ListPage(context.Background(), Caller{UserID: 8, Supplier: true}, q)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	page := list(ListQuery{Label: "blue", Type: 14, PageIndex: 2})
	if len(page.List) != 1 || page.List[0].ID != 515 || page.List[0].Label != "blue" || page.List[0].Type != 14 ||
		page.Count != 2 || page.Usage.Count != 2 || page.Usage.UsedDollar != 2 ||
		page.Usage.MonthUsedDollar == nil || *page.Usage.MonthUsedDollar != 5 ||
		page.Usage.PeriodUsedDollar == nil || *page.Usage.PeriodUsedDollar != 5 ||
		page.Usage.LastSnapshotAt == nil || *page.Usage.LastSnapshotAt != 516 ||
		!slices.Equal(page.Labels, []string{"blue", "blue-two"}) {
		t.Fatalf("page=%+v rows=%+v summary=%+v", page, page.List, page.Usage)
	}
	for _, q := range []ListQuery{{Name: "516"}, {Status: 3, SupplyID: 51}, {Name: "blue", Status: 2}} {
		if p := list(q); p.Count != 1 || p.List[0].ID != 516 || *p.Usage.MonthUsedDollar != 2.5 {
			t.Fatalf("filter %+v: %+v", q, p)
		}
	}
	if p := list(ListQuery{SupplyID: 53}); p.Count != 0 || *p.Usage.MonthUsedDollar != 0 || p.Usage.LastSnapshotAt != nil || len(p.Labels) != 0 {
		t.Fatalf("inaccessible batch returned data: %+v", p)
	}
	previous := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	if p := list(ListQuery{Label: "blue", StartDate: previous, EndDate: previous}); *p.Usage.PeriodUsedDollar != 0 || *p.Usage.MonthUsedDollar != 5 {
		t.Fatalf("different date, summary %+v", p.Usage)
	}

	for _, tc := range []struct {
		name     string
		caller   Caller
		supplyID int
		flat     bool
		remark   string
	}{
		{"administrator", Caller{UserID: 7}, 51, true, "private batch note"},
		{"full access administrator", Caller{UserID: 1, AllData: true}, 53, true, "different admin note"},
		{"supplier", Caller{UserID: 8, Supplier: true}, 51, true, ""},
		{"batch outside admin scope", Caller{UserID: 7}, 53, true, ""},
		{"regular channel view", Caller{UserID: 7}, 51, false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, err := svc.ListPage(context.Background(), tc.caller, ListQuery{FlatView: tc.flat, SupplyID: tc.supplyID})
			if err != nil || len(page.List) == 0 {
				t.Fatalf("list page %+v, err %v", page, err)
			}
			for _, row := range page.List {
				if row.BatchRemark != tc.remark {
					t.Errorf("batch remark %q, want %q", row.BatchRemark, tc.remark)
				}
				body, err := json.Marshal(row)
				if err != nil {
					t.Fatal(err)
				}
				if tc.remark == "" && (strings.Contains(string(body), "batch_remark") || strings.Contains(string(body), "admin note")) {
					t.Error("response includes a private batch remark")
				}
			}
		})
	}
}
