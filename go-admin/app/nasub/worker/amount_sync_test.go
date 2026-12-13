package worker

import (
	"context"
	"sync"
	"testing"
	"time"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/requestlog"
)

func TestManualAmountSyncWaitsForScheduledSitePass(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now := time.Now().Unix()
	stream := &blockingStream{
		streamAPI: site(now, consume(int64(1001), now-50, 55, 500)),
		entered:   make(chan struct{}),
		release:   make(chan struct{}),
	}
	var release sync.Once
	defer release.Do(func() { close(stream.release) })
	p := logPusher(t, 91, stream)
	seedOwned(t, p, 9101, 91, 55, 3, 9)
	if err := p.DB.AutoMigrate(&models.AmountSyncRequest{}); err != nil {
		t.Fatal(err)
	}
	p.recordRequestLogSchedule(ctx, 91, time.Unix(now+120, 0))
	go p.RequestLogSitePass(ctx, 91)
	select {
	case <-stream.entered:
	case <-ctx.Done():
		t.Fatal("scheduled export never started")
	}

	if err := requestlog.EnqueueAmountSync(ctx, p.DB, p.Pools(), true, now); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.runAmountSync(ctx) }()
	for {
		status, err := requestlog.GetAmountSyncStatus(ctx, p.DB, p.Pools(), true, 0)
		if err != nil {
			t.Fatal(err)
		}
		if status.State == "running" {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("manual pass did not wait for scheduled export: %v", err)
		case <-ctx.Done():
			t.Fatal("worker never claimed the manual pass")
		case <-time.After(10 * time.Millisecond):
		}
	}
	select {
	case err := <-done:
		t.Fatalf("manual pass returned while the scheduled export was still running: %v", err)
	case <-time.After(40 * time.Millisecond):
	}
	release.Do(func() { close(stream.release) })
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("manual pass did not finish")
	}
	status, err := requestlog.GetAmountSyncStatus(ctx, p.DB, p.Pools(), true, 0)
	if err != nil || status.State != "done" || status.LastSyncAt < now || status.NextSyncAt != now+120 {
		t.Fatalf("manual pass should record work without resetting the automatic timer: %#v, %v", status, err)
	}
	var count int64
	if err := p.DB.Model(&models.RequestLog{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("overlapping log windows should keep one log row, got %d, %v", count, err)
	}
}
