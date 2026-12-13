package worker

import (
	"context"
	"errors"
	"log"
	"sync"
	"time"

	"go-admin/app/nasub/service/requestlog"
	"go-admin/app/nasub/service/syncinfra"
)

const amountSyncPoll = 3 * time.Second

// amountSyncLoop runs in the single writer, apart from the automatic per-site
// timers. Both paths enter RequestLogSitePass, which serializes a site's passes.
func (p *Pusher) amountSyncLoop(ctx context.Context) {
	if p.LogSync == nil {
		return
	}
	tick := time.NewTicker(amountSyncPoll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if err := p.runAmountSync(ctx); err != nil {
			if ctx.Err() != nil || errors.Is(err, syncinfra.ErrLeaseLost) {
				return
			}
			log.Printf("amount sync: %v", err)
		}
	}
}

func (p *Pusher) runAmountSync(ctx context.Context) error {
	if p.LogSync == nil {
		return nil
	}
	job, err := requestlog.ClaimAmountSync(ctx, p.DB, p.Fence)
	if err != nil || job == nil {
		return err
	}
	ids, err := requestlog.AmountSyncPools(ctx, p.DB, p.Pools())
	if err != nil {
		return err
	}
	state := "failed"
	if len(ids) > 0 {
		var sites sync.WaitGroup
		for _, id := range ids {
			sites.Go(func() { p.RequestLogSitePass(ctx, id) })
		}
		sites.Wait()
		state = "done"
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return requestlog.FinishAmountSync(ctx, p.DB, p.Fence, job.Version, state)
}

func (p *Pusher) recordRequestLogSchedule(ctx context.Context, poolID int64, next time.Time) {
	if p.DB == nil {
		return
	}
	if err := requestlog.SetAmountSyncSchedule(ctx, p.DB, p.Fence, poolID, next.Unix()); err != nil && ctx.Err() == nil {
		log.Printf("request log sync: record pool %d schedule: %v", poolID, err)
	}
}
