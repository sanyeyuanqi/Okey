package channels

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// Each result belongs to a physical receiving site and a specific credential
// within the upload. In particular, a single-key refill may use a different
// key at the same upload slot. Compare the actual region-independent billing
// fingerprints and keep them entirely outside the API response.
type verifiedAWSGroup struct {
	supply, slot int
	owner, pool  int64
	keys         string
	channelOnly  int
}

func loadVerifiedAWSModels(ctx context.Context, db *gorm.DB, caller Caller, items []ListItem) error {
	visible := make(map[int]int)
	var supplies, pools []int64
	for i, it := range items {
		if it.hasVerifiedAWSModels && it.SupplyID > 0 && it.PoolID > 0 {
			visible[it.ID] = i
			supplies = append(supplies, int64(it.SupplyID))
			pools = append(pools, it.PoolID)
		}
	}
	if len(visible) == 0 {
		return nil
	}
	slices.Sort(supplies)
	slices.Sort(pools)
	attr := func(key string) string { return specAttribute(db, "nasub_channel.spec", key) }
	// Read only successful, still-present placements. Include siblings on
	// other pages, under the same authorization scope as the visible row.
	q := caller.Scope().scope(db.WithContext(ctx).Model(&models.Channel{})).
		Joins("JOIN nasub_channel_placement p ON p.channel_id = nasub_channel.id AND p.deleted_at = 0").
		Where("nasub_channel.supply_id IN ? AND p.pool_id IN ?", slices.Compact(supplies), slices.Compact(pools)).
		Where("p.state = ? AND p.newapi_channel_id > 0 AND (p.state_hash IS NULL OR p.state_hash <> 0)", models.PlacementCreated).
		Where(attr("aws_bucket")+" IN ?", []string{"us", "eu", "global"}).
		Where(attr("aws_verified_models") + " IS NOT NULL")
	var rows []struct {
		ID, SupplyID, Slot, ChannelType int
		PoolID, OwnerID                 int64
		Bucket, Verified                string
		History                         json.RawMessage
	}
	if err := q.Select("nasub_channel.id, nasub_channel.supply_id, nasub_channel.owner_user_id AS owner_id, " +
		"p.pool_id, p.billing_key_history AS history, " + attr("type") + " AS channel_type, " +
		attr("upload_key_slot") + " AS slot, " + attr("aws_bucket") + " AS bucket, " +
		attr("aws_verified_models") + " AS verified").Scan(&rows).Error; err != nil {
		return err
	}
	groups := make(map[verifiedAWSGroup]map[string][]string)
	anchors := make(map[int]verifiedAWSGroup)
	for _, row := range rows {
		var names []string
		if row.ChannelType != typeAWS || json.Unmarshal([]byte(row.Verified), &names) != nil || len(names) == 0 {
			continue
		}
		group := verifiedAWSGroup{supply: row.SupplyID, owner: row.OwnerID, pool: row.PoolID, slot: row.Slot}
		var history []models.BillingKeyVersion
		if len(row.History) > 0 && json.Unmarshal(row.History, &history) != nil {
			continue
		}
		if len(history) > 1 || len(history) == 1 && (history[0].From != 0 || history[0].Pending != "") {
			continue // key rotation or an unresolved upstream edit
		}
		if len(history) == 1 && len(history[0].Slots) > 0 && !slices.Contains(history[0].Slots, "") {
			slices.Sort(history[0].Slots)
			group.keys = strings.Join(history[0].Slots, "\x00")
		} else {
			group.channelOnly = row.ID
		}
		if index, ok := visible[row.ID]; ok && items[index].PoolID == row.PoolID {
			anchors[index] = group
		}
		if groups[group] == nil {
			groups[group] = make(map[string][]string)
		}
		groups[group][row.Bucket] = append(groups[group][row.Bucket], names...)
	}
	for _, buckets := range groups {
		for bucket, names := range buckets {
			slices.Sort(names)
			buckets[bucket] = slices.Compact(names)
		}
	}
	for index, group := range anchors {
		items[index].AWSVerifiedModelsByBucket = groups[group]
	}
	return nil
}
