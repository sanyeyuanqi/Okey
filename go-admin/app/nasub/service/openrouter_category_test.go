package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/glebarez/sqlite"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestModelPlatformOriginalOpenRouterSharesCanonicalCategoryAcrossPlatforms(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	if !models.IsConfigurableModelCategory("openrouter") || !models.IsConfigurableModelCategory("openrouter_claude") {
		t.Fatal("the original OpenRouter type or its alias was removed from the model catalogue")
	}
	svc := ModelPlatforms{Service: coreservice.Service{Orm: db}}
	created, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "OpenRouter platform", CategoryCodes: []string{"openrouter", "openrouter_claude"}}, 7, "operator")
	if err != nil || !reflect.DeepEqual(created.CategoryCodes, []string{"openrouter_claude"}) {
		t.Fatalf("original OpenRouter platform selection failed: %+v / %v", created, err)
	}
	rows, err := svc.List(context.Background())
	if err != nil || len(rows) != 1 || !reflect.DeepEqual(rows[0].CategoryCodes, []string{"openrouter_claude"}) {
		t.Fatalf("platform GET lost the original OpenRouter category: %+v / %v", rows, err)
	}
	for _, code := range []string{"openrouter", "openrouter_claude"} {
		shared, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "Platform " + code, CategoryCodes: []string{code}}, 7, "operator")
		if err != nil || !reflect.DeepEqual(shared.CategoryCodes, []string{"openrouter_claude"}) {
			t.Fatalf("could not share the original OpenRouter category: %s / %+v / %v", code, shared, err)
		}
	}
}
