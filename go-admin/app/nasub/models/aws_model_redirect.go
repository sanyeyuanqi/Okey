package models

import common "go-admin/common/models"

type AWSModelRedirect struct {
	Code     string            `gorm:"primaryKey;size:8"`
	Mappings map[string]string `gorm:"serializer:json;type:json;not null"`
	common.ControlBy
	common.ModelTime
}

func (*AWSModelRedirect) TableName() string { return "nasub_aws_model_redirect" }
