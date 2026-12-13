package channels

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

type openRouterAliases map[string]string

func (aliases openRouterAliases) names(names []string) []string {
	if len(aliases) == 0 {
		return names
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if public, ok := aliases[name]; ok {
			name = public
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// Legacy templates and refills may specify overrides under the full model ID.
// Translate only the request-side key. A mapping already using the public ID wins.
func (aliases openRouterAliases) mapping(raw string) string {
	if raw == "" || len(aliases) == 0 {
		return raw
	}
	var entries map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return raw
	}
	changed := false
	for full, public := range aliases {
		if target, ok := entries[full]; ok && full != public {
			if _, exists := entries[public]; !exists {
				entries[public] = target
			}
			delete(entries, full)
			changed = true
		}
	}
	if !changed {
		return raw
	}
	encoded, _ := json.Marshal(entries)
	return string(encoded)
}

// Translate the in-memory templates used for new uploads. Saved templates and
// existing channel specs retain their historical model names.
func prepareOpenRouterUpload(ctx context.Context, db *gorm.DB, templates []Template, disabled map[string]bool) (openRouterAliases, error) {
	if !slices.ContainsFunc(templates, func(t Template) bool { return t.ChannelType == typeOpenRouter }) {
		return nil, nil
	}
	var row models.TypeModels
	if err := db.WithContext(ctx).Select("models").Where("channel_type = ?", typeOpenRouter).Limit(1).Find(&row).Error; err != nil {
		return nil, err
	}
	aliases := openRouterAliases(models.OpenRouterModelAliases(row.Models))
	for full, public := range aliases {
		if disabled[full] {
			disabled[public] = true
		}
	}
	for i := range templates {
		t := &templates[i]
		if t.ChannelType != typeOpenRouter {
			continue
		}
		t.Models = strings.Join(aliases.names(ModelList(t.Models)), ",")
		t.excludedModels = aliases.names(t.excludedModels)
		if t.Extra != nil {
			extra := *t.Extra
			extra.ModelMapping = aliases.mapping(extra.ModelMapping)
			t.Extra = &extra
		}
	}
	return aliases, nil
}
