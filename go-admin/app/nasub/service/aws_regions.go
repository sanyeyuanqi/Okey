package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/awsregionconfig"
	"go-admin/app/nasub/service/dto"
)

type AWSRegions struct{ coreservice.Service }

var awsRegionPattern = regexp.MustCompile(`^[a-z]{2}(-[a-z0-9]+)+-[0-9]+$`)

func awsRegionBucketCode(region string) string {
	prefix, _, _ := strings.Cut(region, "-")
	switch prefix {
	case "us", "ca", "mx":
		return "us"
	case "eu":
		return "eu"
	default:
		return "global"
	}
}

func defaultAWSRegionBuckets() []dto.AWSRegionBucket {
	return awsregionconfig.Defaults()
}

func (s *AWSRegions) Get(ctx context.Context) (dto.AWSRegionSettings, error) {
	buckets, err := awsregionconfig.Load(ctx, s.Orm)
	return dto.AWSRegionSettings{Buckets: buckets}, err
}

func normalizeAWSRegionBuckets(req dto.AWSRegionSettingsSaveReq) ([]dto.AWSRegionBucket, error) {
	buckets := defaultAWSRegionBuckets()
	if len(req.Buckets) != len(buckets) {
		return nil, ValidationError{errors.New("请同时提交北美、欧洲和亚太及其他三个分组")}
	}
	byCode := make(map[string]dto.AWSRegionBucketInput, len(buckets))
	for _, input := range req.Buckets {
		byCode[input.Code] = input
	}
	seen := make(map[string]bool)
	for i, bucket := range buckets {
		input, ok := byCode[bucket.Code]
		if !ok || input.Enabled == nil || input.Regions == nil {
			return nil, ValidationError{fmt.Errorf("请提供 %s 分组的启停状态及区域列表", bucket.Code)}
		}
		if *input.Enabled && len(input.Regions) == 0 {
			return nil, ValidationError{fmt.Errorf("启用的 %s 分组至少需要一个区域", bucket.Code)}
		}
		if len(input.Regions) > 100 {
			return nil, ValidationError{errors.New("每个分组最多可设置 100 个区域")}
		}
		regions := make([]string, 0, len(input.Regions))
		for _, raw := range input.Regions {
			region := strings.TrimSpace(raw)
			if len(region) > 63 || !awsRegionPattern.MatchString(region) {
				return nil, ValidationError{fmt.Errorf("%s 分组的区域代码格式有误，例如 us-east-1", bucket.Code)}
			}
			if seen[region] {
				return nil, ValidationError{fmt.Errorf("区域 %s 重复", region)}
			}
			if group := awsRegionBucketCode(region); group != bucket.Code {
				return nil, ValidationError{fmt.Errorf("请将区域 %s 放入 %s 分组", region, group)}
			}
			seen[region] = true
			regions = append(regions, region)
		}
		buckets[i] = dto.AWSRegionBucket{Code: bucket.Code, Enabled: *input.Enabled, Regions: regions}
	}
	return buckets, nil
}

func (s *AWSRegions) Save(ctx context.Context, req dto.AWSRegionSettingsSaveReq, actor int) (dto.AWSRegionSettings, error) {
	buckets, err := normalizeAWSRegionBuckets(req)
	if err != nil {
		return dto.AWSRegionSettings{}, err
	}
	rows := make([]models.AWSRegionBucket, 0, len(buckets))
	for _, bucket := range buckets {
		row := models.AWSRegionBucket{Code: bucket.Code, Enabled: bucket.Enabled, Regions: bucket.Regions}
		row.CreateBy, row.UpdateBy = actor, actor
		rows = append(rows, row)
	}
	// A single ordered upsert publishes all three buckets as one configuration.
	if err := s.Orm.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"enabled", "regions", "update_by", "updated_at", "deleted_at"}),
	}).Create(&rows).Error; err != nil {
		return dto.AWSRegionSettings{}, err
	}
	return dto.AWSRegionSettings{Buckets: buckets}, nil
}
