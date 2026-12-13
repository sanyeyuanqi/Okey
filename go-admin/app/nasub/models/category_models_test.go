package models

import "testing"

func TestCanonicalModelCategoryCodesAreConfigurationOnlyAndKeepAliases(t *testing.T) {
	for oldCode, canonical := range map[string]string{
		"openai": "openai_gpt", "azure": "azure_gpt", "anthropic": "anthropic_claude",
		"openrouter": "openrouter_claude", "awsb": "aws_bedrock", "anthropic_ent": "anthropic_enterprise",
		"ai_studio": "google_as_gemini", "vertexai": "google_vt_gemini", "vertexai_claude": "google_vt_claude",
	} {
		if CanonicalModelCategoryCode(oldCode) != canonical || CanonicalModelCategoryCode(canonical) != canonical || !IsConfigurableModelCategory(oldCode) || !IsConfigurableModelCategory(canonical) {
			t.Fatalf("configuration alias lost identity: %s => %s", oldCode, canonical)
		}
		aliases := ModelCategoryCodeAliases(canonical)
		if len(aliases) != 2 || aliases[0] != canonical || aliases[1] != oldCode {
			t.Fatalf("ownership alias set incorrect: %s %+v", canonical, aliases)
		}
	}
	for _, category := range SupplementaryModelCategories() {
		if category.Code == "anthropic_ent" || CanonicalModelCategoryCode(category.Code) != category.Code {
			t.Fatalf("GET registry exposes old code: %+v", category)
		}
	}
	if got, ok := SupplementaryModelCategory("anthropic_ent"); !ok || got.Code != "anthropic_enterprise" {
		t.Fatalf("supplementary legacy PUT alias lost: %+v %v", got, ok)
	}
	if len(AllowedChannelTypes) != 7 {
		t.Fatalf("numeric adapter scope changed: %+v", AllowedChannelTypes)
	}
	if IsConfigurableModelCategory("OPENAI") || IsConfigurableModelCategory("xai") {
		t.Fatal("unrequested categories were accepted")
	}
}
