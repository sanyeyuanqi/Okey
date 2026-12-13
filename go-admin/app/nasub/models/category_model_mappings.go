package models

import common "go-admin/common/models"

// One JSON object per category preserves case-sensitive public model names on
// every database collation. It is a default for future uploads, not a rewrite
// of existing templates, batches, channel specs or settlement identities.
type CategoryModelMappings struct {
	CategoryCode string `gorm:"primaryKey;size:64"`
	Mappings     string `gorm:"type:longtext;not null"`
	common.ControlBy
	common.ModelTime
}

func (*CategoryModelMappings) TableName() string { return "nasub_category_model_mappings" }

// Adapter-backed categories correspond to numeric New API channel types.
// Supplementary catalogue entries can be configured in advance of an adapter.
var adapterCategories = [...]struct {
	channelType int
	code        string
	name        string
}{
	{1, "openai_gpt", "OpenAI"},
	{3, "azure_gpt", "Azure OpenAI"},
	{14, "anthropic_claude", "Anthropic 官方"},
	{20, "openrouter_claude", "OpenRouter Claude"},
	{24, "google_as_gemini", "Google AI Studio"},
	{33, "aws_bedrock", "AWS Bedrock"},
	{41, "google_vt_gemini", "Vertex AI Gemini"},
}

func ModelCategoryForChannelType(channelType int) string {
	for _, category := range ConfigurableModelCategories() {
		if category.UploadSupported && category.ChannelType == channelType {
			return category.Code
		}
	}
	return ""
}

func UploadChannelTypes() []int {
	var types []int
	for _, category := range ConfigurableModelCategories() {
		if category.UploadSupported {
			types = append(types, category.ChannelType)
		}
	}
	return types
}

func ConfigurableModelCategories() []ModelCategoryDefinition {
	var out []ModelCategoryDefinition
	for _, category := range adapterCategories {
		out = append(out, ModelCategoryDefinition{Code: category.code, Name: category.name, UploadSupported: true, ChannelType: category.channelType})
	}
	return append(out, SupplementaryModelCategories()...)
}

func ConfigurableModelCategoryCodes() []string {
	var out []string
	for _, category := range ConfigurableModelCategories() {
		out = append(out, category.Code)
	}
	return out
}
