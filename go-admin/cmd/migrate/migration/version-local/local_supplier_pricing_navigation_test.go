package version_local

import (
	"reflect"
	"strings"
	"testing"

	adminmodels "go-admin/app/admin/models"
)

func TestLocalSupplierPricingMovesSupplierPageAndRegistersQuotes(t *testing.T) {
	db := seedLocalNavigationTest(t)
	supplier := adminmodels.SysMenu{MenuId: 9516, MenuName: "NaSubUsers", MenuType: "C", Paths: "/0/2/3/9516", ParentId: 3, Path: "/nasub/users"}
	if err := db.Create(&supplier).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := applyLocalSupplierPricingNavigation(db, "test-supplier-pricing", "local-navigation"); err != nil {
			t.Fatal(err)
		}
	}
	var old, quotes adminmodels.SysMenu
	if err := db.First(&old, 3).Error; err != nil || old.Visible != "1" {
		t.Fatalf("legacy accounts = %+v, err = %v", old, err)
	}
	if err := db.First(&supplier, 9516).Error; err != nil || supplier.ParentId != 9500 || supplier.Visible != "0" {
		t.Fatalf("suppliers = %+v, err = %v", supplier, err)
	}
	grants := localNavigationGrants(t, db)
	for i := 0; i < 2; i++ {
		if err := moveLocalModelQuotesToOperations(db, "test-quote-operations", "local-navigation"); err != nil {
			t.Fatal(err)
		}
	}
	if got := localNavigationGrants(t, db); !reflect.DeepEqual(got, grants) {
		t.Fatalf("moving the quote menu changed role grants: %+v", got)
	}
	if err := db.Preload("SysApi").Where("menu_name = ?", "NaSubModelQuotes").First(&quotes).Error; err != nil ||
		quotes.ParentId != 9547 || quotes.Path != "/nasub/model-quotes" ||
		!strings.HasPrefix(quotes.Paths, "/0/9547/") || len(quotes.SysApi) != 4 {
		t.Fatalf("quotes = %+v, err = %v", quotes, err)
	}
	var action adminmodels.SysMenu
	if err := db.Preload("SysApi").Where("menu_name = ?", "NaSubModelQuotesEdit").First(&action).Error; err != nil ||
		action.ParentId != quotes.MenuId || !strings.HasPrefix(action.Paths, quotes.Paths+"/") || len(action.SysApi) != 2 {
		t.Fatalf("quote action = %+v, err = %v", action, err)
	}
	for _, api := range quotes.SysApi {
		if api.Action != "GET" {
			t.Fatalf("model quote read grants write: %+v", api)
		}
	}
}
