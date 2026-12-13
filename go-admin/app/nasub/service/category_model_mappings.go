package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/dto"
)

type CategoryModelMappings struct{ coreservice.Service }

func validUpstreamModelID(id string) error {
	if n := utf8.RuneCountInString(id); n < 1 || n > 512 || strings.ContainsAny(id, ",") || strings.ContainsFunc(id, unicode.IsSpace) || strings.ContainsFunc(id, unicode.IsControl) {
		return ValidationError{errors.New("上游模型 ID 须为 1 至 512 个字符，不能包含逗号、空白或控制字符")}
	}
	return nil
}

func categoryMappingView(code, raw string) (dto.CategoryModelMappingsView, error) {
	out := dto.CategoryModelMappingsView{CategoryCode: code, Mappings: []dto.CategoryModelMappingEntry{}}
	if raw == "" {
		return out, nil
	}
	var pairs map[string]string
	if err := json.Unmarshal([]byte(raw), &pairs); err != nil || pairs == nil {
		return out, errors.New("分类模型映射存储格式无效")
	}
	names := make([]string, 0, len(pairs))
	for name := range pairs {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out.Mappings = append(out.Mappings, dto.CategoryModelMappingEntry{Model: name, UpstreamModel: pairs[name]})
	}
	return out, nil
}

func (e *CategoryModelMappings) List(ctx context.Context) ([]dto.CategoryModelMappingsView, error) {
	categories, err := configuredModelCategories(e.Orm.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(categories))
	for _, category := range categories {
		codes = append(codes, category.Code)
	}
	var rows []models.CategoryModelMappings
	if err := e.Orm.WithContext(ctx).Where("category_code IN ?", codes).Find(&rows).Error; err != nil {
		return nil, err
	}
	stored := make(map[string]string, len(rows))
	for _, row := range rows {
		stored[row.CategoryCode] = row.Mappings
	}
	out := make([]dto.CategoryModelMappingsView, 0, len(codes))
	for _, code := range codes {
		view, err := categoryMappingView(code, stored[code])
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func (e *CategoryModelMappings) Save(ctx context.Context, categoryCode string, req dto.CategoryModelMappingsSaveReq, actor int, actorName string) (dto.CategoryModelMappingsView, error) {
	categoryCode = models.CanonicalModelCategoryCode(categoryCode)
	definitions, err := modelCategoryIndex(e.Orm.WithContext(ctx))
	if err != nil {
		return dto.CategoryModelMappingsView{}, err
	}
	if _, ok := definitions[categoryCode]; !ok {
		return dto.CategoryModelMappingsView{}, ValidationError{errors.New("不支持的模型分类编码")}
	}
	if req.Mappings == nil {
		return dto.CategoryModelMappingsView{}, ValidationError{errors.New("mappings 须为数组，清空映射请提交空数组")}
	}
	if len(req.Mappings) > maxTypeModels {
		return dto.CategoryModelMappingsView{}, ValidationError{fmt.Errorf("每类模型映射最多 %d 条", maxTypeModels)}
	}
	pairs := make(map[string]string, len(req.Mappings))
	for _, entry := range req.Mappings {
		model, upstream := strings.TrimSpace(entry.Model), strings.TrimSpace(entry.UpstreamModel)
		if err := validModelName(model); err != nil {
			return dto.CategoryModelMappingsView{}, err
		}
		if err := validUpstreamModelID(upstream); err != nil {
			return dto.CategoryModelMappingsView{}, err
		}
		if _, duplicate := pairs[model]; duplicate {
			return dto.CategoryModelMappingsView{}, ValidationError{fmt.Errorf("公开模型名称 %s 重复", model)}
		}
		pairs[model] = upstream
	}
	raw, err := json.Marshal(pairs)
	if err != nil {
		return dto.CategoryModelMappingsView{}, err
	}
	row := models.CategoryModelMappings{CategoryCode: categoryCode, Mappings: string(raw)}
	row.CreateBy, row.UpdateBy = actor, actor
	if err := e.Orm.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "category_code"}},
		DoUpdates: clause.AssignmentColumns([]string{"mappings", "update_by", "updated_at", "deleted_at"}),
	}).Create(&row).Error; err != nil {
		return dto.CategoryModelMappingsView{}, err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: actor, ActorName: actorName, Action: "category_model_mapping.save",
		Target: "category_model_mapping", TargetID: categoryCode, Success: true,
		Detail: audit.Detail{"category_code": categoryCode, "count": len(pairs)}})
	return categoryMappingView(categoryCode, row.Mappings)
}
