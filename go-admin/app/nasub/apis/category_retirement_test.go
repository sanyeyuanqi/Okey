package apis

import (
	"net/http"
	"testing"

	"go-admin/app/nasub/models"
)

func TestRetiredModelCategoryAPIRejectsEveryRemovedPUTTarget(t *testing.T) {
	db := adminSubAPIDB(t)
	if err := db.AutoMigrate(&models.TypeModels{}, &models.CategoryModels{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"aws_new", "awsp", "aws_sts", "claude_max", "openrouter_jev", "openrouter_enterprise_gemini", "openrouter_gpt", "openrouter_gemini"} {
		if status, _ := callModelCategoryAPI(t, db, http.MethodPut, "/api/v1/nasub/type-models/"+code, map[string]any{"models": "model"}); status != 400 {
			t.Fatalf("retired API target %s did not return validation error: %d", code, status)
		}
	}
	if status, _ := callModelCategoryAPI(t, db, http.MethodPut, "/api/v1/nasub/type-models/20", map[string]any{"models": "model"}); status != 200 {
		t.Fatalf("the original numeric OpenRouter type was accidentally rejected: %d", status)
	}
}
