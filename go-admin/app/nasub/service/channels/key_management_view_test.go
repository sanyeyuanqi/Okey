package channels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

func TestKeyManagementSpendScopeAndPaging(t *testing.T) {
	env := seedSubmission(t, false)
	if err := env.db.AutoMigrate(&models.RequestLog{}, &models.SettleBillChannel{}); err != nil {
		t.Fatal(err)
	}
	if err := env.db.Exec("ALTER TABLE sys_user ADD COLUMN deleted_at BIGINT NOT NULL DEFAULT 0").Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Exec("INSERT INTO sys_user (user_id, username, nick_name, create_by, status) VALUES (19, 'branch', '子供应商一', 8, '2')").Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Model(&models.Pool{}).Where("id = ?", 901).Update("quota_per_unit", 500000).Error; err != nil {
		t.Fatal(err)
	}
	create := func(row any) {
		t.Helper()
		if err := env.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	price := 0.25
	create(&models.PortalProfile{UserId: 8, Level: models.LevelMaster, CostPrice: &price})
	create(&models.PortalProfile{UserId: 19, Level: models.LevelSub})
	today := time.Now().UTC().Truncate(24 * time.Hour)
	day := today.Format(time.DateOnly)
	fixtures := []struct {
		id, owner, admin   int
		label, remark, tag string
		frozen, logDollars float64
	}{
		{51, 8, 7, "blue", "normal note", "t-blue", 2, 0.5},
		{52, 19, 7, "orange", "special note", "t-spend", 4, 1},
		{53, 8, 7, "green", "another note", "t-other", 0, 0},
		{54, 19, 6, "foreign", "another admin", "t-foreign", 999, 1},
		{55, 8, 7, "red", "tie note", "t-tie", 5, 0},
	}
	for _, f := range fixtures {
		cid := f.id * 10
		quota := f.frozen * 500000
		create(&models.Supply{
			Id: f.id, Label: f.label, Type: 14, GroupID: env.group.Id,
			OwnerUserId: f.owner, AdminId: f.admin, Remark: f.remark,
			BilledAt: today.Unix() + 100, Proxy: "http://proxy-user:proxy-private@proxy.example",
		})
		spec, _ := json.Marshal(Spec{
			BaseURL: "https://signed-user:base-private@provider.example:9443/v1/path-private?key=query-private#fragment-private",
			Extra:   newapi.Extra{Setting: `{"proxy":"http://proxy-user:proxy-private@proxy.example","rpm_limit":10}`},
		})
		create(&models.Channel{
			Id: cid, SupplyId: &f.id, OwnerUserId: f.owner, AdminId: f.admin, Name: "test " + f.label,
			Spec: spec, CachedUsedQuota: &quota,
		})
		if err := env.db.Model(&models.Channel{}).Where("id = ?", cid).Updates(map[string]any{
			"admin_tag": f.tag, "priority_boost": f.id == 52,
		}).Error; err != nil {
			t.Fatal(err)
		}
		if f.id == 52 {
			if err := env.db.Model(&models.Channel{}).Where("id = ?", cid).UpdateColumn("cost_priority", 7).Error; err != nil {
				t.Fatal(err)
			}
		}
		create(&models.SettleBill{Id: f.id, SupplyId: f.id, BillDate: day, Status: models.BillUnsettled, FaceUsd: f.frozen})
		create(&models.SettleBillChannel{BillId: f.id, ChannelId: cid, FaceUsd: f.frozen})
		if f.logDollars != 0 {
			create(&models.RequestLog{
				PoolId: 901, LogId: int64(cid), SupplyId: int64(f.id), ChannelId: int64(cid),
				CreatedAt: today.Unix() + 200, Type: models.RequestLogConsume, Quota: int64(f.logDollars * 500000),
			})
		}
	}
	ctx := context.Background()
	caller := Caller{UserID: 7}
	svc := Service{}
	if err := svc.SetKeySettlementNote(ctx, env.db, Caller{UserID: 7, AllData: true}, 520, "monthly invoice"); err != nil {
		t.Fatal(err)
	}
	query := ListQuery{FlatView: true, KeyManagement: true, Sort: "spend_desc", PageSize: 1, StartDate: day, EndDate: day}
	fetch := func(q ListQuery) *ChannelPage {
		t.Helper()
		page, err := svc.ListPage(ctx, caller, q)
		if err != nil {
			t.Fatal(err)
		}
		return page
	}
	for i, wantID := range []int{550, 520, 510, 530} {
		q := query
		q.PageIndex = i + 1
		page := fetch(q)
		if len(page.List) != 1 || page.List[0].ID != wantID || page.Count != 4 ||
			page.Usage.PeriodUsedDollar == nil || *page.Usage.PeriodUsedDollar != 12.5 {
			t.Fatalf("page %d: ids/count/spend %+v, usage %+v", i+1, page, page.Usage)
		}
		if wantID != 520 {
			body, err := json.Marshal(page.List[0])
			if err != nil || !strings.Contains(string(body), `"cost_priority":null`) {
				t.Fatalf("missing unset cost priority for #%d: %v", wantID, err)
			}
		}
	}
	minSpend := 4.0
	query.MinSpend = &minSpend
	query.PageIndex = 2
	page := fetch(query)
	if page.Count != 2 || len(page.List) != 1 || page.List[0].ID != 520 ||
		page.Usage.UsedDollar != 9 || *page.Usage.PeriodUsedDollar != 10 || *page.Usage.MonthUsedDollar != 10 ||
		!slices.Equal(page.AdminTags, []string{"t-spend", "t-tie"}) {
		t.Fatalf("filtered %+v, usage %+v", page, page.Usage)
	}
	row := page.List[0]
	if err := svc.PopulateChannelSpend(ctx, page.List, day, day); err != nil || page.List[0].PeriodUsedDollar == nil || *page.List[0].PeriodUsedDollar != 5 {
		t.Fatalf("row period spending %+v, error %v", page.List, err)
	}
	meta := row.KeyManagementMetadata
	if meta == nil || meta.SupplierName != "供应商甲" || meta.SupplierID != 8 || meta.SubAccountName != "子供应商一" ||
		meta.SubAccountID != 19 || meta.ChannelGroupName != env.group.Name || meta.ChannelGroupID != env.group.Id ||
		meta.CostPrice == nil || *meta.CostPrice != price || !meta.PriorityBoost || meta.AdminTag != "t-spend" ||
		meta.SettlementNote != "monthly invoice" || meta.CostPriority == nil || *meta.CostPriority != 7 {
		t.Fatalf("row metadata %+v", meta)
	}
	if row.BaseURL == nil || *row.BaseURL != "https://provider.example:9443" || row.EditSetting == nil || row.EditSetting.RpmLimit != 10 {
		t.Fatalf("sanitized base URL or RPM setting missing")
	}
	if body, err := json.Marshal(row); err != nil || strings.Contains(string(body), "-private") {
		t.Fatal("credential material was present in the serialized management row")
	}
	query.PageIndex = 1
	query.MinSpend = nil
	for _, f := range []struct {
		query ListQuery
		count int64
	}{
		{ListQuery{Name: "special note"}, 1},
		{ListQuery{Name: "monthly invoice"}, 1},
		{ListQuery{Name: "子供应商一"}, 1},
		{ListQuery{Name: "供应商甲"}, 4},
		{ListQuery{Name: "520"}, 1},
		{ListQuery{Name: "test orange"}, 1},
		{ListQuery{AdminTag: "t-spend"}, 1},
		{ListQuery{Name: "another admin"}, 0},
	} {
		q := query
		q.Name, q.AdminTag = f.query.Name, f.query.AdminTag
		if p := fetch(q); p.Count != f.count {
			t.Fatalf("filter name=%q tag=%q count %d, want %d", q.Name, q.AdminTag, p.Count, f.count)
		}
	}
	previous := today.AddDate(0, 0, -1).Format(time.DateOnly)
	query.StartDate, query.EndDate = previous, previous
	query.MinSpend = &minSpend
	if p := fetch(query); p.Count != 0 || *p.Usage.PeriodUsedDollar != 0 || *p.Usage.MonthUsedDollar != 0 {
		t.Fatalf("minimum spend must apply to the selected period before the summary, page %+v", p)
	}
	if _, err := svc.ListPage(ctx, Caller{UserID: 8, Supplier: true}, query); statusOfKeyViewError(err) != http.StatusForbidden {
		t.Fatal("supplier unexpectedly queried the management view")
	}
	for _, amount := range []float64{-1, math.Inf(1), math.NaN()} {
		query.MinSpend = &amount
		if _, err := svc.ListPage(ctx, caller, query); statusOfKeyViewError(err) != http.StatusBadRequest {
			t.Fatal("invalid minimum spend accepted")
		}
	}
}

func statusOfKeyViewError(err error) int {
	var domain *connection.Error
	if errors.As(err, &domain) {
		return domain.Status
	}
	return 0
}

func TestKeyManagementOrigin(t *testing.T) {
	for input, output := range map[string]string{
		"https://user:password@provider.example/v1/secret?key=token#private": "https://provider.example",
		"http://[2001:db8::1]:8443/api":                                      "http://[2001:db8::1]:8443",
		"https://api.example":                                                "https://api.example",
		"ftp://user:password@api.example":                                    "",
		"//api.example/secret":                                               "",
		"https:opaque-secret":                                                "",
		"https:///no-host":                                                   "",
	} {
		t.Run(fmt.Sprint(len(input), "-", output), func(t *testing.T) {
			got := ""
			if origin := keyManagementOrigin(input); origin != nil {
				got = *origin
			}
			if got != output {
				t.Errorf("origin = %q, want %q", got, output)
			}
		})
	}
}
