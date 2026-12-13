package channels

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/intake"
)

// Template is what a submitted channel is shaped by: the one pool it goes to.
// 折扣不落在模板上（模板绑定渠道分组，折扣随绑定走，见 rates.go 的
// GroupRateByTemplate）。GroupIDs 是绑定的渠道分组 id 集合（可多个，须同类
// 型；空 = 未绑定，存量行）。
// Extra is the new-api passthrough baseline (merged under the caller's own
// extra), ProxySealed the encrypted egress address snapshotted into the
// channel's spec.
type Template struct {
	ID            int64
	ManagedIntake bool
	Name          string
	ChannelType   int
	GroupIDs      []int
	BaseURL       string
	Models        string
	Group         string
	PoolID        int64 // 一个模板对应一个站点
	Priority      int64
	Weight        int
	Extra         *models.TemplateExtra
	ProxySealed   []byte
	// Per-site intake limits belong to new uploads, not to the saved template.
	excludedModels []string
}

// GroupIdList splits a 渠道分组 binding column ("1,2,3") into its ids in
// stored order; an empty or unparseable entry is skipped. 解析宽松——列是运
// 营侧写死的 id 集合，坏值按缺席处理（匹配/折扣把它当未绑定）。
func GroupIdList(raw string) []int {
	out := make([]int, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if n, err := strconv.Atoi(part); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

// ListTemplates returns every template, or only the enabled ones, by name.
func ListTemplates(ctx context.Context, orm *gorm.DB, enabledOnly bool) ([]Template, error) {
	q := orm.WithContext(ctx).Model(&models.Template{}).Order("name")
	if enabledOnly {
		q = q.Where("enabled = ?", true)
	}
	var rows []models.Template
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	modelsByType := map[int]string{}
	var managedTypes []int
	for _, row := range rows {
		if row.IntakeKey != nil && !slices.Contains(managedTypes, row.ChannelType) {
			managedTypes = append(managedTypes, row.ChannelType)
		}
	}
	if len(managedTypes) > 0 {
		catalogue, err := intake.ModelSelections(orm.WithContext(ctx), managedTypes)
		if err != nil {
			return nil, err
		}
		for _, row := range catalogue {
			disabled := map[string]bool{}
			for _, name := range ModelList(row.Disabled) {
				disabled[name] = true
			}
			modelsByType[row.ChannelType] = matchClaims(row.Models, disabled, nil)
		}
	}
	out := make([]Template, len(rows))
	for i, t := range rows {
		out[i] = Template{ID: int64(t.Id), Name: t.Name, ChannelType: t.ChannelType, GroupIDs: GroupIdList(t.GroupIds), BaseURL: t.BaseUrl,
			Models: t.Models, Group: t.GroupName, PoolID: t.PoolId,
			Priority: int64(t.Priority), Weight: t.Weight,
			Extra: t.Extra, ProxySealed: t.ProxySealed}
		if t.IntakeKey != nil {
			out[i].ManagedIntake = true
			out[i].Name = fmt.Sprintf("站点 #%d · %s", t.PoolId, models.ModelCategoryForChannelType(t.ChannelType))
			out[i].Models = modelsByType[t.ChannelType]
		}
	}
	return out, nil
}

// EnabledTemplates returns the enabled templates of one channel type.
func EnabledTemplates(ctx context.Context, orm *gorm.DB, channelType int) ([]Template, error) {
	all, err := ListTemplates(ctx, orm, true)
	if err != nil {
		return nil, err
	}
	var out []Template
	for _, t := range all {
		if t.ChannelType == channelType {
			out = append(out, t)
		}
	}
	return out, nil
}

// Sites with transient connection failures stay in the catalogue: the failure
// is reported during planning. A missing site or one that rejects this channel
// category must not participate in either a new submission or its refill.
func templatesTakingNew(ctx context.Context, db *gorm.DB, templates []Template) ([]Template, error) {
	return templatesForCatalogue(ctx, db, templates, true)
}

// The existing-channel editor keeps its former catalogue boundary: enabled
// receiving sites and accepted categories, without requiring the new explicit
// intake acknowledgement. It does not reopen disabled sites or rejected types.
func templatesForEditing(ctx context.Context, db *gorm.DB, templates []Template) ([]Template, error) {
	return templatesForCatalogue(ctx, db, templates, false)
}

func templatesForCatalogue(ctx context.Context, db *gorm.DB, templates []Template, requireIntake bool) ([]Template, error) {
	var rows []models.Pool
	query := db.WithContext(ctx).Select("id", "accepted_categories").Where("accept_new = ?", true)
	if requireIntake {
		query = query.Select("id", "accepted_categories", "category_rules").Where("intake_configured = ?", true)
	}
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	allowed := make(map[int64]*models.Pool, len(rows))
	for i := range rows {
		allowed[int64(rows[i].Id)] = &rows[i]
	}
	// Prefer the operator's existing destinations. The managed fallback must
	// never add a second placement for the same site and adapter alongside them.
	type scope struct {
		pool    int64
		adapter int
	}
	hasLegacy := map[scope]bool{}
	for _, t := range templates {
		if !t.ManagedIntake {
			hasLegacy[scope{t.PoolID, t.ChannelType}] = true
		}
	}
	out := make([]Template, 0, len(templates))
	for _, template := range templates {
		if template.ManagedIntake && (template.Models == "" || hasLegacy[scope{template.PoolID, template.ChannelType}]) {
			continue
		}
		site, ok := allowed[template.PoolID]
		if ok && acceptsChannelType(site.AcceptedCategories, template.ChannelType) {
			code := models.ModelCategoryForChannelType(template.ChannelType)
			template.excludedModels = site.CategoryRules[code].ExcludedModels
			out = append(out, template)
		}
	}
	return out, nil
}

// Filter public IDs before expanding mappings or verifying regional routes.
// IDs are case-sensitive and the surviving models keep their template order.
func excludeModels(claims string, excluded []string) string {
	if len(excluded) == 0 || claims == "" {
		return claims
	}
	kept := slices.DeleteFunc(ModelList(claims), func(name string) bool {
		return slices.Contains(excluded, name)
	})
	return strings.Join(kept, ",")
}

func acceptsChannelType(categories []string, channelType int) bool {
	category := models.ModelCategoryForChannelType(channelType)
	return category != "" && (categories == nil || slices.Contains(categories, category))
}

// Read immediately before a new remote write, including queued batch members.
// The runtime connection can still be serving an older snapshot during reload.
func newChannelAllowed(ctx context.Context, db *gorm.DB, poolID int64, channelType int) (bool, error) {
	_, allowed, err := newChannelRule(ctx, db, poolID, channelType)
	return allowed, err
}

func newChannelRule(ctx context.Context, db *gorm.DB, poolID int64, channelType int) (models.PoolCategoryRule, bool, error) {
	var row models.Pool
	q := db.WithContext(ctx).Select("accept_new", "accepted_categories", "intake_configured", "category_rules").Where("id = ?", poolID).Limit(1).Find(&row)
	allowed := q.RowsAffected == 1 && row.AcceptNew && row.IntakeConfigured && acceptsChannelType(row.AcceptedCategories, channelType)
	return row.CategoryRules[models.ModelCategoryForChannelType(channelType)], allowed, q.Error
}
