package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/dto"
)

func configuredModelCategories(db *gorm.DB) ([]models.ModelCategoryDefinition, error) {
	var custom []models.CustomModelCategory
	if err := db.Order("code").Find(&custom).Error; err != nil {
		return nil, err
	}
	all := models.ConfigurableModelCategories()
	for _, category := range custom {
		all = append(all, models.ModelCategoryDefinition{Code: category.Code, Name: category.Name})
	}
	var labels []models.ModelCategoryDisplayName
	if err := db.Find(&labels).Error; err != nil {
		return nil, err
	}
	overrides := make(map[string]string, len(labels))
	for _, label := range labels {
		overrides[label.Code] = label.Name
	}
	for i, category := range all {
		if name, ok := overrides[category.Code]; ok {
			all[i].Name = name
			all[i].DisplayName = name
		}
	}
	return all, nil
}

func modelCategoryIndex(db *gorm.DB) (map[string]models.ModelCategoryDefinition, error) {
	all, err := configuredModelCategories(db)
	if err != nil {
		return nil, err
	}
	return indexCategoryDefinitions(all), nil
}

func indexCategoryDefinitions(all []models.ModelCategoryDefinition) map[string]models.ModelCategoryDefinition {
	index := make(map[string]models.ModelCategoryDefinition, len(all))
	for _, category := range all {
		index[category.Code] = category
	}
	return index
}

// ListWithCategories preserves the default numeric response. Supplementary
// labels are an explicit configuration-page opt-in.
func (e *TypeModels) ListWithCategories(ctx context.Context, include bool) ([]dto.TypeModelsView, error) {
	if !include {
		return e.List()
	}
	db := e.Orm.WithContext(ctx)
	categories, err := configuredModelCategories(db)
	if err != nil {
		return nil, err
	}
	return e.listModelsForDefinitions(db, categories)
}

func (e *TypeModels) listModelsForDefinitions(db *gorm.DB, categories []models.ModelCategoryDefinition) ([]dto.TypeModelsView, error) {
	out, err := e.List()
	if err != nil {
		return nil, err
	}
	var codes []string
	for _, category := range categories {
		if !slices.Contains(models.AllowedChannelTypes, category.ChannelType) {
			codes = append(codes, category.Code)
		}
	}
	var rows []models.CategoryModels
	if err := db.Where("code IN ?", codes).Find(&rows).Error; err != nil {
		return nil, err
	}
	byCode := make(map[string]models.CategoryModels, len(rows))
	for _, row := range rows {
		byCode[row.Code] = row
	}
	indices := make(map[int]int, len(out))
	for i, row := range out {
		indices[row.ChannelType] = i
	}
	for _, category := range categories {
		if slices.Contains(models.AllowedChannelTypes, category.ChannelType) {
			if category.DisplayName != "" {
				if i, ok := indices[category.ChannelType]; ok {
					out[i].DisplayName = category.DisplayName
				} else {
					// A name-only edit does not create a numeric whitelist row.
					out = append(out, dto.TypeModelsView{ChannelType: category.ChannelType, DisplayName: category.DisplayName})
				}
			}
			continue
		}
		row := byCode[category.Code]
		out = append(out, dto.TypeModelsView{Code: category.Code, Name: category.Name, DisplayName: category.DisplayName, Models: row.Models, Disabled: row.Disabled})
	}
	return out, nil
}

func (e *TypeModels) saveCategory(ctx context.Context, req dto.TypeModelsSaveReq, by int, byName string) error {
	definitions, err := modelCategoryIndex(e.Orm.WithContext(ctx))
	if err != nil {
		return err
	}
	category, ok := definitions[models.CanonicalModelCategoryCode(req.CategoryCode)]
	if !ok || slices.Contains(models.AllowedChannelTypes, category.ChannelType) {
		return ValidationError{errors.New("不支持的模型分类编码")}
	}
	names, off, err := typeModelSelection(req.Models, req.Disabled)
	if err != nil {
		return err
	}
	row := models.CategoryModels{Code: category.Code, Models: strings.Join(names, ","), Disabled: strings.Join(off, ",")}
	row.CreateBy, row.UpdateBy = by, by
	if err := e.Orm.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"models", "disabled", "update_by", "updated_at", "deleted_at"}),
	}).Create(&row).Error; err != nil {
		return err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: by, ActorName: byName, Action: "type_models.save",
		Target: "type_models", TargetID: category.Code, Success: true,
		Detail: audit.Detail{"category_code": category.Code, "category_name": category.Name, "models": row.Models,
			"count": len(names), "enabled": len(names) - len(off), "disabled": len(off)}})
	return nil
}
