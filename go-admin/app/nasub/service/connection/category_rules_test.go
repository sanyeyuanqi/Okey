package connection

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
)

func TestPoolCategoryOverridesValidateAndCanonicalize(t *testing.T) {
	for _, rules := range []models.PoolCategoryRules{
		{"unrecognized": {Discount: 1}},
		{"openai": {Discount: 1}, "openai_gpt": {Discount: 1}},
		{"openai": {Discount: 0}}, {"openai": {Discount: 10.01}}, {"openai": {Discount: 1.001}},
		{"openai": {Discount: 1, UpstreamGroup: strings.Repeat("长", 256)}},
		{"openai": {Discount: 1, UpstreamGroup: "a\nb"}},
		{"openai": {Discount: 1, UpstreamGroups: []string{"valid", "x\x00y"}}},
		{"openai": {Discount: 1, UpstreamGroups: []string{"valid", strings.Repeat("长", 256)}}},
	} {
		err := mergeCategoryRules(&Merged{}, models.Pool{}, Input{CategoryRules: rules})
		statusErr(t, err, 400)
	}
	m := Merged{}
	err := mergeCategoryRules(&m, models.Pool{}, Input{CategoryRules: models.PoolCategoryRules{
		"openai": {Discount: 0.01}, "aws_bedrock": {Discount: 1}, "azure": {Discount: 10},
	}})
	if err != nil || len(m.CategoryRules) != 2 || m.CategoryRules["openai_gpt"].Discount != 0.01 || m.NeedsReload() {
		t.Fatalf("unexpected overrides %+v, err %v", m.CategoryRules, err)
	}
}

func TestPoolExcludedModelValidation(t *testing.T) {
	tooMany := make([]string, models.MaxTypeModels+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("model-%d", i)
	}
	for _, ids := range [][]string{
		{" "}, {"model,other"}, {"model id"}, {"a\x00b"}, {strings.Repeat("长", 129)}, tooMany,
	} {
		err := mergeCategoryRules(&Merged{}, models.Pool{}, Input{CategoryRules: models.PoolCategoryRules{
			"openai": {Discount: 1, ExcludedModels: ids},
		}})
		statusErr(t, err, 400)
	}
	// Count distinct IDs only. Whitespace is trimmed, case and punctuation are significant.
	names := append(tooMany[:models.MaxTypeModels:models.MaxTypeModels], " model-1 ")
	if ids, err := mergeExcludedModels(names, nil); err != nil || !slices.Equal(ids, tooMany[:models.MaxTypeModels]) {
		t.Fatalf("valid exclusion list changed: %v / %v", ids, err)
	}
}

func TestCategoryRuleLegacyWritesPreserveMultiGroupSelection(t *testing.T) {
	selected := []string{"A,B", "second"}
	row := models.Pool{CategoryRules: models.PoolCategoryRules{"openai_gpt": {Discount: 1, UpstreamGroups: selected}}}
	for _, rule := range []models.PoolCategoryRule{
		{UpstreamGroup: "A,B", Discount: 1},
		{UpstreamGroups: []string{"second", " A,B ", "", "second"}, Discount: 1},
	} {
		m := Merged{}
		if err := mergeCategoryRules(&m, row, Input{CategoryRules: models.PoolCategoryRules{"openai": rule}}); err != nil ||
			len(m.Fields) != 0 || !slices.Equal(m.CategoryRules["openai_gpt"].Groups(), selected) {
			t.Fatalf("round trip changed selection: %v, %v", m, err)
		}
	}
	for _, replacement := range []models.PoolCategoryRules{
		{}, {"openai_gpt": {UpstreamGroup: "other", Discount: 1}},
	} {
		err := mergeCategoryRules(&Merged{}, row, Input{CategoryRules: replacement})
		statusErr(t, err, 409)
	}
	m := Merged{}
	if err := mergeCategoryRules(&m, row, Input{CategoryRules: models.PoolCategoryRules{
		"openai_gpt": {Discount: 1, UpstreamGroups: []string{}, UpstreamGroup: "stale"},
	}}); err != nil || len(m.CategoryRules) != 0 || !slices.Contains(m.Fields, "category_rules") {
		t.Fatalf("explicit clear failed: %v, %v", m, err)
	}
}
