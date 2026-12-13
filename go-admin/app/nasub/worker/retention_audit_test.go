package worker

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
)

func TestAuditPurgeSummarizesPartialAndEmptyRuns(t *testing.T) {
	db := refreshDB(t)
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	rows := make([]models.AuditLog, auditPurgeBatch+1)
	for i := range rows {
		rows[i].CreatedAt = time.Now().Add(-48 * time.Hour)
	}
	if err := db.CreateInBatches(rows, 500).Error; err != nil {
		t.Fatal(err)
	}
	deletes := 0
	if err := db.Callback().Delete().Before("gorm:delete").Register("test:fail_second_batch", func(tx *gorm.DB) {
		deletes++
		if deletes == 2 {
			tx.AddError(errors.New("private failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if n, err := runAuditPurge(ctx, db, time.Hour); err == nil || n != auditPurgeBatch {
		t.Fatalf("partial purge n=%d err=%v", n, err)
	}
	for _, want := range []int{1, 0} {
		if n, err := runAuditPurge(ctx, db, time.Hour); err != nil || n != want {
			t.Fatalf("retry n=%d err=%v", n, err)
		}
	}
	var events []models.AuditLog
	if err := db.Order("id").Find(&events).Error; err != nil || len(events) != 2 {
		t.Fatalf("events=%d err=%v", len(events), err)
	}
	for i, event := range events {
		if event.ActorName != "system" || event.Action != "audit.purge" || event.TargetType != "audit_log" ||
			event.Success != (i == 1) || string(event.Detail) != []string{`{"rows_deleted":5000}`, `{"rows_deleted":1}`}[i] {
			t.Fatalf("unexpected event %+v detail=%s", event, event.Detail)
		}
	}
}

func TestRequestLogPurgeAuditsStartupAndPeriodicRuns(t *testing.T) {
	db := refreshDB(t)
	if err := db.AutoMigrate(&models.AuditLog{}, &models.RequestLog{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	keep := 24 * time.Hour
	for _, id := range []int64{1, 2} {
		if err := db.Create(&models.RequestLog{LogId: id, PoolId: 1, CreatedAt: 1}).Error; err != nil {
			t.Fatal(err)
		}
		if id == 1 {
			prepareRequestLog(ctx, db, runtime.Tunables{RequestLogKeep: keep})
		} else if _, err := maintainRequestLog(ctx, db, keep); err != nil {
			t.Fatal(err)
		}
	}
	if rep, err := maintainRequestLog(ctx, db, keep); err != nil || rep.RowsDeleted != 0 {
		t.Fatalf("empty pass report=%+v err=%v", rep, err)
	}
	var events []models.AuditLog
	if err := db.Find(&events).Error; err != nil || len(events) != 2 {
		t.Fatalf("events=%d err=%v", len(events), err)
	}
	for _, event := range events {
		if event.ActorName != "system" || event.Action != "request_log.purge" || event.TargetType != "request_log" ||
			!event.Success || string(event.Detail) != `{"partitions_dropped":0,"rows_deleted":1}` {
			t.Fatalf("unexpected event %+v detail=%s", event, event.Detail)
		}
	}
}
