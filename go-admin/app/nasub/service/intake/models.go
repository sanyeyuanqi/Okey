package intake

import (
	"slices"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// ModelSelections reads each channel's configured whitelist from the same
// table as its editor. A missing configuration supplies no models.
func ModelSelections(db *gorm.DB, channelTypes []int) (map[int]models.TypeModels, error) {
	byType := make(map[int]models.TypeModels, len(channelTypes))
	var numeric []int
	var codes []string
	byCode := make(map[string]int)
	for _, kind := range channelTypes {
		category, ok := models.SupplementaryModelCategory(models.ModelCategoryForChannelType(kind))
		if ok && category.UploadSupported {
			if _, seen := byCode[category.Code]; !seen {
				codes = append(codes, category.Code)
				byCode[category.Code] = kind
			}
		} else if !slices.Contains(numeric, kind) {
			numeric = append(numeric, kind)
		}
	}
	if len(numeric) > 0 {
		var rows []models.TypeModels
		if err := db.Select("channel_type", "models", "disabled").Where("channel_type IN ?", numeric).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			byType[row.ChannelType] = row
		}
	}
	if len(codes) > 0 {
		var rows []models.CategoryModels
		if err := db.Select("code", "models", "disabled").Where("code IN ?", codes).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			kind := byCode[row.Code]
			byType[kind] = models.TypeModels{ChannelType: kind, Models: row.Models, Disabled: row.Disabled}
		}
	}
	return byType, nil
}
