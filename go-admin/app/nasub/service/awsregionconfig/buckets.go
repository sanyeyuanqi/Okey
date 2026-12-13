package awsregionconfig

import (
	"context"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

// AWS commercial Regions enabled by default for an account, in probe order.
// https://docs.aws.amazon.com/global-infrastructure/latest/regions/aws-regions.html
func Defaults() []dto.AWSRegionBucket {
	return []dto.AWSRegionBucket{
		{Code: "us", Enabled: true, Regions: []string{
			"us-east-1", "us-west-2", "us-east-2", "us-west-1",
			"ca-central-1",
		}},
		{Code: "eu", Regions: []string{
			"eu-west-1", "eu-west-2", "eu-west-3", "eu-central-1", "eu-north-1",
		}},
		{Code: "global", Regions: []string{
			"ap-northeast-1", "ap-northeast-2", "ap-northeast-3", "ap-south-1",
			"ap-southeast-1", "ap-southeast-2", "sa-east-1",
		}},
	}
}

func Load(ctx context.Context, db *gorm.DB) ([]dto.AWSRegionBucket, error) {
	var rows []models.AWSRegionBucket
	if err := db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, err
	}
	byCode := make(map[string]models.AWSRegionBucket, len(rows))
	for _, row := range rows {
		byCode[row.Code] = row
	}
	buckets := Defaults()
	for i, def := range buckets {
		if row, ok := byCode[def.Code]; ok {
			buckets[i] = dto.AWSRegionBucket{Code: row.Code, Enabled: row.Enabled, Regions: row.Regions}
		}
	}
	return buckets, nil
}
