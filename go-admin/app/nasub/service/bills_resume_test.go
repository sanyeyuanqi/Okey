package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"go-admin/app/nasub/models"
	"gorm.io/gorm"
)

func TestFrozenBillsAndBothCurrencyTotalsCommitWithRunCursor(t *testing.T) {
	db := familyDB(t)
	ctx := context.Background()
	now := time.Now().UTC()
	seedFamilyUser(t, db, 701, "supplier", 1)
	seedFamilyProfile(t, db, 701, models.LevelSupplier)
	seedBillBatch(t, db, 8, 701, 0, "batch", 20)
	run := models.SettleRun{BillDate: yesterdayOf(now), Status: models.RunRunning, PayableCNY: 30}
	if err := db.Create(&run).Error; err != nil {
		t.Fatal(err)
	}
	const inject = "test:fail_ledger_cursor"
	if err := db.Callback().Update().Before("gorm:update").Register(inject, func(tx *gorm.DB) {
		if updates, ok := tx.Statement.Dest.(map[string]any); ok && updates["cursor_id"] != nil && tx.Statement.Table == "nasub_settle_run" {
			tx.AddError(errors.New("simulated ledger failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := freezeRound(ctx, db, &run, .5, run.BillDate, now); err == nil || n != 0 {
		t.Fatalf("freeze after cursor failure: %d %v", n, err)
	}
	var count int64
	if err := db.Model(&models.SettleBill{}).Count(&count).Error; err != nil || count != 0 || batchOf(t, db, 8).BilledQuota != 0 {
		t.Fatalf("partial frozen state count=%d err=%v", count, err)
	}
	if err := db.Callback().Update().Remove(inject); err != nil {
		t.Fatal(err)
	}
	if n, err := freezeRound(ctx, db, &run, .5, run.BillDate, now); err != nil || n != 1 {
		t.Fatalf("retry: %d %v", n, err)
	}
	stored := latestRun(t, db, run.BillDate)
	if stored.PayableCNY != 30 || stored.PayableUsd != latestBill(t, db, 8).PayableUsd || stored.CursorId != 8 || stored.Created != 1 {
		t.Fatalf("retry ledger=%+v", stored)
	}
}

// 跨账单日的残行清收（resumeStaleRuns）：主轮只认领昨天的账单日（claimRun
// 按账单日查），写者崩溃留在更早账单日的 running/failed 残行之后再没有哪
// 轮来认领——不在这里收，它就永远停在原状态，那天的账单被拖进下一轮的跨
// 度里（钱不丢：水位没动）。

func TestFreezeDailyBillsResumesStaleRunsOfOtherDays(t *testing.T) {
	db := familyDB(t)
	ctx := context.Background()
	day := time.Now().UTC()
	defer func(orig func() time.Time) { dailyNow = orig }(dailyNow)
	dailyNow = func() time.Time { return day }
	seedFamilyUser(t, db, 621, "j", 1)
	seedFamilyProfile(t, db, 621, models.LevelSupplier)
	seedBillBatch(t, db, 1, 621, 0, "a", 10)
	seedBillBatch(t, db, 2, 621, 0, "b", 20)

	// 三天前的残行：跑到游标 1 停住，心跳停在一小时前——主轮对它答 nil。
	oldDay := day.AddDate(0, 0, -3).Format("2006-01-02")
	if err := db.Create(&models.SettleRun{BillDate: oldDay, Status: models.RunRunning, CursorId: 1,
		Scanned: 1, Attempts: 1, StartedAt: day.Unix() - 3600, HeartbeatAt: day.Unix() - 3600}).Error; err != nil {
		t.Fatalf("seed stale ledger: %v", err)
	}

	// 同一轮：残行从游标续跑（批次 2 在旧账单日出账），主日照常出批次 1。
	n, err := FreezeDailyBills(ctx, db)
	if err != nil || n != 2 {
		t.Fatalf("freeze = %d bills err %v, want 2 (resumed old day + today)", n, err)
	}
	if r := latestRun(t, db, oldDay); r.Status != models.RunDone || r.Attempts != 2 ||
		r.CursorId != 2 || r.Created != 1 {
		t.Fatalf("resumed ledger = %+v, want done attempts 2 cursor 2 created 1", r)
	}
	if b := latestBill(t, db, 2); b.BillDate != oldDay || b.QuotaStart != 0 || b.QuotaEnd != 20 {
		t.Fatalf("resumed bill of batch 2 = %+v, want 0→20 on %s", b, oldDay)
	}
	if b := latestBill(t, db, 1); b.BillDate != yesterdayOf(day) || b.QuotaEnd != 10 {
		t.Fatalf("today's bill of batch 1 = %+v, want 0→10 on %s", b, yesterdayOf(day))
	}
	if s := batchOf(t, db, 2); s.BilledQuota != 20 {
		t.Fatalf("watermark of batch 2 = %v, want 20 (moved by the resumed run)", s.BilledQuota)
	}

	// 第二轮：五天前的 failed 残行（同样没人回头）接手；主日台账已完成，
	// 主轮本身无事可做，新的增量全落在清收出的账单上。
	failDay := day.AddDate(0, 0, -5).Format("2006-01-02")
	if err := db.Create(&models.SettleRun{BillDate: failDay, Status: models.RunFailed,
		Error: "boom", Attempts: 1, StartedAt: day.Unix() - 7200,
		HeartbeatAt: day.Unix() - 7200, FinishedAt: day.Unix() - 7000}).Error; err != nil {
		t.Fatalf("seed failed ledger: %v", err)
	}
	seedBillBatch(t, db, 3, 621, 0, "c", 5)
	n, err = FreezeDailyBills(ctx, db)
	if err != nil || n != 1 {
		t.Fatalf("second freeze = %d bills err %v, want 1 (the failed day resumed)", n, err)
	}
	if r := latestRun(t, db, failDay); r.Status != models.RunDone || r.Attempts != 2 || r.Error != "" {
		t.Fatalf("resumed failed ledger = %+v, want done attempts 2 error cleared", r)
	}
	if b := latestBill(t, db, 3); b.BillDate != failDay || b.QuotaEnd != 5 {
		t.Fatalf("resumed bill of batch 3 = %+v, want 0→5 on %s", b, failDay)
	}
}
