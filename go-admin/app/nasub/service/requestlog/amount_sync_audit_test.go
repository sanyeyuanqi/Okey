package requestlog

import (
	"context"
	"encoding/json"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
)

func TestAmountSyncAuditOnlyCommittedVersions(t *testing.T) {
	db := testDB(t)
	if err := db.AutoMigrate(&models.AmountSyncRequest{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := db.Create(&models.AmountSyncRequest{ID: amountSyncID, Version: 7, State: "running"}).Error; err != nil {
		t.Fatal(err)
	}
	// A resumed pass and a late writer share the same singleton job row.
	if job, err := ClaimAmountSync(ctx, db, nil); err != nil || job == nil || job.Version != 7 {
		t.Fatalf("claim after restart: job=%v err=%v", job, err)
	}
	finish := func(version int64, state string) {
		t.Helper()
		if err := FinishAmountSync(ctx, db, nil, version, state); err != nil {
			t.Fatal(err)
		}
	}
	finish(6, "failed")
	finish(7, "done")
	finish(7, "failed")
	if err := db.Model(&models.AmountSyncRequest{}).Where("id = ?", amountSyncID).
		Updates(map[string]any{"state": "running", "version": 8}).Error; err != nil {
		t.Fatal(err)
	}
	finish(7, "done")
	finish(8, "failed")
	rows, total, err := audit.Page(db, audit.PageQuery{WritesOnly: true})
	if err != nil || total != 2 || len(rows) != 2 {
		t.Fatalf("result events=%d rows=%d err=%v", total, len(rows), err)
	}
	for i, row := range rows {
		var detail map[string]any
		if err := json.Unmarshal(row.Detail, &detail); err != nil {
			t.Fatal(err)
		}
		if row.ActorName != "system" || row.Action != "amount_sync.finish" || row.TargetType != "amount_sync" ||
			row.Success != (i == 1) || len(detail) != 2 || detail["version"] != float64(8-i) ||
			detail["state"] != []string{"failed", "done"}[i] {
			t.Fatalf("unexpected result %+v detail=%v", row, detail)
		}
	}
}
