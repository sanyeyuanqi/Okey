package models

import "go-admin/common/models"

// CategoryModels stores the model selections keyed by catalogue code,
// including upload categories that share an upstream adapter.
type CategoryModels struct {
	Code     string `gorm:"primaryKey;size:64"`
	Models   string `gorm:"type:text"`
	Disabled string `gorm:"type:text"`
	models.ControlBy
	models.ModelTime
}

func (*CategoryModels) TableName() string { return "nasub_category_models" }

// CustomModelCategory registers a configuration-only category independently
// of its platform membership and its optional model list.
type CustomModelCategory struct {
	Code string `gorm:"primaryKey;size:64"`
	Name string `gorm:"size:80;not null"`
}

func (*CustomModelCategory) TableName() string { return "nasub_custom_model_category" }

// ModelCategoryDisplayName overrides the catalogue label without changing
// category codes, adapter identities, or individual platform memberships.
type ModelCategoryDisplayName struct {
	Code string `gorm:"primaryKey;size:64"`
	Name string `gorm:"size:80;not null"`
}

func (*ModelCategoryDisplayName) TableName() string { return "nasub_model_category_display_name" }

type ModelCategoryDefinition struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	DisplayName     string `json:"displayName,omitempty"`
	UploadSupported bool   `json:"upload_supported"`
	ChannelType     int    `json:"channel_type,omitempty"`
}

// Local routing identities keep these categories' models and site rules
// independent from other formats using the same New API adapter.
const (
	ChannelTypeAzureClaude  = 10003
	ChannelTypeVertexClaude = 10041
	ChannelTypeVercelClaude = 10014
)

// SupplementaryModelCategories is the explicitly requested configuration
// catalogue. Return a fresh slice so callers cannot mutate the registry.
func SupplementaryModelCategories() []ModelCategoryDefinition {
	return []ModelCategoryDefinition{
		{Code: "anthropic_enterprise", Name: "Anthropic 企业订阅号"},
		{Code: "azure_claude", Name: "Azure Claude", UploadSupported: true, ChannelType: ChannelTypeAzureClaude},
		{Code: "google_vt_claude", Name: "Vertex AI Claude", UploadSupported: true, ChannelType: ChannelTypeVertexClaude},
		{Code: "vercel_claude", Name: "Vercel Claude", UploadSupported: true, ChannelType: ChannelTypeVercelClaude},
	}
}

func SupplementaryModelCategory(code string) (ModelCategoryDefinition, bool) {
	code = CanonicalModelCategoryCode(code)
	for _, category := range SupplementaryModelCategories() {
		if category.Code == code {
			return category, true
		}
	}
	return ModelCategoryDefinition{}, false
}

// CanonicalModelCategoryCode normalizes configuration labels only. Numeric
// channel types, adapter keys and pricing identities deliberately stay intact.
func CanonicalModelCategoryCode(code string) string {
	switch code {
	case "openai":
		return "openai_gpt"
	case "azure":
		return "azure_gpt"
	case "anthropic":
		return "anthropic_claude"
	case "openrouter":
		return "openrouter_claude"
	case "awsb":
		return "aws_bedrock"
	case "anthropic_ent":
		return "anthropic_enterprise"
	case "ai_studio":
		return "google_as_gemini"
	case "vertexai":
		return "google_vt_gemini"
	case "vertexai_claude":
		return "google_vt_claude"
	default:
		return code
	}
}

// ModelCategoryCodeAliases includes historical codes so a membership can be
// removed before its stored code is migrated. Writes use the first code.
func ModelCategoryCodeAliases(code string) []string {
	code = CanonicalModelCategoryCode(code)
	switch code {
	case "openai_gpt":
		return []string{code, "openai"}
	case "azure_gpt":
		return []string{code, "azure"}
	case "anthropic_claude":
		return []string{code, "anthropic"}
	case "openrouter_claude":
		return []string{code, "openrouter"}
	case "aws_bedrock":
		return []string{code, "awsb"}
	case "anthropic_enterprise":
		return []string{code, "anthropic_ent"}
	case "google_as_gemini":
		return []string{code, "ai_studio"}
	case "google_vt_gemini":
		return []string{code, "vertexai"}
	case "google_vt_claude":
		return []string{code, "vertexai_claude"}
	default:
		return []string{code}
	}
}
