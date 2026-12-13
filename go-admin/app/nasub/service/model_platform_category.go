package service

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/dto"
)

func validModelCategoryName(name string) error {
	if n := utf8.RuneCountInString(name); n == 0 || n > 80 || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return ValidationError{errors.New("分类名称须为 1 至 80 个字符且不能包含控制字符")}
	}
	return nil
}

func (e *ModelPlatforms) CreateCategory(ctx context.Context, id int, req dto.ModelPlatformCategoryCreateReq, by int, byName string) (dto.ModelPlatformView, error) {
	var view dto.ModelPlatformView
	name := strings.TrimSpace(req.Name)
	code := models.NormalizeModelPlatformCode(req.Code)
	if id <= 0 {
		return view, ValidationError{errors.New("平台编号无效")}
	}
	if err := validModelCategoryName(name); err != nil {
		return view, err
	}
	if !models.IsValidModelPlatformCode(code) || code[0] < 'a' || code[0] > 'z' {
		return view, ValidationError{errors.New("分类编码须为 1 至 64 个小写英文字母、数字、下划线或短横线，并以字母开头")}
	}
	if models.IsConfigurableModelCategory(code) {
		return view, ValidationError{errors.New("分类编码已由内置分类使用")}
	}
	// These removed built-ins may still have historical memberships and model
	// lists. Registering one again would give an unrelated category those rows.
	switch code {
	case "aws_new", "awsp", "aws_sts", "claude_max", "openrouter_jev", "openrouter_enterprise_gemini", "openrouter_gpt", "openrouter_gemini":
		return view, ValidationError{errors.New("该分类编码已停用，请使用其他编码")}
	}
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockModelPlatformCatalogue(tx); err != nil {
			return err
		}
		var err error
		view, err = modelPlatformView(tx, id)
		if err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&models.CustomModelCategory{}).Where("code = ?", code).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ValidationError{errors.New("分类编码已存在")}
		}
		var historical bool
		if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM nasub_model_platform_category WHERE code = ?)
			OR EXISTS(SELECT 1 FROM nasub_category_models WHERE code = ?)
			OR EXISTS(SELECT 1 FROM nasub_category_model_mappings WHERE category_code = ?)`,
			code, code, code).Scan(&historical).Error; err != nil {
			return err
		}
		if historical {
			return ValidationError{errors.New("分类编码已用于历史配置，请使用其他编码")}
		}
		if err := tx.Create(&models.CustomModelCategory{Code: code, Name: name}).Error; err != nil {
			return err
		}
		if err := tx.Create(&models.ModelPlatformCategory{PlatformID: id, Code: code}).Error; err != nil {
			return err
		}
		view.CategoryCodes = append(view.CategoryCodes, code)
		sort.Strings(view.CategoryCodes)
		return nil
	})
	if err != nil {
		return dto.ModelPlatformView{}, err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: by, ActorName: byName, Action: "model_platform.category.create",
		Target: "model_platform", TargetID: strconv.Itoa(id), Success: true, Detail: audit.Detail{"category_code": code, "category_name": name}})
	return view, nil
}

// RemoveCategory only drops this platform's link. The definition and model
// list stay available for selection on another platform.
func (e *ModelPlatforms) RemoveCategory(ctx context.Context, id int, code string, by int, byName string) (dto.ModelPlatformView, error) {
	var view dto.ModelPlatformView
	code = models.CanonicalModelCategoryCode(code)
	if id <= 0 || !models.IsValidModelPlatformCode(code) {
		return view, ValidationError{errors.New("平台编号或分类编码无效")}
	}
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockModelPlatformCatalogue(tx); err != nil {
			return err
		}
		var err error
		view, err = modelPlatformView(tx, id)
		if err != nil || !slices.Contains(view.CategoryCodes, code) {
			return err
		}
		if err := tx.Where("platform_id = ? AND code IN ?", id, models.ModelCategoryCodeAliases(code)).
			Delete(&models.ModelPlatformCategory{}).Error; err != nil {
			return err
		}
		view.CategoryCodes = slices.DeleteFunc(view.CategoryCodes, func(bound string) bool { return bound == code })
		return nil
	})
	if err != nil {
		return dto.ModelPlatformView{}, err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: by, ActorName: byName, Action: "model_platform.category.remove",
		Target: "model_platform", TargetID: strconv.Itoa(id), Success: true, Detail: audit.Detail{"category_code": code}})
	return view, nil
}
