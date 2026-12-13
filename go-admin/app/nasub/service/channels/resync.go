package channels

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/audit"
)

// 全量复刻（一次性批量回读）：管理员触发，worker 的复刻执行器按站点×页
// 批量把远端渠道行（状态 + 消耗）刷进快照列与投放缓存。这一层只管任务
// 台账（nasub_resync_job）——同一时刻一个任务，写入进程中断的残行到龄
// 作废，页级进度由执行器随时写回。

// ResyncStaleAfter 是一条 running 任务无执行器认领的宽限期：超过即视为
// 写入者中途死亡，任务作废（页级幂等，重跑无害）。
const ResyncStaleAfter = 30 * time.Minute

// ErrResyncBusy means a resync is already running (or a fresh one sits
// unclaimed): the caller surfaces 409 instead of queuing a second walker.
var ErrResyncBusy = errors.New("resync busy")

// RunningResyncJob answers the open job row, nil when none. The walker's
// ledger poll reads this.
func RunningResyncJob(ctx context.Context, orm *gorm.DB) (*models.ResyncJob, error) {
	var row models.ResyncJob
	if err := orm.WithContext(ctx).Where("state = ?", "running").Order("id DESC").First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// LatestResyncJob answers the newest job row (any state): the status poll
// shows the last run even after it finished.
func LatestResyncJob(ctx context.Context, orm *gorm.DB) (*models.ResyncJob, error) {
	var row models.ResyncJob
	if err := orm.WithContext(ctx).Order("id DESC").First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &row, nil
}

// StartResyncJob opens the one allowed running row. A stale running row (the
// writer died mid-run) is failed first so the next trigger can proceed; a
// fresh one refuses with ErrResyncBusy. The NOT EXISTS insert is the race
// guard: two admins clicking together yield one row.
func StartResyncJob(ctx context.Context, orm *gorm.DB, by int, byName string) (models.ResyncJob, error) {
	var job models.ResyncJob
	var interrupted []int
	err := orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		var err error
		interrupted, err = failOlderResyncJobs(tx, now.Add(-ResyncStaleAfter).Unix(), "写入进程中断，任务作废（可重新触发）")
		if err != nil {
			return err
		}
		// Match the ORM's active-row filter even on tables where deleted_at
		// defaults to NULL. Otherwise the lookup below rolls back the new job.
		db := tx.Exec(`INSERT INTO nasub_resync_job (state, requested_by, requested_by_name, started_at, created_at, updated_at, deleted_at)
			SELECT ?, ?, ?, ?, ?, ?, 0 WHERE NOT EXISTS
			  (SELECT 1 FROM nasub_resync_job WHERE state = ? AND started_at >= ? AND deleted_at = 0)`,
			"running", by, byName, now.Unix(), now, now, "running", now.Add(-ResyncStaleAfter).Unix())
		if db.Error != nil {
			return db.Error
		}
		if db.RowsAffected == 0 {
			return ErrResyncBusy
		}
		return tx.Where("state = ? AND requested_by = ?", "running", by).Order("id DESC").First(&job).Error
	})
	// A busy response rolls back both the new job and any stale-row cleanup.
	if err == nil {
		for _, id := range interrupted {
			auditResyncFinish(ctx, orm, id, "failed", audit.Detail{"interrupted": true})
		}
	}
	return job, err
}

// The caller records only the rows it actually closed. A late walker and a
// new trigger may race to finish the same interrupted job.
func failOlderResyncJobs(db *gorm.DB, before int64, message string) ([]int, error) {
	var ids []int
	if err := db.Model(&models.ResyncJob{}).Where("state = 'running' AND started_at < ?", before).
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	var closed []int
	for _, id := range ids {
		update := db.Model(&models.ResyncJob{}).Where("id = ? AND state = 'running'", id).
			Updates(map[string]any{"state": "failed", "error": message, "finished_at": time.Now().Unix()})
		if update.Error != nil {
			return closed, update.Error
		}
		if update.RowsAffected > 0 {
			closed = append(closed, id)
		}
	}
	return closed, nil
}

func auditResyncFinish(ctx context.Context, db *gorm.DB, jobID int, state string, detail audit.Detail) {
	detail["job_id"], detail["state"] = jobID, state
	if err := audit.Write(ctx, db, audit.Record{
		ActorName: "system", Action: "channel.resync.finish", Target: "resync_job",
		TargetID: itoa(jobID), Success: state == "done", Detail: detail,
	}); err != nil {
		log.Printf("resync: audit job %d: %v", jobID, err)
	}
}

// ResyncProgress folds one finished page into the job row: the pool count
// (written once the walker knows it), the pages discovered so far, the
// tallies and the rows they carried. Best effort — progress is a display,
// not a fact the pipeline reads.
func ResyncProgress(ctx context.Context, orm *gorm.DB, jobID, pools, pages, done, failed, skipped int, refreshed int64) {
	if jobID <= 0 {
		return
	}
	_ = orm.WithContext(ctx).Exec(`UPDATE nasub_resync_job SET pools = ?, pages = ?, done_pages = ?, failed_pages = ?,
		skipped_pages = ?, refreshed = ?, updated_at = ? WHERE id = ?`,
		pools, pages, done, failed, skipped, refreshed, time.Now(), jobID).Error
}

// FinishResyncJob closes the row: done, or failed when nothing applied.
// orphansJSON 是本轮清点出的站点孤儿明细（[{pool_id,id,name}] 的 JSON，可
// 空），orphanCount 是未截断总数——明细落独立 TEXT 列，error 只放人类可读
// 摘要：error 是 512 字符的列，孤儿名单一多写入即溢出（MySQL 严格模式直接
// 报错，此前调用点把错误吞了，任务行卡 running 到龄才被回收）。写入失败记
// 日志不静默：失败留在 running 的行有 stale 回收兜底，但看不见的错误没法
// 排查。Any other still-running row started BEFORE this job is garbage
// (Start refuses while one runs; an older leftover can only be a lost race
// or a dead writer) — failed on the spot. 只清更早启动的行：更晚启动的
// running 行是 StartResyncJob 在本行超龄判死后放行的合法后续任务（本
// walker 只是收尾慢）——把它标成“被其他复刻任务覆盖”会让管理员的重新
// 触发无声失败。
func FinishResyncJob(ctx context.Context, orm *gorm.DB, jobID int, state, errMsg, orphansJSON string, orphanCount int) {
	if jobID <= 0 {
		return
	}
	update := orm.WithContext(ctx).Model(&models.ResyncJob{}).Where("id = ? AND state = 'running'", jobID).
		Updates(map[string]any{"state": state, "error": errMsg, "orphans": orphansJSON,
			"orphan_count": orphanCount, "finished_at": time.Now().Unix()})
	if update.Error != nil {
		log.Printf("resync: close job %d: %v", jobID, update.Error)
		return
	}
	if update.RowsAffected == 0 {
		return
	}
	// Neither the error text nor the orphan list belongs in the audit log.
	detail := audit.Detail{"orphan_count": orphanCount}
	var self models.ResyncJob
	if err := orm.WithContext(ctx).Select("started_at", "done_pages", "failed_pages", "skipped_pages", "refreshed").Where("id = ?", jobID).
		First(&self).Error; err != nil {
		auditResyncFinish(ctx, orm, jobID, state, detail)
		return // 本行已不可读：保守起见不清任何其他行
	}
	detail["done_pages"], detail["failed_pages"] = self.DonePages, self.FailedPages
	detail["skipped_pages"], detail["refreshed"] = self.SkippedPages, self.Refreshed
	auditResyncFinish(ctx, orm, jobID, state, detail)
	closed, err := failOlderResyncJobs(orm.WithContext(ctx), self.StartedAt, "被其他复刻任务覆盖")
	for _, id := range closed {
		auditResyncFinish(ctx, orm, id, "failed", audit.Detail{"superseded": true})
	}
	if err != nil {
		log.Printf("resync: reclaim running jobs before %d: %v", jobID, err)
	}
}

// ResyncStart opens a run. Resync is site-wide infrastructure, not a data
// read: suppliers never see it, and only the all-data admin triggers.
func (s Service) ResyncStart(ctx context.Context, c Caller, by int, byName string) (models.ResyncJob, error) {
	if c.Supplier || !c.AllData {
		return models.ResyncJob{}, errf(http.StatusForbidden, "仅全部数据管理员可触发全量复刻")
	}
	job, err := StartResyncJob(ctx, runtime.Orm(), by, byName)
	if errors.Is(err, ErrResyncBusy) {
		return job, errf(http.StatusConflict, "已有全量复刻在进行中")
	}
	if err != nil {
		return job, err
	}
	s.audit(ctx, by, byName, "channel.resync", 0, audit.Detail{"job_id": job.Id})
	return job, nil
}

// ResyncStatus answers the newest job row for the progress poll.
func (s Service) ResyncStatus(ctx context.Context, c Caller) (*models.ResyncJob, error) {
	if c.Supplier {
		return nil, errf(http.StatusForbidden, "无权查看全量复刻")
	}
	return LatestResyncJob(ctx, runtime.Orm())
}
