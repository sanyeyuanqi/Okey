package service

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/dto"
)

func TestPoolRuleHistoryAndStaleEditor(t *testing.T) {
	ctx := context.Background()
	db := proxyPoolDB(t)
	if err := db.AutoMigrate(&models.Pool{}, &models.PoolPushRuleHistory{}, &models.Template{}, &models.TypeModels{}, &models.CategoryModels{}); err != nil {
		t.Fatal(err)
	}
	pool := models.Pool{Name: "Main", BaseUrl: "https://main.example", AcceptNew: true}
	other := models.Pool{Name: "Other", BaseUrl: "https://other.example"}
	if err := db.Create(&[]*models.Pool{&pool, &other}).Error; err != nil {
		t.Fatal(err)
	}
	s := Pools{Service: service.Service{Orm: db}}
	var initial dto.PoolView
	if err := s.Get(pool.Id, &initial); err != nil || initial.CategoryRules == nil || initial.IntakeRevision != 0 {
		t.Fatalf("initial rules %+v, err %v", initial.CategoryRules, err)
	}
	req := dto.PoolsUpdateReq{Id: pool.Id, PoolsControl: dto.PoolsControl{
		IntakeRevision: &initial.IntakeRevision, AcceptedCategories: json.RawMessage("null"),
		CategoryRules: models.PoolCategoryRules{"openai": {UpstreamGroup: " vip ", Discount: 0.85}},
	}}
	if _, err := s.Update(ctx, &req, 2, "editor"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Update(ctx, &req, 3, "stale"); !errors.Is(err, connection.ErrConflict) {
		t.Fatalf("stale browser save: %v", err)
	}
	var saved dto.PoolView
	if err := s.Get(pool.Id, &saved); err != nil || saved.IntakeRevision != 1 || saved.CategoryRules["openai_gpt"].UpstreamGroup != "vip" {
		t.Fatalf("saved rules %+v, err %v", saved.CategoryRules, err)
	}
	req.IntakeRevision = &saved.IntakeRevision
	if _, err := s.Update(ctx, &req, 3, "no change"); err != nil {
		t.Fatal(err)
	}
	req.AcceptedCategories = json.RawMessage("[]")
	req.CategoryRules = nil // omitted: keep the override for a future re-add
	if _, err := s.Update(ctx, &req, 4, "second editor"); err != nil {
		t.Fatal(err)
	}
	latest, count, err := s.PushRuleHistory(ctx, pool.Id, 1, 1)
	if err != nil || count != 2 || len(latest) != 1 {
		t.Fatalf("history count %d, page %v, err %v", count, latest, err)
	}
	h := latest[0]
	if h.ChangedBy != "second editor" || h.Revision != 2 || h.ChangedAt.IsZero() ||
		h.Before == nil || h.Before.AcceptedCategories != nil || h.After.AcceptedCategories == nil ||
		h.After.CategoryRules["openai_gpt"].Discount != 0.85 {
		t.Fatalf("wrong before/after: %+v", h)
	}
	first, _, err := s.PushRuleHistory(ctx, pool.Id, 2, 1)
	if err != nil || len(first) != 1 || first[0].ChangedBy != "editor" || first[0].Before == nil ||
		first[0].Before.IntakeConfigured || !first[0].After.IntakeConfigured || first[0].After.CategoryRules["openai_gpt"].Discount != 0.85 {
		t.Fatalf("first page: %+v, err %v", first, err)
	}
	empty, count, err := s.PushRuleHistory(ctx, other.Id, 1, 10)
	if err != nil || count != 0 || len(empty) != 0 {
		t.Fatal("history visible across instances")
	}
	// A failure writing the audit snapshot rolls back both the rule values and the revision.
	if err := db.Exec("CREATE TRIGGER reject_history BEFORE INSERT ON nasub_pool_push_rule_history BEGIN SELECT RAISE(ABORT, 'test failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	revision := h.Revision
	req.IntakeRevision, req.CategoryRules = &revision, models.PoolCategoryRules{}
	if _, err := s.Update(ctx, &req, 5, "failed"); err == nil {
		t.Fatal("expected failed history write")
	}
	var afterFailure dto.PoolView
	if err := s.Get(pool.Id, &afterFailure); err != nil || afterFailure.IntakeRevision != revision || afterFailure.CategoryRules["openai_gpt"].Discount != 0.85 {
		t.Fatalf("partial rule write after failure: %+v, err %v", afterFailure.CategoryRules, err)
	}
}

func TestPoolRuleGroupsRoundTripLegacyRowsAndHistory(t *testing.T) {
	db := proxyPoolDB(t)
	if err := db.AutoMigrate(&models.Pool{}, &models.PoolPushRuleHistory{}, &models.TypeModels{}, &models.CategoryModels{}); err != nil {
		t.Fatal(err)
	}
	pool := models.Pool{Name: "Main", BaseUrl: "https://main.example", IntakeRevision: 1}
	if err := db.Create(&pool).Error; err != nil {
		t.Fatal(err)
	}
	const oldRule = `{"openai_gpt":{"upstream_group":"region,A","discount":1}}`
	if err := db.Model(&pool).UpdateColumn("category_rules", oldRule).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO nasub_pool_push_rule_history (pool_id, revision, changed_at, after_rules) VALUES (?, 1, CURRENT_TIMESTAMP, ?)",
		pool.Id, `{"category_rules":`+oldRule+`}`).Error; err != nil {
		t.Fatal(err)
	}
	s := Pools{Service: service.Service{Orm: db}}
	checkWire := func(rule models.PoolCategoryRule, want ...string) {
		t.Helper()
		raw, err := json.Marshal(rule)
		var got struct {
			First    string   `json:"upstream_group"`
			All      []string `json:"upstream_groups"`
			Reject   *bool    `json:"rejectDuplicateKey"`
			Excluded []string `json:"excluded_models"`
		}
		if err != nil || json.Unmarshal(raw, &got) != nil || got.Reject == nil || *got.Reject ||
			got.Excluded == nil || len(got.Excluded) != 0 || got.First != want[0] || !slices.Equal(got.All, want) {
			t.Fatalf("expected groups %v in response, got %s, err %v", want, raw, err)
		}
	}
	var view dto.PoolView
	if err := s.Get(pool.Id, &view); err != nil {
		t.Fatal(err)
	}
	checkWire(view.CategoryRules["openai_gpt"], "region,A")
	req := dto.PoolsUpdateReq{Id: pool.Id, PoolsControl: dto.PoolsControl{IntakeRevision: &view.IntakeRevision, CategoryRules: models.PoolCategoryRules{
		"openai_gpt": {Discount: 0.8, UpstreamGroups: []string{" region,A ", "北美", "北美", ""}},
	}}}
	if _, err := s.Update(t.Context(), &req, 4, "editor"); err != nil {
		t.Fatal(err)
	}
	history, count, err := s.PushRuleHistory(t.Context(), pool.Id, 1, 10)
	if err != nil || count != 2 || len(history) != 2 || history[0].Revision != 2 || history[0].Before == nil {
		t.Fatalf("unexpected history %+v, err %v", history, err)
	}
	checkWire(history[1].After.CategoryRules["openai_gpt"], "region,A")
	checkWire(history[0].Before.CategoryRules["openai_gpt"], "region,A")
	checkWire(history[0].After.CategoryRules["openai_gpt"], "region,A", "北美")
	if err := s.Get(pool.Id, &view); err != nil {
		t.Fatal(err)
	}
	checkWire(view.CategoryRules["openai_gpt"], "region,A", "北美")
}

func TestDuplicatePolicyPersistsPerCategoryAcrossOldAndNewEditors(t *testing.T) {
	ctx := t.Context()
	db := proxyPoolDB(t)
	if err := db.AutoMigrate(&models.Pool{}, &models.PoolPushRuleHistory{}, &models.TypeModels{}, &models.CategoryModels{}); err != nil {
		t.Fatal(err)
	}
	site := models.Pool{Name: "site", BaseUrl: "https://site.example"}
	if err := db.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	s := Pools{Service: service.Service{Orm: db}}
	save := func(rules string, reject bool, revision int) {
		t.Helper()
		req := dto.PoolsUpdateReq{Id: site.Id}
		if err := json.Unmarshal([]byte(`{"category_rules":`+rules+`}`), &req.PoolsControl); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Update(ctx, &req, 9, "operator"); err != nil {
			t.Fatal(err)
		}
		var got dto.PoolView
		if err := s.Get(site.Id, &got); err != nil || got.IntakeRevision != revision ||
			got.CategoryRules["azure_claude"].RejectDuplicateKey != reject || got.CategoryRules["azure_gpt"].RejectDuplicateKey {
			t.Fatalf("unexpected saved rules: %+v / %v", got.CategoryRules, err)
		}
	}
	save(`{"azure_claude":{"discount":1,"rejectDuplicateKey":true}}`, true, 1)
	save(`{"azure_claude":{"discount":1,"rejectDuplicateKey":true}}`, true, 1)
	save(`{"azure_claude":{"discount":0.9},"azure_gpt":{"discount":1,"rejectDuplicateKey":false}}`, true, 2)
	save(`{}`, true, 3)
	save(`{"azure_claude":{"discount":1,"rejectDuplicateKey":false}}`, false, 4)
	rows, count, err := s.PushRuleHistory(ctx, site.Id, 1, 10)
	if err != nil || count != 4 || len(rows) != 4 || rows[0].Before == nil ||
		!rows[0].Before.CategoryRules["azure_claude"].RejectDuplicateKey || rows[0].After.CategoryRules["azure_claude"].RejectDuplicateKey {
		t.Fatalf("duplicate policy missing from history: %+v / %v", rows, err)
	}
}

func TestPoolExcludedModelsRoundTripAndHistory(t *testing.T) {
	ctx := t.Context()
	db := proxyPoolDB(t)
	if err := db.AutoMigrate(&models.Pool{}, &models.PoolPushRuleHistory{}, &models.TypeModels{}, &models.CategoryModels{}); err != nil {
		t.Fatal(err)
	}
	site := models.Pool{Name: "site", BaseUrl: "https://site.example"}
	if err := db.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	s := Pools{Service: service.Service{Orm: db}}
	save := func(rules string, revision int, want ...string) {
		t.Helper()
		req := dto.PoolsUpdateReq{Id: site.Id}
		if err := json.Unmarshal([]byte(rules), &req.CategoryRules); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Update(ctx, &req, 9, "operator"); err != nil {
			t.Fatal(err)
		}
		var got dto.PoolView
		if err := s.Get(site.Id, &got); err != nil || got.IntakeRevision != revision ||
			!slices.Equal(got.CategoryRules["azure_claude"].ExcludedModels, want) ||
			len(got.CategoryRules["azure_gpt"].ExcludedModels) != 0 {
			t.Fatalf("saved exclusions at revision %d: %+v / %v", got.IntakeRevision, got.CategoryRules, err)
		}
		if len(want) == 0 && len(got.CategoryRules) != 0 {
			t.Fatalf("empty override not removed: %+v", got.CategoryRules)
		}
	}
	save(`{"azure_claude":{"discount":1,"excluded_models":[" m-1 ","M-1","m-1"]}}`, 1, "m-1", "M-1")
	save(`{"azure_claude":{"discount":1,"excluded_models":["M-1","m-1"]}}`, 1, "m-1", "M-1")
	save(`{"azure_claude":{"discount":0.9},"azure_gpt":{"discount":1}}`, 2, "m-1", "M-1")
	save(`{}`, 3, "m-1", "M-1")
	save(`{"azure_claude":{"discount":1,"excluded_models":["m-2"]}}`, 4, "m-2")
	save(`{"azure_claude":{"discount":1,"excluded_models":[]}}`, 5)

	rows, count, err := s.PushRuleHistory(ctx, site.Id, 1, 10)
	if err != nil || count != 5 || len(rows) != 5 || rows[0].Before == nil || rows[1].Before == nil ||
		!slices.Equal(rows[1].Before.CategoryRules["azure_claude"].ExcludedModels, []string{"m-1", "M-1"}) ||
		!slices.Equal(rows[1].After.CategoryRules["azure_claude"].ExcludedModels, []string{"m-2"}) ||
		!slices.Equal(rows[0].Before.CategoryRules["azure_claude"].ExcludedModels, []string{"m-2"}) ||
		len(rows[0].After.CategoryRules) != 0 {
		t.Fatalf("unexpected exclusion history: %+v / %v", rows, err)
	}
}
