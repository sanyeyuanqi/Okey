package channels

import (
	"context"
	"encoding/json"
	"fmt"

	"gorm.io/gorm"
)

// Key slot → template → AWS bucket. Single and aggregated uploads use slot zero.
type completedUploadKeys map[int]map[int64]map[string]bool

func completedPlacements(ctx context.Context, orm *gorm.DB, supplyID int) (completedUploadKeys, map[uploadPosition]int, error) {
	var rows []struct {
		ID         int
		Completed  bool
		TemplateID int64
		Spec       json.RawMessage
	}
	if err := orm.WithContext(ctx).Raw(`SELECT c.id, c.template_id, c.spec,
		(c.deleted_at <> 0 OR NOT `+fmt.Sprintf(lostChannelCond, "s.status")+`) AS completed FROM nasub_channel c
		JOIN nasub_supply s ON s.id = c.supply_id
		WHERE c.supply_id = ? AND c.template_id IS NOT NULL`, supplyID).Scan(&rows).Error; err != nil {
		return nil, nil, err
	}
	done := make(completedUploadKeys)
	latest := make(map[uploadPosition]int)
	for _, row := range rows {
		spec := ParseSpec(row.Spec)
		position := uploadPosition{template: row.TemplateID, slot: spec.UploadKeySlot, bucket: spec.AWSBucket}
		latest[position] = max(latest[position], row.ID)
		if !row.Completed {
			continue
		}
		if done[spec.UploadKeySlot] == nil {
			done[spec.UploadKeySlot] = make(map[int64]map[string]bool)
		}
		templates := done[spec.UploadKeySlot]
		if templates[row.TemplateID] == nil {
			templates[row.TemplateID] = make(map[string]bool)
		}
		templates[row.TemplateID][spec.AWSBucket] = true
	}
	return done, latest, nil
}
