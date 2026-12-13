package models

import "time"

// ModelPlatform is an operator-defined grouping for the model catalogue.
// It is not a pool dialect, upload adapter or deployment destination.
type ModelPlatform struct {
	ID        int     `gorm:"primaryKey"`
	Name      string  `gorm:"size:80;not null;uniqueIndex"`
	Code      *string `gorm:"size:64;default:null;uniqueIndex:uidx_nasub_model_platform_code"`
	Disabled  bool    `gorm:"not null;default:false"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (*ModelPlatform) TableName() string { return "nasub_model_platform" }

type ModelPlatformCategory struct {
	PlatformID int    `gorm:"primaryKey;autoIncrement:false"`
	Code       string `gorm:"primaryKey;size:64"`
}

func (*ModelPlatformCategory) TableName() string { return "nasub_model_platform_category" }

// ModelPlatformCatalogLock serializes writes to definitions and memberships.
type ModelPlatformCatalogLock struct {
	ID       int   `gorm:"primaryKey;autoIncrement:false"`
	Revision int64 `gorm:"not null;default:0"`
}

func (*ModelPlatformCatalogLock) TableName() string { return "nasub_model_platform_catalog_lock" }

func IsConfigurableModelCategory(code string) bool {
	code = CanonicalModelCategoryCode(code)
	switch code {
	case "openai_gpt", "azure_gpt", "anthropic_claude", "openrouter_claude", "google_as_gemini", "aws_bedrock", "google_vt_gemini":
		return true
	}
	_, ok := SupplementaryModelCategory(code)
	return ok
}
