package connection

import (
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"go-admin/app/nasub/models"
)

func mergeCategoryRules(m *Merged, row models.Pool, in Input) error {
	m.CategoryRules = row.CategoryRules
	if in.CategoryRules == nil {
		return nil
	}
	next := make(models.PoolCategoryRules, len(in.CategoryRules))
	for key, rule := range in.CategoryRules {
		code := models.CanonicalModelCategoryCode(strings.TrimSpace(key))
		if !models.IsConfigurableModelCategory(code) {
			return errf(http.StatusBadRequest, "未知分类 %q", key)
		}
		if _, duplicate := next[code]; duplicate {
			return errf(http.StatusBadRequest, "分类 %q 重复", code)
		}
		if rule.Discount < 0.01 || rule.Discount > 10 || math.Round(rule.Discount*100)/100 != rule.Discount {
			return errf(http.StatusBadRequest, "分类折扣须为 0.01 到 10 之间的数字，最多两位小数")
		}
		previous := row.CategoryRules[code]
		rule = rule.WithPreviousDuplicatePolicy(previous)
		groups, err := mergeUpstreamGroups(rule, previous.Groups())
		if err != nil {
			return err
		}
		rule.UpstreamGroups = groups
		rule.UpstreamGroup = ""
		if len(groups) > 0 {
			rule.UpstreamGroup = groups[0]
		}
		rule.ExcludedModels, err = mergeExcludedModels(rule.ExcludedModels, previous.ExcludedModels)
		if err != nil {
			return err
		}
		next[code] = rule
	}
	// A legacy editor can omit overrides it cannot represent. Require an
	// explicit empty array before clearing a previously multi-group rule.
	for code, previous := range row.CategoryRules {
		if _, present := next[code]; present {
			continue
		}
		if len(previous.Groups()) > 1 {
			return errf(http.StatusConflict, "分类 %s 已配置多个上游分组，请刷新页面并重新选择", code)
		}
		// Older editors may omit a rule entirely when resetting groups and
		// discounts. Require explicit values to lift either restriction.
		if previous.RejectDuplicateKey || len(previous.ExcludedModels) > 0 {
			next[code] = models.PoolCategoryRule{
				Discount: 1, RejectDuplicateKey: previous.RejectDuplicateKey, ExcludedModels: previous.ExcludedModels,
			}
		}
	}
	for code, rule := range next {
		if len(rule.UpstreamGroups) == 0 && len(rule.ExcludedModels) == 0 && rule.Discount == 1 && !rule.RejectDuplicateKey {
			delete(next, code)
		}
	}
	m.CategoryRules = next
	if !maps.EqualFunc(next, row.CategoryRules, func(a, b models.PoolCategoryRule) bool {
		return a.Discount == b.Discount && a.RejectDuplicateKey == b.RejectDuplicateKey &&
			slices.Equal(a.Groups(), b.Groups()) && slices.Equal(a.ExcludedModels, b.ExcludedModels)
	}) {
		m.Fields = append(m.Fields, "category_rules")
	}
	return nil
}

func mergeExcludedModels(names, previous []string) ([]string, error) {
	if names == nil {
		return previous, nil
	}
	// Keep exclusions for models removed from the catalogue. They still
	// apply if a model is re-enabled, until the operator explicitly clears it.
	seen := map[string]bool{}
	var ids []string
	for _, raw := range names {
		id := strings.TrimSpace(raw)
		if err := models.ValidateModelName(id); err != nil {
			return nil, errf(http.StatusBadRequest, "不推送模型无效：%v", err)
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
			if len(ids) > models.MaxTypeModels {
				return nil, errf(http.StatusBadRequest, "每个分类最多可排除 %d 个模型", models.MaxTypeModels)
			}
		}
	}
	if len(ids) == len(previous) && !slices.ContainsFunc(previous, func(id string) bool { return !seen[id] }) {
		return previous, nil
	}
	return ids, nil
}

func mergeUpstreamGroups(rule models.PoolCategoryRule, previous []string) ([]string, error) {
	names := rule.Groups()
	groups := make([]string, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if strings.ContainsFunc(name, unicode.IsControl) {
			return nil, errf(http.StatusBadRequest, "上游分组不能包含控制字符")
		}
		name = strings.TrimSpace(name)
		if utf8.RuneCountInString(name) > 255 {
			return nil, errf(http.StatusBadRequest, "每个上游分组最多 255 个字符")
		}
		if name != "" && !seen[name] {
			seen[name] = true
			groups = append(groups, name)
		}
	}
	if rule.UpstreamGroups == nil && len(previous) > 1 {
		if len(groups) == 1 && groups[0] == previous[0] {
			return previous, nil
		}
		return nil, errf(http.StatusConflict, "此分类已配置多个上游分组，请刷新页面并重新选择")
	}
	// Keep the existing order when only the order of selection changed.
	// This also keeps the single value shown to legacy clients stable.
	if len(previous) == len(groups) && !slices.ContainsFunc(previous, func(group string) bool { return !seen[group] }) {
		return previous, nil
	}
	return groups, nil
}
