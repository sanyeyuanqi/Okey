package service

import (
	"context"
	"errors"
	"strings"

	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/dto"
)

type ModelCategories struct{ coreservice.Service }

func (e *ModelCategories) Update(ctx context.Context, code string, req dto.ModelCategoryUpdateReq, by int, byName string) error {
	code = models.CanonicalModelCategoryCode(code)
	name := strings.TrimSpace(req.Name)
	if err := validModelCategoryName(name); err != nil {
		return err
	}
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockModelPlatformCatalogue(tx); err != nil {
			return err
		}
		catalogue, err := modelCategoryIndex(tx)
		if err != nil {
			return err
		}
		if _, ok := catalogue[code]; !ok {
			return ValidationError{errors.New("分类不存在")}
		}
		label := models.ModelCategoryDisplayName{Code: code, Name: name}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "code"}}, DoUpdates: clause.AssignmentColumns([]string{"name"}),
		}).Create(&label).Error
	})
	if err != nil {
		return err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: by, ActorName: byName, Action: "model_category.update",
		Target: "model_category", TargetID: code, Success: true, Detail: audit.Detail{"name": name}})
	return nil
}
