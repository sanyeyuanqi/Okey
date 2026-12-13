package channels

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

func TestBatchAdminTagChangesOnlySelectedActiveChannels(t *testing.T) {
	db := gateDB(t)
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	channels := []models.Channel{{Label: "batch-a", WantStatus: 1}, {Label: "batch-b", WantStatus: 2}, {Label: "batch-c", WantStatus: 1}}
	if err := db.Create(&channels).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&channels[2]).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := Service{}
	admin := Caller{UserID: 1, AllData: true}
	ids := []int{channels[0].Id, channels[1].Id}
	if _, err := svc.BatchSetAdminTag(ctx, db, Caller{UserID: 2}, ids, "自定义"); err == nil {
		t.Fatal("allowed a scoped caller")
	}
	if _, err := svc.BatchSetAdminTag(ctx, db, admin, []int{ids[0], channels[2].Id}, "自定义"); err == nil {
		t.Fatal("allowed a deleted channel")
	}
	if got, err := svc.BatchSetAdminTag(ctx, db, admin, append(ids, ids[0]), " 自定义 "); err != nil || got != 2 {
		t.Fatalf("saved %d tags: %v", got, err)
	}
	var stored []models.Channel
	if err := db.Order("id").Find(&stored).Error; err != nil || len(stored) != 2 {
		t.Fatalf("load result: %+v %v", stored, err)
	}
	for i, row := range stored {
		if row.Label != channels[i].Label || row.WantStatus != channels[i].WantStatus || row.AdminTag != "自定义" {
			t.Fatalf("incorrect channel data after tagging: %+v", row)
		}
	}
	if got, err := svc.BatchSetAdminTag(ctx, db, admin, ids, ""); err != nil || got != 2 {
		t.Fatalf("cleared %d tags: %v", got, err)
	}
	var events []models.AuditLog
	if err := db.Find(&events).Error; err != nil || len(events) != 2 || strings.Contains(string(events[0].Detail), "自定义") {
		t.Fatalf("unexpected tag audit events: %+v %v", events, err)
	}
}

type priorityTestSite struct {
	newapi.PoolAPI
	current   int64
	requested int64
	refuse    bool
}

func (s *priorityTestSite) SetChannelPriority(_ context.Context, _ int, value int64) error {
	s.requested = value
	if s.refuse {
		return errors.New("upstream error must stay on the server")
	}
	s.current = value
	return nil
}

func (s *priorityTestSite) Channel(_ context.Context, id int) (newapi.Channel, error) {
	return newapi.Channel{ID: id, Priority: &s.current}, nil
}

func TestSyncChannelPriorityRequiresReadbackFromEverySite(t *testing.T) {
	db := gateDB(t)
	if err := db.AutoMigrate(&models.AuditLog{}, &models.Template{}); err != nil {
		t.Fatal(err)
	}
	sitePriority := 31
	pools := []models.Pool{{Name: "A", BaseUrl: "https://a.example.invalid", PushPriority: &sitePriority}, {Name: "B", BaseUrl: "https://b.example.invalid"}}
	if err := db.Create(&pools).Error; err != nil {
		t.Fatal(err)
	}
	tpl := models.Template{Name: "existing template", Priority: 10}
	if err := db.Create(&tpl).Error; err != nil {
		t.Fatal(err)
	}
	ch := models.Channel{TemplateId: &tpl.Id, Spec: json.RawMessage(`{"priority":4}`)}
	if err := db.Create(&ch).Error; err != nil {
		t.Fatal(err)
	}
	a, b := &priorityTestSite{current: 5}, &priorityTestSite{current: 8, refuse: true}
	previous := runtime.SwapPools(connection.Fixed(&connection.Pool{ID: int64(pools[0].Id), API: a},
		&connection.Pool{ID: int64(pools[1].Id), API: b}))
	t.Cleanup(func() { runtime.SwapPools(previous) })
	for i, pool := range pools {
		remoteID := 100 + i
		if err := db.Create(&models.ChannelPlacement{ChannelId: ch.Id, PoolId: int64(pool.Id),
			NewapiChannelId: &remoteID, State: models.PlacementCreated}).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	svc := Service{}
	admin := Caller{UserID: 1, AllData: true}
	boost := true
	result, err := svc.SyncPriority(ctx, db, admin, ch.Id, &boost)
	if err != nil || result.AllSynced || result.PriorityBoost || len(result.Results) != 2 ||
		!result.Results[0].Success || result.Results[1].Success || a.current != 6 || b.current != 8 ||
		strings.Contains(result.Results[1].Message, "upstream") {
		t.Fatalf("partial sync: %+v %v", result, err)
	}
	b.refuse = false
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, &boost)
	if err != nil || !result.AllSynced || !result.PriorityBoost || a.current != 6 || b.current != 9 {
		t.Fatalf("boost retry: %+v %v", result, err)
	}
	boost = false
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, &boost)
	if err != nil || !result.AllSynced || result.PriorityBoost || a.current != 5 || b.current != 8 {
		t.Fatalf("restore distinct original site priorities: %+v %v", result, err)
	}
	boost = true
	if _, err := svc.SyncPriority(ctx, db, admin, ch.Id, &boost); err != nil {
		t.Fatal(err)
	}
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, nil)
	if err != nil || !result.AllSynced || !result.PriorityBoost || a.current != 32 || b.current != 11 {
		t.Fatalf("priority recalculation: %+v %v", result, err)
	}
	boost = false
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, &boost)
	if err != nil || !result.AllSynced || result.PriorityBoost || a.current != 31 || b.current != 10 {
		t.Fatalf("restore recalculated site priorities: %+v %v", result, err)
	}

	// A cost rank is persisted only after both upstream sites confirm it.
	if err := db.AutoMigrate(&models.PortalProfile{}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"CREATE TABLE sys_user (user_id INTEGER PRIMARY KEY, create_by INTEGER, status TEXT, deleted_at INTEGER)",
		"INSERT INTO sys_user VALUES (81,0,'2',0),(82,0,'2',0)",
		"INSERT INTO nasub_portal_profile (user_id, level, cost_price) VALUES (81,1,0.5),(82,1,0.9)",
		"INSERT INTO nasub_channel (id, owner_user_id, want_status, deleted_at) VALUES (99,82,1,0)",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Model(&ch).Updates(map[string]any{"owner_user_id": 81, "want_status": 1}).Error; err != nil {
		t.Fatal(err)
	}
	verifyCost := func(want *int64) {
		t.Helper()
		var stored models.Channel
		if err := db.First(&stored, ch.Id).Error; err != nil {
			t.Fatal(err)
		}
		if want == nil && stored.CostPriority != nil || want != nil && (stored.CostPriority == nil || *stored.CostPriority != *want) {
			t.Fatalf("stored cost rank = %v, want %v", stored.CostPriority, want)
		}
	}
	b.refuse = true
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, nil)
	if err != nil || result.AllSynced || a.current != 2 || b.current != 10 {
		t.Fatalf("partial cost priority sync: %+v %v", result, err)
	}
	verifyCost(nil)
	b.refuse = false
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, nil)
	if err != nil || !result.AllSynced || result.PriorityBoost || a.current != 2 || b.current != 2 {
		t.Fatalf("apply common cost priority: %+v %v", result, err)
	}
	rank := int64(2)
	verifyCost(&rank)
	// Changing the supplier's price has no effect until a recalculation.
	if err := db.Model(&models.PortalProfile{}).Where("user_id = 81").Update("cost_price", nil).Error; err != nil {
		t.Fatal(err)
	}
	boost = true
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, &boost)
	if err != nil || !result.AllSynced || !result.PriorityBoost || a.current != 3 || b.current != 3 {
		t.Fatalf("boost uses the saved cost priority: %+v %v", result, err)
	}
	verifyCost(&rank)
	boost = false
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, &boost)
	if err != nil || !result.AllSynced || result.PriorityBoost || a.current != 2 || b.current != 2 {
		t.Fatalf("close boost and restore cost priority: %+v %v", result, err)
	}
	verifyCost(&rank)
	result, err = svc.SyncPriority(ctx, db, admin, ch.Id, nil)
	if err != nil || !result.AllSynced || result.PriorityBoost || a.current != 31 || b.current != 10 {
		t.Fatalf("remove unconfigured cost rank and return to site rules: %+v %v", result, err)
	}
	verifyCost(nil)
}
