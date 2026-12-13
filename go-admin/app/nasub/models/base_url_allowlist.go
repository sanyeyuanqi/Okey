package models

import common "go-admin/common/models"

type BaseURLAllowlist struct {
	Code     string   `gorm:"primaryKey;size:32"`
	Patterns []string `gorm:"serializer:json;type:text;not null"`
	common.ControlBy
	common.ModelTime
}

func (*BaseURLAllowlist) TableName() string { return "nasub_base_url_allowlist" }
