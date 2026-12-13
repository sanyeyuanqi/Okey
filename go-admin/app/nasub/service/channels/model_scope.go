package channels

import (
	"context"
	"slices"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/intake"
)

const (
	modelScopeAll      = "all"
	modelScopeSelected = "selected"
)

func activeModels(row models.TypeModels, aliases openRouterAliases) []string {
	disabled := aliases.names(ModelList(row.Disabled))
	return slices.DeleteFunc(aliases.names(ModelList(row.Models)), func(name string) bool {
		return slices.Contains(disabled, name)
	})
}

// Both inputs are deduplicated model lists. The template or catalogue can
// reorder a selection without changing its scope.
func sameModels(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, name := range a {
		if !slices.Contains(b, name) {
			return false
		}
	}
	return true
}

func scopeForSelection(names []string, kind int, roster models.TypeModels) string {
	var aliases openRouterAliases
	if kind == typeOpenRouter {
		aliases = models.OpenRouterModelAliases(roster.Models)
	}
	if len(names) > 0 && sameModels(aliases.names(names), activeModels(roster, aliases)) {
		return modelScopeAll
	}
	return modelScopeSelected
}

// Older upload clients and channel edits validate against receiver templates.
// The format catalogue here only describes the user's selection for display.
func selectionScope(ctx context.Context, db *gorm.DB, kind int, names []string) string {
	if len(names) == 0 {
		return modelScopeAll
	}
	rosters, err := intake.ModelSelections(db.WithContext(ctx), []int{kind})
	if err != nil {
		logf("channel model catalogue: %v", err)
		return modelScopeSelected
	}
	return scopeForSelection(names, kind, rosters[kind])
}

func (it *ListItem) readModelSelection(sp Spec, uploaded string, kind int) {
	switch {
	case sp.EditedModelScope != "":
		it.ModelScope, it.SelectedModels = sp.EditedModelScope, ModelList(sp.Models)
	case uploaded != "" && sp.Models != "" && uploaded != sp.Models && !sameModels(ModelList(uploaded), ModelList(sp.Models)):
		// A pre-snapshot model-range edit changed this channel independently of the batch.
		it.SelectedModels = ModelList(sp.Models)
	case it.SupplyCfg != nil:
		it.ModelScope, it.SelectedModels = sp.UploadModelScope, ModelList(it.SupplyCfg.Models)
		if len(it.SelectedModels) == 0 {
			it.ModelScope = modelScopeAll // An empty batch selection requests the full range.
		}
	case sp.UploadModelScope == modelScopeAll:
		it.ModelScope = modelScopeAll
	}
	if it.ModelScope == modelScopeAll {
		it.SelectedModels = nil
	} else if it.ModelScope == "" && len(it.SelectedModels) > 0 {
		it.modelScopeType = kind
		it.ModelScope = modelScopeSelected
	}
}

// Rows predating scopes retain the explicit batch choice. Compare those
// choices to the enabled catalogue, loading each intake type once per page.
func resolveLegacyModelScopes(ctx context.Context, db *gorm.DB, rows []ListItem) {
	var kinds []int
	for _, row := range rows {
		if row.modelScopeType > 0 && !slices.Contains(kinds, row.modelScopeType) {
			kinds = append(kinds, row.modelScopeType)
		}
	}
	if len(kinds) == 0 {
		return
	}
	rosters, err := intake.ModelSelections(db.WithContext(ctx), kinds)
	if err != nil {
		logf("channel model catalogue: %v", err)
		return // The explicit choices remain available if the catalogue is unavailable.
	}
	for i := range rows {
		row := &rows[i]
		if roster, ok := rosters[row.modelScopeType]; ok && scopeForSelection(row.SelectedModels, row.modelScopeType, roster) == modelScopeAll {
			row.ModelScope, row.SelectedModels = modelScopeAll, nil
		}
	}
}
