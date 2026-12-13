package version

import (
	"testing"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestPreserveTemplateIntakeScope(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&models.ChannelGroup{}, &models.Template{}, &common.Migration{}); err != nil {
		t.Fatal(err)
	}
	for i, group := range []models.ChannelGroup{
		{Name: "active A", ChannelType: 1, Models: "a,b", Enabled: true},
		{Name: "active B", ChannelType: 1, Models: "c,b", Enabled: true},
		{Name: "paused", ChannelType: 1, Models: "d"},
		{Name: "other type", ChannelType: 3, Models: "d", Enabled: true},
		{Name: "legacy unrestricted", ChannelType: 1, Models: "", Enabled: true},
		{Name: "deleted", ChannelType: 1, Models: "d", Enabled: true},
	} {
		group.Id = i + 1
		if err := db.Create(&group).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&models.ChannelGroup{}, 6).Error; err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, ids, models string
		enabled           bool
	}{
		{"mixed groups", "1,2,3,4,6", "d,b,c,a,x", true},
		{"stale and disabled", "3,bad,4,6,789", "d", true},
		{"no binding", "", "a", true},
		{"disjoint", "1", "d", true},
		{"paused template", "1", "b,d", false},
		{"legacy wildcard", "1,5", "d,a", true},
	} {
		tpl := models.Template{Name: test.name, GroupIds: test.ids, ChannelType: 1, Models: test.models,
			PoolId: 42, GroupName: "default,vip", Enabled: test.enabled}
		if err := db.Create(&tpl).Error; err != nil {
			t.Fatal(err)
		}
	}
	apply := func() {
		t.Helper()
		if err := preserveTemplateIntakeScope(db, "1809700000000", "nasub-upload-navigation"); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name, modelsCSV, bindings string, enabled bool) {
		t.Helper()
		var row models.Template
		if err := db.First(&row, "name = ?", name).Error; err != nil {
			t.Fatal(err)
		}
		if row.Models != modelsCSV || row.GroupIds != bindings || row.Enabled != enabled ||
			row.PoolId != 42 || row.GroupName != "default,vip" {
			t.Errorf("%s: unexpected intake or routing: %+v", name, row)
		}
	}
	apply()
	check("mixed groups", "b,c,a", "1,2,3,4,6", true)
	check("stale and disabled", "d", "3,bad,4,6,789", false)
	check("no binding", "a", "", false)
	check("disjoint", "d", "1", false)
	check("paused template", "b", "1", false)
	check("legacy wildcard", "d,a", "1,5", true)

	newTemplate := models.Template{Name: "new instance intake", ChannelType: 1, Models: "new-model",
		PoolId: 42, GroupName: "default,vip", Enabled: true}
	if err := db.Create(&newTemplate).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&models.Template{}).Where("name = ?", "no binding").Update("enabled", true).Error; err != nil {
		t.Fatal(err)
	}
	apply()
	check("new instance intake", "new-model", "", true)
	check("no binding", "a", "", true)
}
