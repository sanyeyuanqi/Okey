package worker

import (
	"context"
	"encoding/json"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

func syncAuditRows(t *testing.T, p *Pusher) []models.AuditLog {
	t.Helper()
	var rows []models.AuditLog
	if err := p.DB.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ActorName != "system" || row.Action != "channel.sync" || row.TargetType != "channel" || !row.Success {
			t.Fatalf("unexpected sync event %+v", row)
		}
	}
	return rows
}

func TestChannelSyncAuditBatch(t *testing.T) {
	for _, tc := range []struct {
		name    string
		changed int
		want    int
	}{
		{"confirmed", 2, 2},
		{"single fallback", 1, 1},
		{"unconfirmed", -1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := &verifyAPI{multiPageAPI: &multiPageAPI{}, batchChanged: tc.changed, skip: map[int]bool{502: true}}
			p, _ := batchPusher(t, api)
			if err := p.DB.AutoMigrate(&models.AuditLog{}); err != nil {
				t.Fatal(err)
			}
			seedStatusJob(t, p, 40501, 501, 1)
			seedStatusJob(t, p, 40502, 502, 1)
			seedStatusJob(t, p, 40503, 503, 2) // already at the target
			if !p.drainStatusBatch(context.Background()) {
				t.Fatal("batch not taken")
			}
			rows := syncAuditRows(t, p)
			if len(rows) != tc.want {
				t.Fatalf("events=%+v, want %d", rows, tc.want)
			}
			for i, row := range rows {
				if row.TargetId != []string{"40501", "40502"}[i] {
					t.Fatalf("unexpected change %s", row.TargetId)
				}
			}
		})
	}
}

func TestChannelSyncAuditSkipsNoopAndLostLease(t *testing.T) {
	p, pool := batchPusher(t, &verifyAPI{multiPageAPI: &multiPageAPI{}, skip: map[int]bool{502: true}})
	if err := p.DB.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	seedStatusJob(t, p, 40501, 501, 1)
	seedStatusJob(t, p, 40502, 502, 2)
	for _, j := range []channels.Job{
		{ChannelID: 40501, PoolID: 86, NewAPIID: 501, StatusDirty: true, WantStatus: 2, Lease: statusOf(t, p, 40501).due + 60},
		{ChannelID: 40502, PoolID: 86, NewAPIID: 502, StatusDirty: true, WantStatus: 2, Lease: statusOf(t, p, 40502).due},
		{ChannelID: 404, PoolID: 86, NewAPIID: 503, StatusDirty: true, WantStatus: 2},
	} {
		if err := p.reconcile(context.Background(), pool, j); err != nil {
			t.Fatal(err)
		}
	}
	if rows := syncAuditRows(t, p); len(rows) != 0 || !statusOf(t, p, 40501).dirty || statusOf(t, p, 40502).dirty {
		t.Fatalf("expected only cleanup of the unchanged job, events=%+v", rows)
	}
}

type syncConfigAPI struct{ *keysAPI }

func (s syncConfigAPI) SetKey(context.Context, int, string, string, string, newapi.Extra) error {
	return nil
}

func TestChannelSyncAuditOnlyActualKeyToggles(t *testing.T) {
	p, pool := batchPusher(t, &verifyAPI{})
	if err := p.DB.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	lead := &keysAPI{keys: []newapi.KeyStatus{{Status: 1}}}
	target := &keysAPI{keys: []newapi.KeyStatus{{Status: 0}}}
	pool.API = syncConfigAPI{target}
	p.Pools = func() *connection.Pools { return connection.Fixed(&connection.Pool{ID: 85, API: lead}, pool) }
	for i := range 2 {
		id := 40700 + i
		seedPlacement(t, p.DB, id, 85, "created", idPtr(11+i))
		target.keys[0].Status = i
		pl := models.ChannelPlacement{ChannelId: id, PoolId: 86, State: "created", NewapiChannelId: idPtr(21 + i),
			KeysDirty: true, ConfigDirty: i == 0, NextAttemptAt: 99}
		if err := p.DB.Create(&pl).Error; err != nil {
			t.Fatal(err)
		}
		j := channels.Job{ChannelID: id, PoolID: 86, NewAPIID: 21 + i, Lease: 99, KeysDirty: true, ConfigDirty: i == 0}
		if err := p.reconcile(context.Background(), pool, j); err != nil {
			t.Fatal(err)
		}
	}
	rows := syncAuditRows(t, p)
	if len(rows) != 1 || rows[0].TargetId != "40700" || len(target.toggled) != 1 {
		t.Fatalf("sync events=%+v, toggles=%v", rows, target.toggled)
	}
	var detail map[string]any
	if err := json.Unmarshal(rows[0].Detail, &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail) != 3 || detail["pool_id"] != float64(86) || detail["keys_toggled"] != float64(1) || detail["config_synced"] != true {
		t.Fatalf("unexpected detail=%v", detail)
	}
}
