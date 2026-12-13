package requestlog

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

type amountTestStream struct{ newapi.PoolAPI }

func (amountTestStream) StreamLogs(context.Context, int64, int64, func(newapi.LogRow) error) (newapi.ExportStat, error) {
	return newapi.ExportStat{}, nil
}

func TestAmountSyncStatusAndEnqueue(t *testing.T) {
	ctx := audit.WithRequestInfo(context.Background(), audit.RequestInfo{
		ActorID: 3, ActorName: "test-user", Method: "POST", Route: "/api/v1/nasub/key-management/amount-sync",
	})
	db := testDB(t)
	if err := db.AutoMigrate(&models.AmountSyncRequest{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	pools := connection.Fixed(
		&connection.Pool{ID: 3, API: amountTestStream{}},
		&connection.Pool{ID: 4, API: amountTestStream{}},
		&connection.Pool{ID: 5, Reason: "unavailable site", API: amountTestStream{}},
	)
	now := time.Now().Unix()
	if err := db.Create(&models.RequestLogCursor{PoolId: 3, LastRunAt: now - 25, LastSuccessAt: now - 30, LastError: "old failure"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.RequestLogCursor{PoolId: 4, Unsupported: true, LastRunAt: now - 5, NextRunAt: now + 15}).Error; err != nil {
		t.Fatal(err)
	}
	if err := SetAmountSyncSchedule(ctx, db, nil, 3, now+90); err != nil {
		t.Fatal(err)
	}
	if err := EnqueueAmountSync(ctx, db, pools, false, now); !errors.Is(err, ErrAmountSyncUnavailable) {
		t.Errorf("disabled configuration accepted a request: %v", err)
	}
	if err := EnqueueAmountSync(ctx, db, connection.Fixed(), true, now); !errors.Is(err, ErrAmountSyncUnavailable) {
		t.Errorf("empty site list accepted a request: %v", err)
	}
	var requests sync.WaitGroup
	results := make(chan error, 4)
	for range cap(results) {
		requests.Go(func() { results <- EnqueueAmountSync(ctx, db, pools, true, now) })
	}
	requests.Wait()
	close(results)
	accepted := 0
	for err := range results {
		if err == nil {
			accepted++
		} else if !errors.Is(err, ErrAmountSyncBusy) {
			t.Fatal(err)
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d simultaneous requests, want 1", accepted)
	}

	status, err := GetAmountSyncStatus(ctx, db, pools, true, 0)
	if err != nil || !status.Available || status.State != "queued" || status.RequestedAt != now ||
		status.IntervalSeconds != 120 || status.LastSyncAt != now-30 || status.NextSyncAt != now+90 {
		t.Fatalf("unexpected status %#v, err %v", status, err)
	}
	job, err := ClaimAmountSync(ctx, db, nil)
	if err != nil || job == nil {
		t.Fatalf("claim queued job %#v, err %v", job, err)
	}
	if err := EnqueueAmountSync(ctx, db, pools, true, now); !errors.Is(err, ErrAmountSyncBusy) {
		t.Errorf("running job did not block another request: %v", err)
	}
	if err := FinishAmountSync(ctx, db, nil, job.Version, "done"); err != nil {
		t.Fatal(err)
	}
	events, n, err := audit.Page(db, audit.PageQuery{WritesOnly: true})
	if err != nil || n != 2 || len(events) != 2 || events[1].Action != "amount_sync.start" ||
		events[1].ActorId != 3 || events[0].Action != "amount_sync.finish" || events[0].ActorName != "system" ||
		events[0].TargetId == "" || events[0].TargetId != events[1].TargetId {
		t.Fatalf("amount sync admission and outcome do not match: %+v, %v", events, err)
	}
	status, err = GetAmountSyncStatus(ctx, db, pools, true, 0)
	if err != nil || status.State != "done" || status.FinishedAt < now {
		t.Fatalf("unexpected completion status %#v, err %v", status, err)
	}
	if err := EnqueueAmountSync(ctx, db, pools, true, now); err != nil {
		t.Fatalf("completed job prevents another request: %v", err)
	}
	next, err := ClaimAmountSync(ctx, db, nil)
	if err != nil || next == nil || next.Version <= job.Version {
		t.Fatalf("claim next job %#v, err %v", next, err)
	}
	if err := FinishAmountSync(ctx, db, nil, job.Version, "failed"); err != nil {
		t.Fatal(err)
	}
	status, err = GetAmountSyncStatus(ctx, db, pools, true, 0)
	if err != nil || status.State != "running" {
		t.Fatalf("old worker closed new job: %#v, err %v", status, err)
	}
}
