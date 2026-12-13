package service

import (
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

type KeyFormatOption struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name,omitempty"`
}

type ChannelCatalog struct {
	Formats    []KeyFormatOption
	categories map[string]models.ModelCategoryDefinition
	platforms  map[int]dto.ModelPlatformView
	owners     map[string][]int
}

// Listing channels only requires the public classification names. Include
// disabled platforms here so historical uploads remain identifiable.
func LoadChannelCatalog(db *gorm.DB) (*ChannelCatalog, error) {
	definitions, err := configuredModelCategories(db)
	if err != nil {
		return nil, err
	}
	catalog := &ChannelCatalog{categories: indexCategoryDefinitions(definitions), platforms: map[int]dto.ModelPlatformView{}, owners: map[string][]int{}}
	platforms, err := listModelPlatforms(db, catalog.categories, 0)
	if err != nil {
		return nil, err
	}
	for _, p := range platforms {
		catalog.platforms[p.ID] = p
		for _, code := range p.CategoryCodes {
			catalog.owners[code] = append(catalog.owners[code], p.ID)
		}
	}
	for _, d := range definitions {
		if d.UploadSupported || len(catalog.owners[d.Code]) > 0 {
			catalog.Formats = append(catalog.Formats, KeyFormatOption{Code: d.Code, Name: d.Name, DisplayName: d.DisplayName})
		}
	}
	return catalog, nil
}

func (c *ChannelCatalog) Resolve(row *channels.Classification) {
	row.CategoryName = row.CategoryCode
	if d, ok := c.categories[row.CategoryCode]; ok {
		row.CategoryName, row.CategoryDisplayName = d.Name, d.DisplayName
	}
	if row.PlatformID == 0 {
		if owners := c.owners[row.CategoryCode]; len(owners) == 1 {
			row.PlatformID = owners[0]
		}
	}
	if p, ok := c.platforms[row.PlatformID]; ok {
		row.PlatformName, row.PlatformCode = p.Name, p.Code
	}
}
