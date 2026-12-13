package service

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestOpenRouterDirectoryAndRedirectsRoundTrip(t *testing.T) {
	db := categoryMappingsDB(t, ":memory:")
	row := models.TypeModels{ChannelType: 20, Models: "a/id,b/id,plain,c/deprecated", Disabled: "b/id,c/deprecated"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	svc := typeModelsSvc(db)
	ctx := context.Background()
	list, err := svc.List()
	if err != nil || len(list) != 1 || list[0].Models != "id,id@b,plain,deprecated" || list[0].Disabled != "id@b,deprecated" {
		t.Fatalf("list: %+v / %v", list, err)
	}
	newValue := "id,id@b,plain,d/new,deprecated"
	view, err := svc.SaveOpenRouter(ctx, dto.TypeModelsSaveReq{Models: newValue, Disabled: "id@b,deprecated"}, 1, "test")
	if err != nil || view.Models != "id,id@b,plain,new,deprecated" || view.Disabled != list[0].Disabled {
		t.Fatalf("save: %+v / %v", view, err)
	}
	if err := db.First(&row).Error; err != nil || row.Models != "a/id,b/id,plain,d/new,c/deprecated" || row.Disabled != "b/id,c/deprecated" {
		t.Fatalf("stored identities: %+v / %v", row, err)
	}
	var redirect models.CategoryModelMappings
	if err := db.First(&redirect, "category_code = ?", "openrouter_claude").Error; err != nil {
		t.Fatal(err)
	}
	var pairs map[string]string
	if err := json.Unmarshal([]byte(redirect.Mappings), &pairs); err != nil || !reflect.DeepEqual(pairs, map[string]string{"new": "d/new"}) {
		t.Fatalf("save should only seed new IDs: %v / %v", pairs, err)
	}
}
