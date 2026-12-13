package service

import (
	"context"
	"errors"
	"fmt"

	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

type AWSModelRedirects struct{ coreservice.Service }

// Store and publish buckets in the same order as the region settings, even
// when the client sends them in a different order.
func awsRedirectSettings(byBucket map[string]map[string]string) dto.AWSModelRedirectSettings {
	settings := dto.AWSModelRedirectSettings{}
	for _, bucket := range defaultAWSRegionBuckets() {
		mappings := byBucket[bucket.Code]
		if mappings == nil {
			mappings = map[string]string{}
		}
		settings.Buckets = append(settings.Buckets, dto.AWSBucketRedirect{Code: bucket.Code, Mappings: mappings})
	}
	return settings
}

func (s *AWSModelRedirects) Get(ctx context.Context) (dto.AWSModelRedirectSettings, error) {
	var rows []models.AWSModelRedirect
	if err := s.Orm.WithContext(ctx).Find(&rows).Error; err != nil {
		return dto.AWSModelRedirectSettings{}, err
	}
	byBucket := make(map[string]map[string]string, len(rows))
	for _, row := range rows {
		byBucket[row.Code] = row.Mappings
	}
	return awsRedirectSettings(byBucket), nil
}

func (s *AWSModelRedirects) Save(ctx context.Context, req dto.AWSModelRedirectSettings, actor int) (dto.AWSModelRedirectSettings, error) {
	byBucket := make(map[string]map[string]string, len(req.Buckets))
	for _, bucket := range req.Buckets {
		if bucket.Mappings == nil {
			return dto.AWSModelRedirectSettings{}, ValidationError{errors.New("请提供模型重定向 JSON 对象，清空请提交 {}")}
		}
		if _, exists := byBucket[bucket.Code]; exists {
			return dto.AWSModelRedirectSettings{}, ValidationError{errors.New("不能重复提交同一区域分组")}
		}
		if len(bucket.Mappings) > maxTypeModels {
			return dto.AWSModelRedirectSettings{}, ValidationError{fmt.Errorf("每组模型映射最多 %d 条", maxTypeModels)}
		}
		for model, target := range bucket.Mappings {
			if err := validModelName(model); err != nil {
				return dto.AWSModelRedirectSettings{}, err
			}
			if err := validUpstreamModelID(target); err != nil {
				return dto.AWSModelRedirectSettings{}, err
			}
		}
		byBucket[bucket.Code] = bucket.Mappings
	}

	ordered := awsRedirectSettings(byBucket)
	if len(byBucket) != len(ordered.Buckets) {
		return dto.AWSModelRedirectSettings{}, ValidationError{errors.New("请同时提交北美、欧洲和亚太及其他三个分组")}
	}
	rows := make([]models.AWSModelRedirect, 0, len(ordered.Buckets))
	for _, bucket := range ordered.Buckets {
		if _, ok := byBucket[bucket.Code]; !ok {
			return dto.AWSModelRedirectSettings{}, ValidationError{fmt.Errorf("缺少 %s 分组", bucket.Code)}
		}
		row := models.AWSModelRedirect{Code: bucket.Code, Mappings: bucket.Mappings}
		row.CreateBy, row.UpdateBy = actor, actor
		rows = append(rows, row)
	}
	err := s.Orm.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"mappings", "update_by", "updated_at", "deleted_at"}),
	}).Create(&rows).Error
	if err != nil {
		return dto.AWSModelRedirectSettings{}, err
	}
	return ordered, nil
}
