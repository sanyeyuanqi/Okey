package worker

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strconv"
	"testing"

	"go-admin/app/nasub/models"
)

func TestProxyHeartbeatAuditsOnlyStatusChanges(t *testing.T) {
	db := proxyHeartbeatDB(t)
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	item := models.ProxyPoolItem{Host: "private.invalid:80", Username: "private-user", Password: "secret"}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	failure := errors.New("private error from " + item.URL())
	for _, probe := range []struct {
		err      error
		unusable bool
	}{
		{nil, false},     // 0 → 1
		{nil, false},     // 心跳不重复记录
		{failure, false}, // 一次失败仅计数
		{failure, false}, // 1 → 2
		{failure, false}, // 持续不可用
		{nil, false},     // 2 → 1
		{failure, true},  // 1 → 2，无法拨号立即判死
	} {
		writeProbeResult(context.Background(), db, item, 10, probe.err, probe.unusable)
		if err := db.First(&item, item.Id).Error; err != nil {
			t.Fatal(err)
		}
	}

	var logs []models.AuditLog
	if err := db.Order("id").Find(&logs).Error; err != nil {
		t.Fatal(err)
	}
	want := [][2]int{{0, 1}, {1, 2}, {2, 1}, {1, 2}}
	if len(logs) != len(want) {
		t.Fatalf("got %d events, want %d", len(logs), len(want))
	}
	for i, event := range logs {
		if event.ActorId != 0 || event.ActorName != "system" || !event.Success || event.Action != "proxy_pool.status" ||
			event.TargetType != "proxy" || event.TargetId != strconv.Itoa(item.Id) {
			t.Fatalf("unexpected event metadata at %d", i)
		}
		var detail map[string]int
		if err := json.Unmarshal(event.Detail, &detail); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(detail, map[string]int{"proxy_id": item.Id, "from_status": want[i][0], "to_status": want[i][1]}) {
			t.Fatalf("unexpected event detail at %d: %v", i, detail)
		}
	}
}

func TestProxyHeartbeatDoesNotAuditStaleOrFailedUpdates(t *testing.T) {
	db := proxyHeartbeatDB(t)
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	item := models.ProxyPoolItem{Status: 1, LastCheckAt: 100, FailCount: 1}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	stale := item
	stale.Status = 0
	writeProbeResult(ctx, db, stale, 99, nil, false)
	stale = item
	stale.LastCheckAt--
	writeProbeResult(ctx, db, stale, 99, errors.New("late result"), false)
	stale = item
	stale.FailCount++
	writeProbeResult(ctx, db, stale, 99, errors.New("stale failure count"), false)

	if err := db.Exec("CREATE TRIGGER reject_probe BEFORE UPDATE ON nasub_proxy_pool BEGIN SELECT RAISE(ABORT, 'rejected'); END").Error; err != nil {
		t.Fatal(err)
	}
	writeProbeResult(ctx, db, item, 99, errors.New("write fails"), false)
	var current models.ProxyPoolItem
	if err := db.First(&current, item.Id).Error; err != nil {
		t.Fatal(err)
	}
	if current.Status != item.Status || current.FailCount != item.FailCount || current.LastCheckAt != item.LastCheckAt || current.LatencyMs != 0 {
		t.Fatal("stale or failed probe changed the proxy")
	}
	var count int64
	if err := db.Model(&models.AuditLog{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("got %d spurious events", count)
	}
}
