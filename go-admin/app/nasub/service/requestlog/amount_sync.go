package requestlog

import (
	"context"
	"errors"
	"log"
	"strconv"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
	"go-admin/app/nasub/service/syncinfra"
)

const amountSyncID = 1

var ErrAmountSyncBusy = errors.New("an amount sync is already queued or running")
var ErrAmountSyncUnavailable = errors.New("no site is available for consumption log sync")

type AmountSyncStatus struct {
	Available       bool   `json:"available"`
	State           string `json:"state"`
	IntervalSeconds int64  `json:"interval_seconds"`
	LastSyncAt      int64  `json:"last_sync_at"`
	NextSyncAt      int64  `json:"next_sync_at"`
	RequestedAt     int64  `json:"requested_at"`
	FinishedAt      int64  `json:"finished_at"`
}

// SyncInterval is shared by the automatic scheduler and the amount-sync status.
func SyncInterval(configured time.Duration) time.Duration {
	if configured > 0 {
		return configured
	}
	return 2 * time.Minute
}

// amountSyncCursors reads only configured and healthy sites with a streaming
// client, retaining a zero cursor for sites that have never run a pass.
func amountSyncCursors(ctx context.Context, db *gorm.DB, pools *connection.Pools) ([]models.RequestLogCursor, error) {
	if pools == nil {
		return nil, nil
	}
	var ids []int64
	for _, pool := range pools.List() {
		if _, ok := pool.API.(newapi.LogStreamAPI); ok && pool.Reason == "" {
			ids = append(ids, pool.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []models.RequestLogCursor
	if err := db.WithContext(ctx).Where("pool_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	index := make(map[int64]models.RequestLogCursor, len(rows))
	for _, row := range rows {
		index[row.PoolId] = row
	}
	var active []models.RequestLogCursor
	for _, id := range ids {
		row := index[id]
		if !row.Unsupported {
			row.PoolId = id
			active = append(active, row)
		}
	}
	return active, nil
}

func AmountSyncPools(ctx context.Context, db *gorm.DB, pools *connection.Pools) ([]int64, error) {
	rows, err := amountSyncCursors(ctx, db, pools)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.PoolId)
	}
	return ids, nil
}

func GetAmountSyncStatus(ctx context.Context, db *gorm.DB, pools *connection.Pools, enabled bool, interval time.Duration) (AmountSyncStatus, error) {
	result := AmountSyncStatus{State: "idle"}
	if !enabled {
		return result, nil
	}
	rows, err := amountSyncCursors(ctx, db, pools)
	if err != nil {
		return result, err
	}
	result.IntervalSeconds = int64(SyncInterval(interval).Seconds())
	result.Available = len(rows) > 0
	now := time.Now().Unix()
	for _, row := range rows {
		last := row.LastSuccessAt
		if last == 0 && row.LastError == "" {
			last = row.LastRunAt // existing successful cursor before the new field
		}
		result.LastSyncAt = max(result.LastSyncAt, last)
		next := row.NextRunAt
		if next >= now && (result.NextSyncAt == 0 || next < result.NextSyncAt) {
			result.NextSyncAt = next
		}
	}

	var job models.AmountSyncRequest
	if err := db.WithContext(ctx).Take(&job, amountSyncID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return result, nil
		}
		return result, err
	}
	result.State, result.RequestedAt, result.FinishedAt = job.State, job.RequestedAt, job.FinishedAt
	return result, nil
}

// EnqueueAmountSync uses a single conditional update so concurrent API replicas
// can't open two rounds. The worker rechecks site eligibility when it runs.
func EnqueueAmountSync(ctx context.Context, db *gorm.DB, pools *connection.Pools, enabled bool, now int64) error {
	if !enabled {
		return ErrAmountSyncUnavailable
	}
	ids, err := AmountSyncPools(ctx, db, pools)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return ErrAmountSyncUnavailable
	}
	if err := db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).
		Create(&models.AmountSyncRequest{ID: amountSyncID}).Error; err != nil {
		return err
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Model(&models.AmountSyncRequest{}).
			Where("id = ? AND state NOT IN ?", amountSyncID, []string{"queued", "running"}).
			Updates(map[string]any{"version": gorm.Expr("version + 1"), "state": "queued", "requested_at": now, "finished_at": 0})
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected == 0 {
			return ErrAmountSyncBusy
		}
		info, ok := audit.RequestInfoFrom(ctx)
		if !ok || info.ActorID <= 0 {
			return nil
		}
		// The row is reused. Capture the version while we still own the update,
		// so the request and the worker outcome have the same identifier.
		var job models.AmountSyncRequest
		if err := tx.Select("version").Take(&job, amountSyncID).Error; err != nil {
			return err
		}
		return audit.Write(ctx, tx, audit.Record{
			ActorID: info.ActorID, ActorName: info.ActorName, Action: "amount_sync.start", Target: "amount_sync",
			TargetID: strconv.FormatInt(job.Version, 10), Success: true, Detail: audit.Detail{"version": job.Version},
		})
	})
}

// ClaimAmountSync is called only by the elected writer. A successor may resume
// an interrupted round, since re-reading a log window is idempotent.
func ClaimAmountSync(ctx context.Context, db *gorm.DB, fence *syncinfra.LeaseGuard) (*models.AmountSyncRequest, error) {
	var job models.AmountSyncRequest
	q := db.WithContext(ctx)
	if err := q.Where("id = ? AND state IN ?", amountSyncID, []string{"queued", "running"}).Take(&job).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	err := withAmountSyncFence(ctx, db, fence, func(tx *gorm.DB) error {
		return tx.Model(&job).Where("version = ?", job.Version).Update("state", "running").Error
	})
	return &job, err
}

func FinishAmountSync(ctx context.Context, db *gorm.DB, fence *syncinfra.LeaseGuard, version int64, state string) error {
	var finished bool
	err := withAmountSyncFence(ctx, db, fence, func(tx *gorm.DB) error {
		result := tx.Model(&models.AmountSyncRequest{}).
			Where("id = ? AND version = ? AND state = 'running'", amountSyncID, version).
			Updates(map[string]any{"state": state, "finished_at": time.Now().Unix()})
		finished = result.RowsAffected > 0
		return result.Error
	})
	if err != nil || !finished {
		return err
	}
	// The singleton queue reuses its ID. Only the writer that committed this
	// version's terminal state may record its result, including after a restart.
	if err := audit.Write(ctx, db, audit.Record{
		ActorName: "system", Action: "amount_sync.finish", Target: "amount_sync",
		TargetID: strconv.FormatInt(version, 10), Success: state == "done",
		Detail: audit.Detail{"version": version, "state": state},
	}); err != nil {
		log.Printf("amount sync: audit version %d: %v", version, err)
	}
	return nil
}

// SetAmountSyncSchedule persists the real timer target without moving the
// scheduled round when a manual sync runs in between.
func SetAmountSyncSchedule(ctx context.Context, db *gorm.DB, fence *syncinfra.LeaseGuard, poolID, dueAt int64) error {
	return withAmountSyncFence(ctx, db, fence, func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "pool_id"}}, DoUpdates: clause.AssignmentColumns([]string{"next_run_at"}),
		}).Create(&models.RequestLogCursor{PoolId: poolID, NextRunAt: dueAt}).Error
	})
}

func withAmountSyncFence(ctx context.Context, db *gorm.DB, fence *syncinfra.LeaseGuard, fn func(*gorm.DB) error) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if fence != nil && !fence.FenceOn(ctx, tx) {
			return syncinfra.ErrLeaseLost
		}
		return fn(tx)
	})
}
