package channels

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestNestedUploadLockWithExhaustedMySQLPool(t *testing.T) {
	db := scratchMySQL(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	pinned, unlock, err := acquireUploadLock(ctx, db, t.Name()+"/request", false)
	if err != nil {
		t.Fatal(err)
	}
	releaseRequest := sync.OnceFunc(unlock)
	defer releaseRequest()

	// A submission without an outer request lock needs a connection before it
	// can check this site. The pinned submission must still be able to finish.
	scope := t.Name() + "/site"
	waitCount := pool.Stats().WaitCount
	done := make(chan error, 1)
	go func() {
		_, release, err := acquireUploadLock(ctx, db, scope, true)
		if err == nil {
			release()
		}
		done <- err
	}()
	for pool.Stats().WaitCount == waitCount {
		select {
		case <-ctx.Done():
			t.Fatal("second submission did not wait for the connection")
		case <-time.After(time.Millisecond):
		}
	}
	_, releaseSite, err := acquireUploadLock(ctx, pinned, scope, true)
	if err != nil {
		t.Fatalf("pinned submission could not acquire its site lock: %v", err)
	}
	releaseSite()
	releaseRequest()
	if err := <-done; err != nil {
		t.Fatalf("second submission could not continue: %v", err)
	}
}
