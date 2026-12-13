package channels

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/newapi"
)

var billingBox = runtime.Box

// Use the final credential sent to this placement. Regional Bedrock endpoints
// append a signing region to the same credential; it is not a different key.
func billingSlots(key, mode, region string) []string {
	box := billingBox()
	if box == nil {
		return nil
	} // The upload still works; the slot map is explicitly unknown.
	keys := []string{key}
	if mode == "multi_to_single" {
		keys = strings.Split(key, "\n")
	}
	for i, line := range keys {
		if region != "" {
			line = strings.TrimSuffix(line, "|"+region)
		}
		keys[i] = box.BillingFingerprint(line)
	}
	return keys
}

func editBillingHistory(ctx context.Context, db *gorm.DB, channelID int, poolID int64, change func([]models.BillingKeyVersion) []models.BillingKeyVersion) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var pl models.ChannelPlacement
		scope := tx.Model(&models.ChannelPlacement{}).Where("channel_id = ? AND pool_id = ?", channelID, poolID)
		if err := scope.Session(&gorm.Session{}).Select("billing_key_history").Clauses(clause.Locking{Strength: "UPDATE"}).Take(&pl).Error; err != nil {
			return err
		}
		var history []models.BillingKeyVersion
		if len(pl.BillingKeyHistory) > 0 {
			if err := json.Unmarshal(pl.BillingKeyHistory, &history); err != nil {
				return err
			}
		}
		raw, err := json.Marshal(change(history))
		if err != nil {
			return err
		}
		return scope.UpdateColumn("billing_key_history", json.RawMessage(raw)).Error
	})
}

// Record an unknown interval durably before the external write. This keeps a
// timeout, restart or local commit failure from reusing an obsolete slot map.
// The HTTP call holds no database lock. Concurrent writes on different app
// instances leave the map unresolved until a later unambiguous replacement.
func rotateBillingKeys(ctx context.Context, db *gorm.DB, channelID int, poolID int64, slots []string, push func(context.Context) error) error {
	const operationLimit = 2 * time.Minute
	start := time.Now()
	pushCtx, cancel := context.WithDeadline(ctx, start.Add(operationLimit))
	defer cancel()
	op := uuid.NewString()
	var previous []models.BillingKeyVersion
	begin := func(history []models.BillingKeyVersion) []models.BillingKeyVersion {
		previous = slices.Clone(history)
		marker := models.BillingKeyVersion{From: start.Unix(), Pending: op, Deadline: start.Add(operationLimit).Unix()}
		if n := len(history); n > 0 {
			last := history[n-1]
			if last.Pending != "" && last.Deadline >= start.Unix() || last.OverlapUntil >= start.Unix() {
				marker.OverlapUntil = max(last.Deadline, last.OverlapUntil)
			}
		}
		for len(history) > 0 && history[len(history)-1].From >= marker.From {
			history = history[:len(history)-1]
		}
		return append(history, marker)
	}
	if err := editBillingHistory(ctx, db, channelID, poolID, begin); err != nil {
		return err
	}
	pushErr := push(pushCtx)
	finish := func(history []models.BillingKeyVersion) []models.BillingKeyVersion {
		if len(history) == 0 || history[len(history)-1].Pending != op {
			return history
		}
		marker := &history[len(history)-1]
		marker.Pending = ""
		marker.Deadline = 0
		if marker.OverlapUntil > 0 {
			return history
		}
		if pushErr != nil && newapi.IsConfirmedRejection(pushErr) {
			return previous
		}
		if n := len(previous); n > 0 && len(slots) > 0 && slices.Equal(previous[n-1].Slots, slots) {
			return previous
		}
		if pushErr == nil && len(slots) > 0 {
			return append(history, models.BillingKeyVersion{From: time.Now().Unix() + 1, Slots: slots})
		}
		return history
	}
	if err := editBillingHistory(ctx, db, channelID, poolID, finish); err != nil {
		return err
	}
	if pushErr != nil {
		return UpstreamErr(pushErr)
	}
	return nil
}
