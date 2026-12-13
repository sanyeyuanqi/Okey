package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

type ModelPlatforms struct{ coreservice.Service }

// This must be the first database statement in every membership transaction.
// UPDATE acquires a row lock on MySQL/PostgreSQL and a writer lock on SQLite,
// before taking a snapshot of platform memberships or custom definitions.
func lockModelPlatformCatalogue(tx *gorm.DB) error {
	result := tx.Model(&models.ModelPlatformCatalogLock{}).Where("id = ?", 1).
		UpdateColumn("revision", gorm.Expr("revision + 1"))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return errors.New("平台分类目录未初始化，请完成数据库迁移")
	}
	return nil
}

func (e *ModelPlatforms) List(ctx context.Context) ([]dto.ModelPlatformView, error) {
	db := e.Orm.WithContext(ctx)
	definitions, err := modelCategoryIndex(db)
	if err != nil {
		return nil, err
	}
	return listModelPlatforms(db, definitions, 0)
}

func listModelPlatforms(db *gorm.DB, definitions map[string]models.ModelCategoryDefinition, id int) ([]dto.ModelPlatformView, error) {
	var rows []models.ModelPlatform
	query := db.Order("name, id")
	if id > 0 {
		query = query.Where("id = ?", id)
	}
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]dto.ModelPlatformView, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	ids := make([]int, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	var links []models.ModelPlatformCategory
	if err := db.Where("platform_id IN ?", ids).Order("code").Find(&links).Error; err != nil {
		return nil, err
	}
	byPlatform := make(map[int][]string, len(rows))
	seen := make(map[models.ModelPlatformCategory]bool, len(links))
	for _, link := range links {
		link.Code = models.CanonicalModelCategoryCode(link.Code)
		if _, known := definitions[link.Code]; !known {
			continue // Retired catalogue entries stay in storage, outside this UI.
		}
		if !seen[link] {
			byPlatform[link.PlatformID] = append(byPlatform[link.PlatformID], link.Code)
			seen[link] = true
		}
	}
	for _, row := range rows {
		codes := byPlatform[row.ID]
		sort.Strings(codes)
		if codes == nil {
			codes = []string{}
		}
		out = append(out, dto.ModelPlatformView{ID: row.ID, Name: row.Name, Code: modelPlatformCodeValue(row.Code), Enabled: !row.Disabled, CategoryCodes: codes})
	}
	return out, nil
}

func modelPlatformView(db *gorm.DB, id int) (dto.ModelPlatformView, error) {
	definitions, err := modelCategoryIndex(db)
	if err != nil {
		return dto.ModelPlatformView{}, err
	}
	rows, err := listModelPlatforms(db, definitions, id)
	if err != nil {
		return dto.ModelPlatformView{}, err
	}
	if len(rows) == 0 {
		return dto.ModelPlatformView{}, ValidationError{errors.New("平台不存在")}
	}
	return rows[0], nil
}

// UploadCatalogue exposes only the enabled platforms and their current category
// definitions. Submission availability is checked separately by the upload path.
func (e *ModelPlatforms) UploadCatalogue(ctx context.Context) ([]dto.UploadPlatformView, error) {
	db := e.Orm.WithContext(ctx)
	all, err := configuredModelCategories(db)
	if err != nil {
		return nil, err
	}
	definitions := indexCategoryDefinitions(all)
	platforms, err := listModelPlatforms(db, definitions, 0)
	if err != nil {
		return nil, err
	}
	typeModels := TypeModels{Service: e.Service}
	typeModels.Orm = db
	rows, err := typeModels.listModelsForDefinitions(db, all)
	if err != nil {
		return nil, err
	}
	active := make(map[string][]string, len(rows))
	for _, row := range rows {
		code := row.Code
		if code == "" {
			code = models.ModelCategoryForChannelType(row.ChannelType)
		}
		disabled := channels.ModelList(row.Disabled)
		active[code] = slices.DeleteFunc(channels.ModelList(row.Models), func(name string) bool {
			return slices.Contains(disabled, name)
		})
	}
	out := make([]dto.UploadPlatformView, 0, len(platforms))
	for _, p := range platforms {
		if !p.Enabled {
			continue
		}
		categories := make([]dto.UploadCategoryView, 0, len(p.CategoryCodes))
		for _, code := range p.CategoryCodes {
			names := active[code]
			if names == nil {
				names = []string{}
			}
			categories = append(categories, dto.UploadCategoryView{ModelCategoryDefinition: definitions[code], Models: names})
		}
		out = append(out, dto.UploadPlatformView{ID: p.ID, Name: p.Name, Code: p.Code, Categories: categories})
	}
	return out, nil
}

func (e *ModelPlatforms) Save(ctx context.Context, id int, req dto.ModelPlatformSaveReq, actor int, actorName string) (dto.ModelPlatformView, error) {
	out := dto.ModelPlatformView{CategoryCodes: []string{}}
	name := strings.TrimSpace(req.Name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 80 || strings.ContainsFunc(name, unicode.IsControl) {
		return out, ValidationError{errors.New("平台名称须为 1 至 80 个字符且不能包含控制字符")}
	}
	requestedCode := models.NormalizeModelPlatformCode(req.Code)
	if requestedCode != "" && !models.IsValidModelPlatformCode(requestedCode) {
		return out, ValidationError{errors.New("平台分类码须为 1 至 64 个小写英文字母、数字、下划线或短横线，且以字母或数字开头")}
	}
	seen := make(map[string]bool, len(req.CategoryCodes))
	codes := make([]string, 0, len(req.CategoryCodes))
	for _, code := range req.CategoryCodes {
		code = models.CanonicalModelCategoryCode(code)
		if !seen[code] {
			seen[code] = true
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockModelPlatformCatalogue(tx); err != nil {
			return err
		}
		definitions, err := modelCategoryIndex(tx)
		if err != nil {
			return err
		}
		for _, code := range codes {
			if _, ok := definitions[code]; !ok {
				return ValidationError{errors.New("包含不支持的模型分类编码")}
			}
		}
		var row models.ModelPlatform
		if id > 0 {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ValidationError{errors.New("平台不存在")}
				}
				return err
			}
		}
		var duplicates int64
		if err := tx.Model(&models.ModelPlatform{}).Where("name = ? AND id <> ?", name, id).Count(&duplicates).Error; err != nil {
			return err
		}
		if duplicates > 0 {
			return ValidationError{errors.New("平台名称已存在")}
		}
		platformCode := requestedCode
		if platformCode == "" {
			platformCode = modelPlatformCodeValue(row.Code)
		}
		if platformCode != "" {
			var used int64
			if err := tx.Model(&models.ModelPlatform{}).Where("LOWER(code) = ? AND id <> ?", platformCode, id).Count(&used).Error; err != nil {
				return err
			}
			if used > 0 {
				return ValidationError{fmt.Errorf("平台分类码 %s 已存在", platformCode)}
			}
			row.Code = &platformCode
		}
		row.Name = name
		if id == 0 {
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		} else if err := tx.Save(&row).Error; err != nil {
			return err
		}
		if platformCode == "" {
			base := models.ModelPlatformCodeBase(name, row.ID)
			for ordinal := 1; ; ordinal++ {
				candidate := models.ModelPlatformCodeCandidate(base, ordinal)
				var used int64
				if err := tx.Model(&models.ModelPlatform{}).Where("LOWER(code) = ? AND id <> ?", candidate, row.ID).Count(&used).Error; err != nil {
					return err
				}
				if used == 0 {
					platformCode = candidate
					break
				}
			}
			if err := tx.Model(&models.ModelPlatform{}).Where("id = ?", row.ID).UpdateColumn("code", platformCode).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("platform_id = ?", row.ID).Delete(&models.ModelPlatformCategory{}).Error; err != nil {
			return err
		}
		if len(codes) > 0 {
			links := make([]models.ModelPlatformCategory, len(codes))
			for i, code := range codes {
				links[i] = models.ModelPlatformCategory{PlatformID: row.ID, Code: code}
			}
			if err := tx.Create(&links).Error; err != nil {
				return err
			}
		}
		out = dto.ModelPlatformView{ID: row.ID, Name: row.Name, Code: platformCode, Enabled: !row.Disabled, CategoryCodes: codes}
		return nil
	})
	if err != nil {
		return dto.ModelPlatformView{}, err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: actor, ActorName: actorName, Action: "model_platform.save",
		Target: "model_platform", TargetID: strconv.Itoa(out.ID), Success: true,
		Detail: audit.Detail{"name": out.Name, "code": out.Code, "category_codes": out.CategoryCodes}})
	return out, nil
}

func modelPlatformCodeValue(code *string) string {
	if code == nil {
		return ""
	}
	return *code
}

// SetStatus changes only the status. The catalogue lock serializes it with
// membership changes, so a status switch never resubmits a stale full form.
func (e *ModelPlatforms) SetStatus(ctx context.Context, id int, req dto.ModelPlatformStatusReq, actor int, actorName string) (dto.ModelPlatformView, error) {
	if id <= 0 || req.Enabled == nil {
		return dto.ModelPlatformView{}, ValidationError{errors.New("平台编号及 enabled 布尔值不能为空")}
	}
	var out dto.ModelPlatformView
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockModelPlatformCatalogue(tx); err != nil {
			return err
		}
		var row models.ModelPlatform
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ValidationError{errors.New("平台不存在")}
			}
			return err
		}
		row.Disabled = !*req.Enabled
		if err := tx.Model(&row).Update("disabled", row.Disabled).Error; err != nil {
			return err
		}
		view, err := modelPlatformView(tx, id)
		out = view
		return err
	})
	if err != nil {
		return dto.ModelPlatformView{}, err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: actor, ActorName: actorName, Action: "model_platform.status",
		Target: "model_platform", TargetID: strconv.Itoa(id), Success: true,
		Detail: audit.Detail{"enabled": out.Enabled}})
	return out, nil
}

func (e *ModelPlatforms) Delete(ctx context.Context, id, actor int, actorName string) error {
	var row models.ModelPlatform
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockModelPlatformCatalogue(tx); err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ValidationError{errors.New("平台不存在")}
			}
			return err
		}
		if err := tx.Where("platform_id = ?", id).Delete(&models.ModelPlatformCategory{}).Error; err != nil {
			return err
		}
		return tx.Delete(&row).Error
	})
	if err != nil {
		return err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: actor, ActorName: actorName, Action: "model_platform.delete",
		Target: "model_platform", TargetID: strconv.Itoa(id), Success: true, Detail: audit.Detail{"name": row.Name}})
	return nil
}
