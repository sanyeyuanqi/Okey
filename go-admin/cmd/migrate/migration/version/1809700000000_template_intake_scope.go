package version

import (
	"runtime"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-upload-navigation").SetVersion(migration.GetFilename(file), preserveTemplateIntakeScope)
}

// Before the switch to per-instance intake, every upload selected an enabled
// local channel group. Materialize the union of what those groups could deliver
// to each existing template. Remote New API groups and historical bindings stay
// available to refills, and current type- and pool-level gates still apply.
func preserveTemplateIntakeScope(db *gorm.DB, version, app string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// New templates are intentionally unbound. Never reinterpret them on a
		// retry after the cutover, or undo an operator's later intake settings.
		record := tx.Where("version = ? AND app_code = ?", version, app).
			FirstOrCreate(&common.Migration{Version: version, AppCode: app})
		if record.Error != nil || record.RowsAffected == 0 {
			return record.Error
		}
		var groups []models.ChannelGroup
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "channel_type", "models").
			Where("enabled = ?", true).Find(&groups).Error; err != nil {
			return err
		}
		byID := make(map[int]models.ChannelGroup, len(groups))
		for _, group := range groups {
			byID[group.Id] = group
		}
		var templates []models.Template
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "group_ids", "channel_type", "models", "enabled").Find(&templates).Error; err != nil {
			return err
		}
		for _, template := range templates {
			modelsCSV := previouslyReceivableModels(template, byID)
			row := tx.Model(&models.Template{}).Where("id = ?", template.Id)
			switch {
			case modelsCSV == "" && template.Enabled:
				// Leave the configured models visible for an operator to review.
				if err := row.UpdateColumn("enabled", false).Error; err != nil {
					return err
				}
			case modelsCSV != "" && modelsCSV != template.Models:
				if err := row.UpdateColumn("models", modelsCSV).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func previouslyReceivableModels(template models.Template, enabled map[int]models.ChannelGroup) string {
	models := channels.ModelList(template.Models)
	allowed := map[string]bool{}
	for _, id := range channels.GroupIdList(template.GroupIds) {
		group, ok := enabled[id]
		if !ok || group.ChannelType != template.ChannelType {
			continue
		}
		scope := channels.ModelList(group.Models)
		if len(scope) == 0 {
			// The old matcher treated an empty group model list as unrestricted.
			return strings.Join(models, ",")
		}
		for _, model := range scope {
			allowed[model] = true
		}
	}
	return strings.Join(slices.DeleteFunc(models, func(m string) bool { return !allowed[m] }), ",")
}
