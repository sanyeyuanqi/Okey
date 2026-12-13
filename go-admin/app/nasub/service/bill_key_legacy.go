package service

import (
	"context"
	"encoding/json"
	"errors"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// Recover a key for a legacy bill whose logs have expired only if every site
// could have charged the entire window to the same single credential.
func legacyWindowKey(ctx context.Context, db *gorm.DB, supplyID int, windowStart, windowEnd int64) (string, bool, error) {
	if windowStart >= windowEnd {
		return "", false, nil
	}
	q := db.WithContext(ctx)
	var supply models.Supply
	if err := q.Unscoped().Select("mode", "key_count").First(&supply, supplyID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", false, nil
		}
		return "", false, err
	}
	if (supply.Mode != "" && supply.Mode != "single") || supply.KeyCount < 0 || supply.KeyCount > 1 {
		return "", false, nil
	}
	var placements []struct{ History *string }
	// Include withdrawn placements and deleted channels, whose past usage was
	// included when the bill was frozen. NULL is the pre-timeline convention.
	if err := q.Table("nasub_channel c").Joins("LEFT JOIN nasub_channel_placement p ON p.channel_id = c.id").
		Where("c.supply_id = ?", supplyID).Select("p.billing_key_history AS history").Scan(&placements).Error; err != nil {
		return "", false, err
	}
	var key string
	for _, p := range placements {
		var versions []models.BillingKeyVersion
		if p.History != nil {
			if err := json.Unmarshal([]byte(*p.History), &versions); err != nil {
				return "", false, err
			}
		}
		candidate, ok := singleWindowKey(versions, windowStart, windowEnd)
		if !ok || (key != "" && candidate != key) {
			return "", false, nil
		}
		key = candidate
	}
	if key == "" {
		key = "slot:0"
	}
	return key, true, nil
}

// A slot is unknown during a pending rotation. A change at end belongs to
// the next bill, whereas a change at start fully replaces the prior version.
func singleWindowKey(versions []models.BillingKeyVersion, start, end int64) (string, bool) {
	key := "slot:0"
	for i, v := range versions {
		if i > 0 && v.From <= versions[i-1].From {
			return "", false
		}
		if v.From >= end {
			continue
		}
		nextFrom := end
		if i+1 < len(versions) {
			nextFrom = versions[i+1].From
		}
		if nextFrom <= start {
			continue
		}
		if len(v.Slots) != 1 || v.Slots[0] == "" || v.Slots[0] == models.UnresolvedBillingKey {
			return "", false
		}
		if v.From > start && v.Slots[0] != key {
			return "", false
		}
		key = v.Slots[0]
	}
	return key, true
}
