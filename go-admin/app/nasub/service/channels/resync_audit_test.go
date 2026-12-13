package channels

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
)

func TestResyncAuditTerminalStates(t *testing.T) {
	db := syncSupplyDB(t)
	if err := db.AutoMigrate(&models.ResyncJob{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, started := range []int64{1, 2} {
		if err := db.Create(&models.ResyncJob{State: "running", StartedAt: started}).Error; err != nil {
			t.Fatal(err)
		}
	}
	ResyncProgress(ctx, db, 2, 1, 3, 2, 1, 0, 20)
	FinishResyncJob(ctx, db, 2, "done", "private error", "private orphan list", 5)
	FinishResyncJob(ctx, db, 1, "done", "", "", 0) // already superseded
	FinishResyncJob(ctx, db, 2, "failed", "", "", 0)
	FinishResyncJob(ctx, db, 3, "failed", "", "", 0) // no such job
	if err := db.Create(&models.ResyncJob{State: "running", StartedAt: 3}).Error; err != nil {
		t.Fatal(err)
	}
	FinishResyncJob(ctx, db, 3, "failed", "private failure", "", 0)
	rows, total, err := audit.Page(db, audit.PageQuery{WritesOnly: true})
	if err != nil || total != 3 || len(rows) != 3 {
		t.Fatalf("result events=%d rows=%d err=%v", total, len(rows), err)
	}
	seen := map[string]bool{}
	for _, row := range rows {
		var detail map[string]any
		if err := json.Unmarshal(row.Detail, &detail); err != nil {
			t.Fatal(err)
		}
		if row.ActorName != "system" || row.Action != "channel.resync.finish" || row.TargetType != "resync_job" ||
			seen[row.TargetId] || row.Success != (row.TargetId == "2") || strings.Contains(string(row.Detail), "private") {
			t.Fatalf("unexpected result %+v details=%v", row, detail)
		}
		seen[row.TargetId] = true
		if row.TargetId == "2" {
			if detail["state"] != "done" || detail["job_id"] != float64(2) || detail["failed_pages"] != float64(1) ||
				detail["refreshed"] != float64(20) || detail["orphan_count"] != float64(5) {
				t.Fatalf("partial result %v", detail)
			}
		} else if detail["state"] != "failed" {
			t.Fatalf("failed result %v", detail)
		}
	}
}

func TestResyncAuditStaleCleanupOnlyAfterCommit(t *testing.T) {
	db := syncSupplyDB(t)
	if err := db.AutoMigrate(&models.ResyncJob{}); err != nil {
		t.Fatal(err)
	}
	ctx := audit.WithRequestInfo(context.Background(), audit.RequestInfo{
		ActorID: 42, ActorName: "admin", Method: "POST", Route: "/api/v1/nasub/channels/resync",
	})
	for _, started := range []int64{1, time.Now().Unix()} {
		if err := db.Create(&models.ResyncJob{State: "running", StartedAt: started}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := StartResyncJob(ctx, db, 42, "admin"); !errors.Is(err, ErrResyncBusy) {
		t.Fatalf("busy trigger: %v", err)
	}
	if auditCount(t, db, "channel.resync.finish") != 0 {
		t.Fatal("rolled-back cleanup was audited")
	}
	if err := db.Model(&models.ResyncJob{}).Where("id = 2").Update("state", "done").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := StartResyncJob(ctx, db, 42, "admin"); err != nil {
		t.Fatal(err)
	}
	FinishResyncJob(ctx, db, 1, "done", "", "", 0)
	var rows []models.AuditLog
	if err := db.Find(&rows).Error; err != nil || len(rows) != 1 || rows[0].ActorName != "system" ||
		rows[0].Success || rows[0].TargetId != "1" || strings.Contains(string(rows[0].Detail), "http_") {
		t.Fatalf("interruption events=%+v err=%v", rows, err)
	}
}
