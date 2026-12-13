package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

func TestFreezeDailyBillsAuditCommittedDelta(t *testing.T) {
	db := familyDB(t)
	ctx := context.Background()
	seedFamilyUser(t, db, 701, "supplier", 1)
	seedFamilyProfile(t, db, 701, models.LevelSupplier)
	seedBillBatch(t, db, 1, 701, 0, "first", 10)
	seedBillBatch(t, db, 2, 701, 0, "second", 20)
	stale := models.SettleRun{BillDate: time.Now().UTC().AddDate(0, 0, -3).Format("2006-01-02"),
		Status: models.RunFailed, Created: 4, CursorId: 1}
	if err := db.Create(&stale).Error; err != nil {
		t.Fatal(err)
	}
	// One new bill commits on the resumed day before its final close fails.
	const hook = "test:fail_bill_close"
	if err := db.Callback().Update().Before("gorm:update").Register(hook, func(tx *gorm.DB) {
		if update, ok := tx.Statement.Dest.(map[string]any); ok && tx.Statement.Table == "nasub_settle_run" && update["finished_at"] != nil {
			tx.AddError(errors.New("private failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := FreezeDailyBills(ctx, db); err == nil || n != 0 {
		t.Fatalf("expected stale close failure, n=%d err=%v", n, err)
	}
	if err := db.Callback().Update().Remove(hook); err != nil {
		t.Fatal(err)
	}
	// The retry reports cumulative ledger counts, but only batch 1 is new.
	if n, err := FreezeDailyBills(ctx, db); err != nil || n != 6 {
		t.Fatalf("retry n=%d err=%v", n, err)
	}
	if n, err := FreezeDailyBills(ctx, db); err != nil || n != 0 {
		t.Fatalf("empty pass n=%d err=%v", n, err)
	}
	var rows []models.AuditLog
	if err := db.Where("action = ?", "bill.freeze").Order("id").Find(&rows).Error; err != nil || len(rows) != 2 {
		t.Fatalf("events=%+v err=%v", rows, err)
	}
	for i, row := range rows {
		if row.ActorName != "system" || row.TargetType != "settle_bill" || row.Success != (i == 1) ||
			string(row.Detail) != `{"bills_frozen":1}` {
			t.Fatalf("unexpected event %+v detail=%s", row, row.Detail)
		}
	}
}
