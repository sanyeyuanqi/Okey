package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

// BatchSetAdminTag stores an independent local label. The original upload
// batch, placement settings, and billing records are kept intact.
func (Service) BatchSetAdminTag(ctx context.Context, db *gorm.DB, c Caller, ids []int, tag string) (int, error) {
	if err := requireKeyManagementScope(c); err != nil {
		return 0, err
	}
	if len(ids) == 0 || len(ids) > 100 {
		return 0, errf(http.StatusBadRequest, "请选择 1 至 100 条渠道")
	}
	unique := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return 0, errf(http.StatusBadRequest, "渠道 ID 无效")
		}
		unique[id] = struct{}{}
	}
	tag = strings.TrimSpace(tag)
	if !utf8.ValidString(tag) || utf8.RuneCountInString(tag) > 64 || strings.ContainsFunc(tag, unicode.IsControl) {
		return 0, errf(http.StatusBadRequest, "标签最多 64 个字符，且不能包含控制字符")
	}

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var active []int
		q := tx.Model(&models.Channel{}).Where("id IN ?", ids)
		if err := q.Clauses(clause.Locking{Strength: "UPDATE"}).Order("id").Pluck("id", &active).Error; err != nil {
			return err
		}
		if len(active) != len(unique) {
			return errf(http.StatusNotFound, "选择中存在已不存在的渠道，请刷新后重试")
		}
		return tx.Model(&models.Channel{}).Where("id IN ?", active).
			Updates(map[string]any{"admin_tag": tag, "update_by": int(c.UserID)}).Error
	})
	if err != nil {
		return 0, err
	}
	logKeyManagementWrite(ctx, db, c, "channel.batch_tag", "", true, audit.Detail{"channel_ids": ids, "cleared": tag == ""})
	return len(unique), nil
}

type PrioritySyncResult struct {
	PoolID   int64  `json:"pool_id"`
	Priority int64  `json:"priority"`
	Success  bool   `json:"success"`
	Message  string `json:"message,omitempty"`
}

type ChannelPriorityResult struct {
	PriorityBoost bool                 `json:"priority_boost"`
	AllSynced     bool                 `json:"all_synced"`
	Results       []PrioritySyncResult `json:"results"`
}

// SyncPriority recalculates the persisted cost rank on request. The boost
// adds one to that rank or the placement's original priority. Local state
// changes after every placement reports its requested priority on readback.
func (Service) SyncPriority(ctx context.Context, db *gorm.DB, c Caller, id int, boost *bool) (ChannelPriorityResult, error) {
	if err := requireKeyManagementScope(c); err != nil {
		return ChannelPriorityResult{}, err
	}
	if id <= 0 {
		return ChannelPriorityResult{}, errf(http.StatusBadRequest, "渠道 ID 无效")
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	db, release, err := acquireUploadLock(ctx, db, fmt.Sprintf("priority:%d", id), true)
	if err != nil {
		return ChannelPriorityResult{}, err
	}
	defer release()

	var ch models.Channel
	channel := db.WithContext(ctx).Model(&models.Channel{}).Where("id = ?", id)
	lookup := channel.Select("id", "owner_user_id", "spec", "priority_boost", "cost_priority", "template_id").Limit(1).Find(&ch)
	if lookup.Error != nil {
		return ChannelPriorityResult{}, lookup.Error
	}
	if lookup.RowsAffected == 0 {
		return ChannelPriorityResult{}, errf(http.StatusNotFound, "渠道不存在")
	}
	var frozen struct {
		Priority int64 `json:"priority"`
	}
	if err := json.Unmarshal(ch.Spec, &frozen); err != nil {
		return ChannelPriorityResult{}, errf(http.StatusConflict, "渠道缺少可用的原始优先级")
	}

	var placements []models.ChannelPlacement
	if err := db.WithContext(ctx).Select("channel_id", "pool_id", "newapi_channel_id", "state", "priority_base").Where("channel_id = ?", id).Order("pool_id").Find(&placements).Error; err != nil {
		return ChannelPriorityResult{}, err
	}
	if len(placements) == 0 {
		return ChannelPriorityResult{}, errf(http.StatusConflict, "渠道没有关联的投放站点")
	}

	target := ch.PriorityBoost
	costPriority := ch.CostPriority
	var currentSites map[int64]int64
	base := frozen.Priority
	if boost != nil {
		target = *boost
	} else {
		costPriority, err = supplierCostPriority(ctx, db, ch.OwnerUserId)
		if err != nil {
			return ChannelPriorityResult{}, err
		}
	}
	if costPriority == nil {
		base, currentSites, err = currentPrioritySettings(ctx, db, ch.TemplateId, base, placements)
		if err != nil {
			return ChannelPriorityResult{}, err
		}
	}

	result := ChannelPriorityResult{PriorityBoost: ch.PriorityBoost, AllSynced: true, Results: make([]PrioritySyncResult, 0, len(placements))}
	pools := runtime.Pools()
	siteBases := make(map[int64]int64, len(placements))
	for _, placement := range placements {
		priority := base
		if override, ok := currentSites[placement.PoolId]; ok {
			priority = override
		}
		switch {
		case costPriority != nil:
			priority = *costPriority
		case boost != nil:
			var reason string
			priority, reason, err = boostPlacementBase(ctx, db, pools, placement, priority, ch.PriorityBoost, target)
			if err != nil {
				return ChannelPriorityResult{}, err
			}
			if reason != "" {
				result.AllSynced = false
				result.Results = append(result.Results, PrioritySyncResult{PoolID: placement.PoolId, Priority: priority, Message: reason})
				continue
			}
		}
		siteBases[placement.PoolId] = priority
		if target && priority == math.MaxInt64 {
			result.AllSynced = false
			result.Results = append(result.Results, PrioritySyncResult{PoolID: placement.PoolId, Priority: priority, Message: "优先级已达上限"})
			continue
		}
		if target {
			priority++
		}
		outcome := syncPlacementPriority(ctx, pools, placement, priority)
		result.AllSynced = result.AllSynced && outcome.Success
		result.Results = append(result.Results, outcome)
	}
	if result.AllSynced {
		if err := persistPrioritySync(ctx, db, id, int(c.UserID), boost == nil, target, costPriority, siteBases); err != nil {
			return ChannelPriorityResult{}, errf(http.StatusConflict, "站点优先级已更新，但本地状态保存失败，请重试")
		}
		result.PriorityBoost = target
	}
	action := "channel.recalculate_priority"
	if boost != nil {
		action = "channel.boost"
	}
	logKeyManagementWrite(ctx, db, c, action, itoa(id), result.AllSynced, audit.Detail{"boost_requested": target, "pools": result.Results})
	return result, nil
}

func boostPlacementBase(ctx context.Context, db *gorm.DB, pools *connection.Pools, placement models.ChannelPlacement, fallback int64, wasBoosted, target bool) (int64, string, error) {
	if placement.PriorityBase != nil {
		return *placement.PriorityBase, "", nil
	}
	if wasBoosted {
		// A deployment may already have a boosted channel from before saved
		// placement bases existed. Restore its configured site priority.
		return fallback, "", nil
	}
	pool := priorityPlacementPool(pools, placement)
	if pool == nil {
		return fallback, "站点暂时不可用，无法确认原优先级", nil
	}
	row, err := pool.API.Channel(ctx, *placement.NewapiChannelId)
	if err != nil || row.ID != *placement.NewapiChannelId {
		return fallback, "站点暂时无法读取原优先级", nil
	}
	base := fallback
	if row.Priority != nil {
		base = *row.Priority
	}
	// Record the base before writing. A partial failure or a lost response
	// can be retried without adding the boost twice on sites already updated.
	if target {
		if err := savePlacementPriorityBase(ctx, db, placement.ChannelId, placement.PoolId, &base); err != nil {
			return fallback, "", err
		}
	}
	return base, "", nil
}

func persistPrioritySync(ctx context.Context, db *gorm.DB, channelID, actorID int, recalculate, boosted bool, costPriority *int64, bases map[int64]int64) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		changes := map[string]any{"update_by": actorID, "priority_boost": boosted}
		if recalculate {
			changes["cost_priority"] = costPriority
		}
		saved := tx.Model(&models.Channel{}).Where("id = ?", channelID).Updates(changes)
		if saved.Error != nil {
			return saved.Error
		}
		if saved.RowsAffected == 0 {
			var count int64
			if err := tx.Model(&models.Channel{}).Where("id = ?", channelID).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return ErrNotFound
			}
		}
		if costPriority != nil || !boosted {
			return tx.Model(&models.ChannelPlacement{}).Where("channel_id = ?", channelID).
				UpdateColumn("priority_base", nil).Error
		}
		for site, base := range bases {
			if err := savePlacementPriorityBase(ctx, tx, channelID, site, &base); err != nil {
				return err
			}
		}
		return nil
	})
}

func savePlacementPriorityBase(ctx context.Context, db *gorm.DB, channelID int, poolID int64, base *int64) error {
	return db.WithContext(ctx).Model(&models.ChannelPlacement{}).
		Where("channel_id = ? AND pool_id = ?", channelID, poolID).
		UpdateColumn("priority_base", base).Error
}

func currentPrioritySettings(ctx context.Context, db *gorm.DB, templateID *int, fallback int64, placements []models.ChannelPlacement) (int64, map[int64]int64, error) {
	if templateID != nil {
		var tpl models.Template
		res := db.WithContext(ctx).Select("priority").Where("id = ?", *templateID).Limit(1).Find(&tpl)
		if res.Error != nil {
			return 0, nil, res.Error
		}
		if res.RowsAffected > 0 {
			fallback = int64(tpl.Priority)
		}
	}
	ids := make([]int64, 0, len(placements))
	for _, placement := range placements {
		ids = append(ids, placement.PoolId)
	}
	var rows []models.Pool
	if err := db.WithContext(ctx).Select("id", "push_priority").Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return 0, nil, err
	}
	priorities := make(map[int64]int64, len(rows))
	for _, row := range rows {
		if row.PushPriority != nil {
			priorities[int64(row.Id)] = int64(*row.PushPriority)
		}
	}
	return fallback, priorities, nil
}

func syncPlacementPriority(ctx context.Context, pools *connection.Pools, placement models.ChannelPlacement, priority int64) PrioritySyncResult {
	result := PrioritySyncResult{PoolID: placement.PoolId, Priority: priority}
	if placement.State != models.PlacementCreated || placement.NewapiChannelId == nil || *placement.NewapiChannelId <= 0 {
		result.Message = "站点尚无可用投放"
		return result
	}
	pool := priorityPlacementPool(pools, placement)
	if pool == nil {
		result.Message = "站点暂时不可用"
		return result
	}
	writer, ok := pool.API.(newapi.ChannelPriorityAPI)
	if !ok {
		result.Message = "站点不支持修改优先级"
		return result
	}
	remoteID := *placement.NewapiChannelId
	writeErr := writer.SetChannelPriority(ctx, remoteID, priority)
	// A timeout on the update still needs readback. Only the observed value
	// determines whether this placement reached the requested priority.
	remote, readErr := pool.API.Channel(ctx, remoteID)
	if readErr == nil && remote.ID == remoteID && remote.Priority != nil && *remote.Priority == priority {
		result.Success = true
		return result
	}
	if writeErr != nil {
		result.Message = "站点优先级写入失败，未确认目标值"
	} else {
		result.Message = "站点尚未返回目标优先级"
	}
	return result
}

func priorityPlacementPool(pools *connection.Pools, placement models.ChannelPlacement) *connection.Pool {
	if pools == nil || placement.State != models.PlacementCreated || placement.NewapiChannelId == nil || *placement.NewapiChannelId <= 0 {
		return nil
	}
	pool := pools.Get(placement.PoolId)
	if pool == nil || pool.API == nil {
		return nil
	}
	return pool
}

func requireKeyManagementScope(c Caller) error {
	if c.UserID <= 0 || c.Supplier || !c.AllData {
		return errf(http.StatusForbidden, "需要超级管理员的全部数据权限")
	}
	return nil
}

func logKeyManagementWrite(ctx context.Context, db *gorm.DB, c Caller, action, targetID string, success bool, detail audit.Detail) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if err := audit.Write(ctx, db, audit.Record{
		ActorID: int(c.UserID), ActorName: c.Username, Action: action, Target: "channel", TargetID: targetID, Success: success, Detail: detail,
	}); err != nil {
		logf("audit %s: %v", action, err)
	}
}
