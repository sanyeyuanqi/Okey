package models

import common "go-admin/common/models"

type AWSRegionBucket struct {
	Code    string   `gorm:"primaryKey;size:8"`
	Enabled bool     `gorm:"not null"`
	Regions []string `gorm:"serializer:json;type:text;not null"`
	common.ControlBy
	common.ModelTime
}

func (*AWSRegionBucket) TableName() string { return "nasub_aws_region_bucket" }
