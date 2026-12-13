package channels

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/intake"
)

func TestBedrockUploadCatalogueListsEnabledRegions(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "Bedrock", ChannelType: typeAWS, Models: "public"})
	if err := env.db.AutoMigrate(&models.AWSRegionBucket{}); err != nil {
		t.Fatal(err)
	}
	regions := []string{"eu-west-3", "eu-west-1"}
	if err := env.db.Create(&[]models.AWSRegionBucket{
		{Code: "us", Enabled: false, Regions: []string{"us-east-1"}},
		{Code: "eu", Enabled: true, Regions: regions},
	}).Error; err != nil {
		t.Fatal(err)
	}
	rows, err := (Service{}).Types(context.Background(), Caller{Supplier: true})
	if err != nil || len(rows) != 1 {
		t.Fatalf("Bedrock catalogue: %v, %v", rows, err)
	}
	got, _ := rows[0]["aws_regions"].([]string)
	if !slices.Equal(got, regions) {
		t.Fatalf("got regions %v, want %v", got, regions)
	}
}

func TestClaudeIntakeUsesExactCategoryAndExistingModelConfiguration(t *testing.T) {
	env := seedSubmission(t, false)
	ctx := context.Background()
	if err := intake.EnsureTargets(env.db, 901); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind int
		code string
	}{
		{models.ChannelTypeAzureClaude, "azure_claude"},
		{models.ChannelTypeVertexClaude, "google_vt_claude"},
		{models.ChannelTypeVercelClaude, "vercel_claude"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			name := tc.code + "-model"
			if err := env.db.Create(&models.CategoryModels{Code: tc.code, Models: name + ",off", Disabled: "off"}).Error; err != nil {
				t.Fatal(err)
			}
			rule, _ := json.Marshal([]string{tc.code})
			if err := env.db.Model(&models.Pool{}).Where("id = ?", 901).UpdateColumn("accepted_categories", string(rule)).Error; err != nil {
				t.Fatal(err)
			}
			catalogue, err := (Service{}).Types(ctx, Caller{})
			if err != nil || len(catalogue) != 1 || catalogue[0]["type"] != tc.kind || catalogue[0]["models"] != name {
				t.Fatalf("managed template should only expose the selected category: %+v, %v", catalogue, err)
			}
			for _, selection := range [][]string{nil, {name}} {
				got, _, err := categoryUploadModels(ctx, env.db, tc.kind, selection, nil)
				if err != nil || !slices.Equal(got, []string{name}) {
					t.Fatalf("upload got %v, %v", got, err)
				}
			}
			if _, _, err := categoryUploadModels(ctx, env.db, tc.kind, []string{"off"}, nil); !isStatus(err, 400) {
				t.Fatalf("disabled model passed validation: %v", err)
			}
			for _, native := range []int{3, 14, 41} {
				if ok, err := newChannelAllowed(ctx, env.db, 901, native); err != nil || ok {
					t.Fatalf("category rule accepted native type %d: %v", native, err)
				}
			}
		})
	}
}

func TestPoolIntakeCategoryGateUsesEachTemplateAndRefillType(t *testing.T) {
	db := gateDB(t)
	ctx := context.Background()
	pools := []models.Pool{
		{Name: "all", BaseUrl: "https://one.example", IntakeConfigured: true, AcceptNew: true},
		{Name: "custom", BaseUrl: "https://two.example", IntakeConfigured: true, AcceptNew: true, AcceptedCategories: []string{"aws_bedrock"}},
		{Name: "none", BaseUrl: "https://three.example", IntakeConfigured: true, AcceptNew: true, AcceptedCategories: []string{}},
		{Name: "off", BaseUrl: "https://four.example", AcceptedCategories: []string{"aws_bedrock"}},
	}
	if err := db.Create(&pools).Error; err != nil {
		t.Fatal(err)
	}
	var templates []Template
	for i, pool := range pools {
		for _, typ := range []int{1, 33} {
			templates = append(templates, Template{ID: int64(i*100 + typ), PoolID: int64(pool.Id), ChannelType: typ})
		}
	}
	matched, err := templatesTakingNew(ctx, db, templates)
	if err != nil || len(matched) != 3 || matched[0].ID != 1 || matched[1].ID != 33 || matched[2].ID != 133 {
		t.Fatalf("catalog or refill candidates: %+v, %v", matched, err)
	}
	// Editing a rule after planning should still stop the outgoing write.
	if err := db.Model(&pools[1]).UpdateColumn("accepted_categories", "[]").Error; err != nil {
		t.Fatal(err)
	}
	ok, err := newChannelAllowed(ctx, db, int64(pools[1].Id), 33)
	if err != nil || ok {
		t.Fatalf("latest rule should stop the push: got %v, %v", ok, err)
	}
	var channel models.Channel
	channel.Spec = []byte(`{"type":33}`)
	if err := db.Create(&channel).Error; err != nil {
		t.Fatal(err)
	}
	pl := models.ChannelPlacement{ChannelId: channel.Id, PoolId: int64(pools[1].Id), State: "failed"}
	if err := db.Create(&pl).Error; err != nil {
		t.Fatal(err)
	}
	if err := RetryPlacement(ctx, db, channel.Id, pl.PoolId); !errors.Is(err, ErrPoolNoNew) {
		t.Fatalf("wrong retry result: %v", err)
	}
	if err := db.Model(&pools[1]).UpdateColumn("accepted_categories", `["aws_bedrock"]`).Error; err != nil {
		t.Fatal(err)
	}
	if err := RetryPlacement(ctx, db, channel.Id, pl.PoolId); err != nil {
		t.Fatal(err)
	}
}

func TestSavedSiteRulesCreateStableUploadTargetsWithoutTemplates(t *testing.T) {
	env := seedSubmission(t, false)
	if err := env.db.AutoMigrate(&models.PoolPushRuleHistory{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := env.db.Model(&models.Pool{}).Where("id IN ?", []int{901, 902}).UpdateColumn("intake_configured", false).Error; err != nil {
		t.Fatal(err)
	}
	// The second site has a historical template but has not approved intake yet.
	legacy := models.Template{Name: "legacy", PoolId: 902, Enabled: true, ChannelType: 1, Models: "active", GroupName: "default"}
	if err := env.db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "active,disabled", Disabled: "disabled"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&models.TypeModels{ChannelType: 14, Models: "anthropic-model"}).Error; err != nil {
		t.Fatal(err)
	}
	save := func(id int64, raw string) {
		t.Helper()
		m, err := connection.Merge(env.db, billingBox(), id, connection.Input{AcceptedCategories: json.RawMessage(raw)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := connection.Save(ctx, env.db, billingBox(), m, 7); err != nil {
			t.Fatal(err)
		}
	}
	catalogue := func() []map[string]any {
		t.Helper()
		rows, err := (Service{}).Types(ctx, Caller{})
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	if rows := catalogue(); len(rows) != 0 {
		t.Fatal("unconfirmed site offered uploads")
	}
	save(901, `["openai_gpt"]`)
	rows := catalogue()
	if len(rows) != 1 || rows[0]["models"] != "active" || rows[0]["pool_id"] != int64(901) {
		t.Fatalf("catalogue after save: %+v", rows)
	}
	target := rows[0]["template_id"].(int64)
	if target <= 0 {
		t.Fatal("target has no persistent ID")
	}
	req := CreateRequest{Label: "demo", Type: 1, Models: "active,disabled", Mode: "single", Key: "test-only"}
	made, err := Create(ctx, env.db, 7, false, req)
	if err != nil || len(made.Channels) != 1 || len(made.Matches) != 1 || made.Matches[0].TemplateID != target || len(env.home.pushed) != 1 || len(env.far.pushed) != 0 {
		t.Fatalf("create result: %+v, %v", made, err)
	}
	if got := env.home.pushed[0].Channel; got.Models != "active" || got.Group != "default" {
		t.Fatalf("unexpected pushed model/group: %q %q", got.Models, got.Group)
	}
	save(901, "[]")
	if _, err := Create(ctx, env.db, 7, false, req); err == nil || env.pushes() != 1 {
		t.Fatal("denied category still pushed")
	}
	save(901, `["openai_gpt"]`)
	if rows := catalogue(); len(rows) != 1 || rows[0]["template_id"] != target {
		t.Fatal("resaving the rule changed target identity")
	}
	save(902, `["openai_gpt"]`)
	rows = catalogue()
	if len(rows) != 2 {
		t.Fatalf("duplicate managed fallback for existing template: %+v", rows)
	}
	foundLegacy := false
	for _, row := range rows {
		if row["pool_id"] == int64(902) && row["template_id"] == int64(legacy.Id) {
			foundLegacy = true
		}
	}
	if !foundLegacy {
		t.Fatal("lost historical template ID")
	}
	_, err = Create(ctx, env.db, 7, false, CreateRequest{RetryOfSupply: made.SupplyID, Key: "test-only"})
	if err == nil || env.pushes() != 1 {
		t.Fatal("historical refill acquired a newly opened site or repeated an existing target")
	}
	if err := env.db.Model(&models.TypeModels{}).Where("channel_type = ?", 1).Updates(map[string]any{"models": "updated", "disabled": ""}).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range catalogue() {
		if row["pool_id"] == int64(901) && (row["models"] != "updated" || row["template_id"] != target) {
			t.Fatalf("catalogue change broke managed target: %+v", row)
		}
	}
}
