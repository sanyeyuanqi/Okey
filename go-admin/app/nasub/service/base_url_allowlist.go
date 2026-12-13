package service

import (
	"context"
	"errors"
	"strings"

	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/baseurl"
	"go-admin/app/nasub/service/dto"
)

type BaseURLAllowlist struct{ coreservice.Service }

func (s *BaseURLAllowlist) Get(ctx context.Context) (dto.BaseURLAllowlistView, error) {
	var view dto.BaseURLAllowlistView
	for _, code := range []string{baseurl.AWS, baseurl.Azure} {
		patterns, err := baseurl.Load(ctx, s.Orm, code)
		if err != nil {
			return view, err
		}
		view.Categories = append(view.Categories, dto.BaseURLCategory{Code: code, Patterns: patterns})
	}
	return view, nil
}

func (s *BaseURLAllowlist) Save(ctx context.Context, code string, req dto.BaseURLAllowlistSaveReq, actor int) (dto.BaseURLCategory, error) {
	view := dto.BaseURLCategory{Code: code, Patterns: make([]string, 0, len(req.Patterns))}
	if code != baseurl.AWS && code != baseurl.Azure {
		return view, ValidationError{errors.New("该分类不接受上传时填写的接口地址")}
	}
	if req.Patterns == nil {
		return view, ValidationError{errors.New("请提交域名规则列表")}
	}
	seen := make(map[string]bool)
	for _, item := range req.Patterns {
		p := strings.ToLower(strings.TrimSpace(item))
		if !baseurl.ValidPattern(p) {
			return view, ValidationError{errors.New("请输入有效域名，可用 * 或 {region} 匹配一个子域名")}
		}
		if !seen[p] {
			view.Patterns = append(view.Patterns, p)
			seen[p] = true
		}
	}
	row := models.BaseURLAllowlist{Code: code, Patterns: view.Patterns}
	row.CreateBy, row.UpdateBy = actor, actor
	err := s.Orm.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"patterns", "update_by", "updated_at", "deleted_at"}),
	}).Create(&row).Error
	return view, err
}
