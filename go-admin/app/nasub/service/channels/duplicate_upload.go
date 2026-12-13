package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

type duplicateKeyCheck struct {
	existing map[string]bool
	// A legacy submission can intentionally fan one key slot out to several
	// templates or AWS regions. Different slots still must not reuse the key.
	submitted map[string]int
}

const (
	duplicateStored   = "该站点此分类已接收相同密钥，请移除重复密钥后重试"
	duplicateInUpload = "本次上传包含重复密钥，该站点此分类不接收重复密钥"
)

// Lock sites in a consistent order. A later request sees any keys the
// previous one committed. Sites accepting duplicates need no extra lock.
func prepareDuplicateChecks(ctx context.Context, db *gorm.DB, channelType, refill int, settings map[int64]poolPushSettings) (*gorm.DB, map[int64]*duplicateKeyCheck, func(), error) {
	category := models.ModelCategoryForChannelType(channelType)
	var pools []int64
	for id, cfg := range settings {
		if cfg.CategoryRules[category].RejectDuplicateKey {
			pools = append(pools, id)
		}
	}
	slices.Sort(pools)
	var releases []func()
	release := func() {
		for i := len(releases) - 1; i >= 0; i-- {
			releases[i]()
		}
	}
	checks := make(map[int64]*duplicateKeyCheck, len(pools))
	for _, pool := range pools {
		locked, unlock, err := acquireUploadLock(ctx, db, fmt.Sprintf("duplicate:%d:%d", pool, channelType), true)
		if err != nil {
			release()
			return nil, nil, nil, err
		}
		releases = append(releases, unlock)
		db = locked
		keys, err := currentSiteKeys(ctx, db, pool, channelType, refill)
		if err != nil {
			release()
			return nil, nil, nil, fmt.Errorf("读取站点已有密钥指纹失败: %w", err)
		}
		checks[pool] = &duplicateKeyCheck{existing: keys, submitted: make(map[string]int)}
	}
	return db, checks, release, nil
}

// A supply owns the local category, even when multiple local adapters use
// the same upstream type. The newest known slot map includes key rotations.
// Legacy placements without a usable map contribute no credential identity.
func currentSiteKeys(ctx context.Context, db *gorm.DB, pool int64, channelType, refill int) (map[string]bool, error) {
	q := db.WithContext(ctx).Table("nasub_channel_placement p").
		Select("p.billing_key_history").
		Joins("JOIN nasub_channel c ON c.id = p.channel_id").
		Joins("JOIN nasub_supply s ON s.id = c.supply_id").
		Where("p.pool_id = ? AND s.type = ? AND p.state = ?", pool, channelType, models.PlacementCreated).
		Where("c.deleted_at = 0 AND p.deleted_at = 0 AND (p.state_hash IS NULL OR p.state_hash <> 0)")
	if refill > 0 {
		// A refill repairs its own original placements. Other batches,
		// including ones submitted by this same owner, still count.
		q = q.Where("s.id <> ?", refill)
	}
	rows, err := q.Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	existing := make(map[string]bool)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if len(raw) == 0 {
			continue
		}
		var history []models.BillingKeyVersion
		if err := json.Unmarshal(raw, &history); err != nil {
			return nil, err
		}
		if len(history) > 0 {
			for _, key := range history[len(history)-1].Slots {
				existing[key] = true
			}
		}
	}
	return existing, rows.Err()
}

func (c *duplicateKeyCheck) check(slots []string, keySlot int) string {
	if c == nil {
		return ""
	}
	if len(slots) == 0 {
		return "暂时无法核对密钥是否重复，请稍后重试"
	}
	seen := make(map[string]bool, len(slots))
	for _, key := range slots {
		if c.existing[key] {
			return duplicateStored
		}
		previous, submitted := c.submitted[key]
		if seen[key] || submitted && previous != keySlot {
			return duplicateInUpload
		}
		seen[key] = true
	}
	for key := range seen {
		c.submitted[key] = keySlot
	}
	return ""
}
