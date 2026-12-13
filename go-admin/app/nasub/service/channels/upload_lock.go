package channels

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"sync"
	"time"

	"gorm.io/gorm"
)

// The map only holds requests or duplicate-check scopes that are in flight.
var uploadsInFlight sync.Map

func withUploadLock(ctx context.Context, db *gorm.DB, name string, run func(*gorm.DB) (CreateResult, error)) (CreateResult, error) {
	db, release, err := acquireUploadLock(ctx, db, name, false)
	if err != nil {
		return CreateResult{}, err
	}
	defer release()
	return run(db)
}

// One pinned connection can hold the request lock and the duplicate-check
// locks through the upstream write and the local commit, even with a small
// connection pool. Only the outermost owner returns it to the pool.
func acquireUploadLock(ctx context.Context, db *gorm.DB, name string, wait bool) (*gorm.DB, func(), error) {
	var acquire, release string
	switch db.Dialector.Name() {
	case "mysql":
		acquire, release = "SELECT GET_LOCK(?, 0)", "SELECT RELEASE_LOCK(?)"
	case "postgres":
		acquire, release = "SELECT pg_try_advisory_lock(hashtextextended(?, 0))", "SELECT pg_advisory_unlock(hashtextextended(?, 0))"
	}

	pinned := db
	var conn *sql.Conn
	ownsConn := false
	if acquire != "" {
		// Reserve the connection first. A caller waiting on an exhausted
		// pool must not hold a scope that an already-pinned upload needs.
		pinned = db.WithContext(ctx)
		conn, _ = pinned.Statement.ConnPool.(*sql.Conn)
		if conn == nil {
			pool, err := db.DB()
			if err != nil {
				return nil, nil, err
			}
			conn, err = pool.Conn(ctx)
			if err != nil {
				return nil, nil, err
			}
			pinned.Statement.ConnPool = conn
			ownsConn = true
		}
	}
	closeConn := func() {
		if ownsConn {
			_ = conn.Close()
		}
	}
	ready := make(chan struct{})
	for {
		previous, busy := uploadsInFlight.LoadOrStore(name, ready)
		if !busy {
			break
		}
		select {
		case <-previous.(chan struct{}):
		case <-ctx.Done():
			closeConn()
			return nil, nil, ctx.Err()
		}
	}
	closeLock := func() {
		uploadsInFlight.Delete(name)
		close(ready)
		closeConn()
	}
	if acquire == "" {
		return db, closeLock, nil
	}
	discard := func() { _ = conn.Raw(func(any) error { return driver.ErrBadConn }) }
	digest := sha256.Sum256([]byte(name))
	key := "nasub_upload_" + hex.EncodeToString(digest[:16])
	for {
		var locked bool
		if err := pinned.Raw(acquire, key).Scan(&locked).Error; err != nil {
			discard()
			closeLock()
			return nil, nil, err
		}
		if locked {
			break
		}
		if !wait {
			closeLock()
			return nil, nil, errf(409, "本次上传仍在处理中，请稍后使用同一请求重试")
		}
		select {
		case <-ctx.Done():
			closeLock()
			return nil, nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
	return pinned, func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := pinned.WithContext(cleanup).Exec(release, key).Error; err != nil {
			discard()
		}
		closeLock()
	}, nil
}
