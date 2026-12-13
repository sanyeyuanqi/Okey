package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/intake"
)

// Re-read the upload catalogue at submission time. Templates may predate a
// category edit and can contain names the administrator has since removed.
func categoryUploadModels(ctx context.Context, db *gorm.DB, channelType int, requested []string, aliases openRouterAliases) ([]string, string, error) {
	selections, err := intake.ModelSelections(db.WithContext(ctx), []int{channelType})
	if err != nil {
		return nil, "", err
	}
	active := activeModels(selections[channelType], aliases)
	if len(active) == 0 {
		return nil, "", errf(400, "所选分类暂无启用的模型")
	}
	for _, model := range requested {
		if !slices.Contains(active, model) {
			return nil, "", errf(400, "模型 %s 已不在此分类的启用名单中，请重新选择模型", model)
		}
	}
	if len(requested) == 0 {
		return active, modelScopeAll, nil
	}
	if len(requested) == len(active) {
		return requested, modelScopeAll, nil
	}
	return requested, modelScopeSelected, nil
}

// Apply configured redirects to the selected public models, retaining their
// existing targets when the configuration does not specify a redirect.
func selectedModelMapping(existing, modelsCSV string, redirects map[string]string) (string, error) {
	var baseline map[string]json.RawMessage
	if existing != "" {
		if err := json.Unmarshal([]byte(existing), &baseline); err != nil {
			return "", fmt.Errorf("读取模型映射失败: %w", err)
		}
	}
	selected := make(map[string]json.RawMessage)
	for _, model := range ModelList(modelsCSV) {
		if redirect, ok := redirects[model]; ok {
			selected[model], _ = json.Marshal(redirect)
		} else if redirect, ok := baseline[model]; ok {
			selected[model] = redirect
		}
	}
	if len(selected) == 0 {
		return "", nil
	}
	raw, err := json.Marshal(selected)
	return string(raw), err
}

func loadCategoryModelMappings(ctx context.Context, orm *gorm.DB, channelType int) (map[string]string, error) {
	category := models.ModelCategoryForChannelType(channelType)
	if category == "" {
		return nil, nil
	}
	var row models.CategoryModelMappings
	query := orm.WithContext(ctx).Select("mappings").Where("category_code = ?", category).Limit(1).Find(&row)
	if query.Error != nil || query.RowsAffected == 0 {
		return nil, query.Error
	}
	var mappings map[string]string
	if err := json.Unmarshal([]byte(row.Mappings), &mappings); err != nil {
		return nil, fmt.Errorf("decode category model mappings for %s: %w", category, err)
	}
	return mappings, nil
}

// Keep the template or channel mapping authoritative for each explicitly
// supplied alias. Apply category defaults only to models this placement exposes.
func mergeCategoryModelMappings(existing, modelList string, defaults map[string]string) string {
	if len(defaults) == 0 {
		return existing
	}
	mappings := map[string]json.RawMessage{}
	if existing != "" && (json.Unmarshal([]byte(existing), &mappings) != nil || mappings == nil) {
		return existing
	}
	changed := false
	for _, name := range ModelList(modelList) {
		target, mapped := defaults[name]
		if _, hasOverride := mappings[name]; mapped && !hasOverride {
			mappings[name], _ = json.Marshal(target)
			changed = true
		}
	}
	if !changed {
		return existing
	}
	encoded, err := json.Marshal(mappings)
	if err != nil {
		return existing
	}
	return string(encoded)
}

func upstreamTestModel(model, mapping string) string {
	var mappings map[string]json.RawMessage
	var target string
	if json.Unmarshal([]byte(mapping), &mappings) == nil && json.Unmarshal(mappings[model], &target) == nil && target != "" {
		return target
	}
	return model
}
