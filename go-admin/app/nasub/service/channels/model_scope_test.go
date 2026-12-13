package channels

import (
	"context"
	"slices"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestChannelModelSelectionFollowsBatchAndChannelEdits(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: 1, Models: "a,b"})
	roster := models.TypeModels{ChannelType: 1, Models: "a,b,c,off", Disabled: "off"}
	if err := env.db.Create(&roster).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	caller := Caller{UserID: 7, AllData: true}
	svc := Service{}
	submit := func(key, selection string) int {
		t.Helper()
		result, err := Create(ctx, env.db, 7, false, CreateRequest{CategoryCode: "openai_gpt",
			Type: 1, Models: selection, Mode: "single", Key: key})
		if err != nil || len(result.Channels) != 1 {
			t.Fatalf("submit %q: %+v, %v", selection, result, err)
		}
		return result.Channels[0].ID
	}
	check := func(id int, scope string, names ...string) {
		t.Helper()
		it, err := svc.Get(ctx, caller, id)
		if err != nil || it.ModelScope != scope || !slices.Equal(it.SelectedModels, names) {
			t.Fatalf("#%d scope=%q selection=%v error=%v", id, it.ModelScope, it.SelectedModels, err)
		}
	}
	implicit := submit("implicit", "")
	all := submit("explicit-all", "c, b,a,a")
	subset := submit("explicit-subset", "c,a")
	check(implicit, modelScopeAll)
	check(all, modelScopeAll)
	check(subset, modelScopeSelected, "c", "a") // Receiver deployed only a.
	if err := env.db.Model(&roster).Update("models", "a,c").Error; err != nil {
		t.Fatal(err)
	}
	check(all, modelScopeAll)
	check(subset, modelScopeSelected, "c", "a") // The upload scope was frozen.
	restricted := "a"
	if _, err := svc.SetKey(ctx, caller, all, "", &restricted, nil, RelayPolicy{}, 7, "admin"); err != nil {
		t.Fatal(err)
	}
	check(all, modelScopeSelected, "a")
}

func TestHistoricalChannelModelSelection(t *testing.T) {
	env := seedSubmission(t, false)
	if err := env.db.Create(&models.TypeModels{ChannelType: typeOpenRouter, Models: "vendor/a,vendor/b,vendor/off", Disabled: "vendor/off"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&models.CategoryModels{Code: "azure_claude", Models: "a,b"}).Error; err != nil {
		t.Fatal(err)
	}
	rows := []ListItem{
		{SupplyCfg: &SupplyCfg{Models: "b,vendor/a"}},
		{SupplyCfg: &SupplyCfg{Models: "a"}},
		{SupplyCfg: &SupplyCfg{}},
		{},
		{SupplyCfg: &SupplyCfg{}},
	}
	for i := range rows[:4] {
		rows[i].readModelSelection(Spec{}, "", typeOpenRouter)
	}
	rows[4].readModelSelection(Spec{ChannelInput: newapi.ChannelInput{Models: "b,a"}}, "a", models.ChannelTypeAzureClaude)
	resolveLegacyModelScopes(context.Background(), env.db, rows)
	if rows[0].ModelScope != modelScopeAll || rows[1].ModelScope != modelScopeSelected || !slices.Equal(rows[1].SelectedModels, []string{"a"}) ||
		rows[2].ModelScope != modelScopeAll || rows[3].ModelScope != "" || rows[4].ModelScope != modelScopeAll {
		t.Errorf("unexpected scope %q / %q %v / %q / %q / %q", rows[0].ModelScope, rows[1].ModelScope, rows[1].SelectedModels, rows[2].ModelScope, rows[3].ModelScope, rows[4].ModelScope)
	}
}
