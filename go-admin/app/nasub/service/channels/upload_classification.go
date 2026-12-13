package channels

import (
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// Classification identifies the uploaded credential format and the model
// platform it belonged to. The upstream channel adapter and routing group
// can both be shared by distinct formats.
type Classification struct {
	CategoryCode        string `json:"category_code"`
	CategoryName        string `json:"category_name"`
	CategoryDisplayName string `json:"category_display_name,omitempty"`
	PlatformID          int    `json:"platform_id"`
	PlatformCode        string `json:"platform_code"`
	PlatformName        string `json:"platform_name"`
}

func classifyUpload(code string, platformID, intakeType int) Classification {
	if code == "" {
		code = models.ModelCategoryForChannelType(intakeType)
	}
	return Classification{CategoryCode: models.CanonicalModelCategoryCode(code), PlatformID: platformID}
}

const channelIntakeType = `COALESCE((SELECT NULLIF(s.type,0) FROM nasub_supply s WHERE s.id = nasub_channel.supply_id AND s.deleted_at = 0),
 (SELECT t.channel_type FROM nasub_template t WHERE t.id = nasub_channel.template_id AND t.deleted_at = 0))`

// The column and key are internal constants. Empty legacy JSON means the
// original intake type is the only local evidence available.
func specAttribute(db *gorm.DB, column, key string) string {
	switch db.Dialector.Name() {
	case "postgres":
		return column + "->>'" + key + "'"
	case "mysql":
		return "NULLIF(JSON_UNQUOTE(JSON_EXTRACT(" + column + ", '$." + key + "')), 'null')"
	default: // SQLite
		return "CASE WHEN json_valid(" + column + ") THEN json_extract(" + column + ", '$." + key + "') END"
	}
}

// Every child of one submission was created with the same format and
// platform, including children subsequently soft-deleted.
func batchSpecAttribute(db *gorm.DB, key string) string {
	return "(SELECT " + specAttribute(db, "origin.spec", key) + " FROM nasub_channel origin WHERE origin.supply_id = nasub_supply.id ORDER BY origin.id LIMIT 1)"
}

func filterUploadCategory(db *gorm.DB, code, captured, intakeType string) *gorm.DB {
	code = models.CanonicalModelCategoryCode(code)
	aliases := models.ModelCategoryCodeAliases(code)
	for _, category := range models.ConfigurableModelCategories() {
		if category.Code == code && category.UploadSupported {
			return db.Where("COALESCE(NULLIF("+captured+",''), CASE WHEN "+intakeType+" = ? THEN ? END) IN ?", category.ChannelType, code, aliases)
		}
	}
	return db.Where(captured+" IN ?", aliases)
}
