package models

import (
	"encoding/json"
	"errors"
	"time"
)

type PoolCategoryRule struct {
	// UpstreamGroups lists the selected group names. An empty array clears the selection.
	UpstreamGroups []string `json:"upstream_groups"`
	// ExcludedModels lists public model IDs omitted from new pushes to this site.
	// Omitted on legacy writes, explicitly empty to clear the selection.
	ExcludedModels []string `json:"excluded_models"`
	// UpstreamGroup is the first selected group, retained for older clients.
	UpstreamGroup      string  `json:"upstream_group"`
	Discount           float64 `json:"discount"`
	RejectDuplicateKey bool    `json:"rejectDuplicateKey"`
	// Legacy editors do not send the duplicate policy when saving groups or discounts.
	duplicatePolicyOmitted bool
}

func (r *PoolCategoryRule) UnmarshalJSON(data []byte) error {
	type fields PoolCategoryRule
	var wire struct {
		fields
		Policy json.RawMessage `json:"rejectDuplicateKey"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	rule := PoolCategoryRule(wire.fields)
	switch string(wire.Policy) {
	case "":
		rule.duplicatePolicyOmitted = true
	case "true":
		rule.RejectDuplicateKey = true
	case "false":
	default:
		return errors.New("rejectDuplicateKey 须为布尔值")
	}
	*r = rule
	return nil
}

func (r PoolCategoryRule) WithPreviousDuplicatePolicy(previous PoolCategoryRule) PoolCategoryRule {
	if r.duplicatePolicyOmitted {
		r.RejectDuplicateKey = previous.RejectDuplicateKey
		r.duplicatePolicyOmitted = false
	}
	return r
}

// Groups also reads rows and history snapshots saved before multi-select.
// A legacy group name is one literal string, even when it contains a comma.
func (r PoolCategoryRule) Groups() []string {
	if r.UpstreamGroups != nil {
		return r.UpstreamGroups
	}
	if r.UpstreamGroup != "" {
		return []string{r.UpstreamGroup}
	}
	return []string{}
}

func (r PoolCategoryRule) MarshalJSON() ([]byte, error) {
	type fields PoolCategoryRule
	if r.ExcludedModels == nil {
		r.ExcludedModels = []string{}
	}
	r.UpstreamGroups = r.Groups()
	r.UpstreamGroup = ""
	if len(r.UpstreamGroups) > 0 {
		r.UpstreamGroup = r.UpstreamGroups[0]
	}
	return json.Marshal(fields(r))
}

// Only overrides are stored. A missing category has no model exclusions,
// inherits its upstream group and uses a 1.00 multiplier.
type PoolCategoryRules map[string]PoolCategoryRule

func (rules PoolCategoryRules) OrEmpty() PoolCategoryRules {
	if rules == nil {
		return PoolCategoryRules{}
	}
	return rules
}

type PoolPushRuleSnapshot struct {
	AcceptNew          bool              `json:"accept_new"`
	IntakeConfigured   bool              `json:"intake_configured"`
	AcceptedCategories []string          `json:"accepted_categories"`
	PushPriority       *int              `json:"push_priority"`
	PushWeight         *int              `json:"push_weight"`
	CategoryRules      PoolCategoryRules `json:"category_rules"`
}

func (p *Pool) PushRuleSnapshot() PoolPushRuleSnapshot {
	return PoolPushRuleSnapshot{
		AcceptNew: p.AcceptNew, IntakeConfigured: p.IntakeConfigured,
		AcceptedCategories: p.AcceptedCategories, PushPriority: p.PushPriority,
		PushWeight: p.PushWeight, CategoryRules: p.CategoryRules.OrEmpty(),
	}
}

type PoolPushRuleHistory struct {
	ID        int                   `gorm:"primaryKey" json:"id"`
	PoolID    int                   `gorm:"not null;uniqueIndex:uidx_pool_rule_revision" json:"-"`
	Revision  int                   `gorm:"not null;uniqueIndex:uidx_pool_rule_revision" json:"revision"`
	ChangedAt time.Time             `gorm:"not null" json:"changed_at"`
	ChangedBy string                `gorm:"size:128" json:"changed_by"`
	Before    *PoolPushRuleSnapshot `gorm:"column:before_rules;type:text;serializer:json" json:"before"`
	After     PoolPushRuleSnapshot  `gorm:"column:after_rules;type:text;serializer:json;not null" json:"after"`
}

func (*PoolPushRuleHistory) TableName() string { return "nasub_pool_push_rule_history" }
