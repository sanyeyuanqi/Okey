package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func translatedModelList(csv string, replacements map[string]string) string {
	names := channels.ModelList(csv)
	for i, name := range names {
		if target, ok := replacements[name]; ok {
			names[i] = target
		}
	}
	return strings.Join(names, ",")
}

func openRouterModelsView(row models.TypeModels) dto.TypeModelsView {
	ids := models.OpenRouterModelAliases(row.Models)
	return dto.TypeModelsView{ChannelType: row.ChannelType, Models: translatedModelList(row.Models, ids), Disabled: translatedModelList(row.Disabled, ids)}
}

// Install only the requested new defaults. Explicit redirects win; old mappings
// keyed by the full name move to the public ID unless it already has an override.
func addOpenRouterRedirects(tx *gorm.DB, ids map[string]string, actor int) error {
	if len(ids) == 0 {
		return nil
	}
	code := models.ModelCategoryForChannelType(models.OpenRouterChannelType)
	row := models.CategoryModelMappings{CategoryCode: code, Mappings: "{}"}
	row.CreateBy, row.UpdateBy = actor, actor
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
		return err
	}
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "category_code = ?", code).Error; err != nil {
		return err
	}
	var pairs map[string]string
	if err := json.Unmarshal([]byte(row.Mappings), &pairs); err != nil || pairs == nil {
		return errors.New("OpenRouter 分类模型映射存储格式无效")
	}
	for upstream, public := range ids {
		if public == upstream {
			continue
		}
		if _, set := pairs[public]; set {
			continue
		}
		target := upstream
		if original, ok := pairs[upstream]; ok {
			target = original
			delete(pairs, upstream)
		}
		pairs[public] = target
	}
	raw, err := json.Marshal(pairs)
	if err != nil {
		return err
	}
	return tx.Model(&row).Updates(map[string]any{"mappings": string(raw), "update_by": actor}).Error
}

// SeedOpenRouterRedirects runs once during upgrade, inside the migration's
// transaction. Reads never recreate a mapping an operator has removed.
func SeedOpenRouterRedirects(tx *gorm.DB) error {
	var row models.TypeModels
	if err := tx.Where("channel_type = ?", models.OpenRouterChannelType).Limit(1).Find(&row).Error; err != nil {
		return err
	}
	return addOpenRouterRedirects(tx, models.OpenRouterModelAliases(row.Models), 0)
}

func (e *TypeModels) SaveOpenRouter(ctx context.Context, req dto.TypeModelsSaveReq, actor int, actorName string) (dto.TypeModelsView, error) {
	var view dto.TypeModelsView
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := models.TypeModels{ChannelType: models.OpenRouterChannelType}
		row.CreateBy = actor
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "channel_type = ?", models.OpenRouterChannelType).Error; err != nil {
			return err
		}
		oldIDs := models.OpenRouterModelAliases(row.Models)
		rawNames := make(map[string]string, len(oldIDs))
		for raw, id := range oldIDs {
			rawNames[id] = raw
		}
		names, off, err := typeModelSelection(translatedModelList(req.Models, rawNames), translatedModelList(req.Disabled, rawNames))
		if err != nil {
			return err
		}
		row.Models, row.Disabled = strings.Join(names, ","), strings.Join(off, ",")
		row.UpdateBy = actor
		ids := models.OpenRouterModelAliases(row.Models)
		added := make(map[string]string)
		for raw, id := range ids {
			if old, ok := oldIDs[raw]; ok && old != id {
				return ValidationError{fmt.Errorf("模型 ID %s 已被占用，请使用独立的模型 ID 并在分类模型映射中设置上游名称", old)}
			}
			if _, exists := oldIDs[raw]; !exists && raw != id {
				added[raw] = id
			}
		}
		if err := addOpenRouterRedirects(tx, added, actor); err != nil {
			return err
		}
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		view = openRouterModelsView(row)
		return nil
	})
	if err == nil {
		_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: actor, ActorName: actorName, Action: "type_models.save",
			Target: "type_models", TargetID: "20", Success: true, Detail: audit.Detail{"channel_type": models.OpenRouterChannelType, "models": view.Models, "disabled": view.Disabled}})
	}
	return view, err
}
