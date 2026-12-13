package channels

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

type poolPushSettings struct {
	ID            int
	PushPriority  *int
	PushWeight    *int
	CategoryRules models.PoolCategoryRules `gorm:"serializer:json"`
}

// Read the rules once for this submission, independently of cached connections.
// They become part of the new channel's Spec and are never applied during sync.
func loadPoolPushSettings(ctx context.Context, db *gorm.DB, hits []matchedHit) (map[int64]poolPushSettings, error) {
	ids := make([]int64, 0, len(hits))
	seen := make(map[int64]bool, len(hits))
	for _, hit := range hits {
		if !seen[hit.tpl.PoolID] {
			seen[hit.tpl.PoolID] = true
			ids = append(ids, hit.tpl.PoolID)
		}
	}
	out := make(map[int64]poolPushSettings, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []poolPushSettings
	if err := db.WithContext(ctx).Model(&models.Pool{}).
		Select("id", "push_priority", "push_weight", "category_rules").Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[int64(row.ID)] = row
	}
	return out, nil
}

func (r poolPushSettings) apply(ch *newapi.ChannelInput, category string) error {
	if groups := r.CategoryRules[category].Groups(); len(groups) > 0 {
		for _, group := range groups {
			if strings.Contains(group, ",") {
				return errf(400, "分类 %s 的上游分组名称包含 New API 分隔符，请检查该站点的接收规则", category)
			}
		}
		ch.Group = strings.Join(groups, ",")
	}
	if r.PushPriority != nil {
		ch.Priority = int64(*r.PushPriority)
	}
	if r.PushWeight != nil {
		ch.Weight = *r.PushWeight
	}
	return nil
}
