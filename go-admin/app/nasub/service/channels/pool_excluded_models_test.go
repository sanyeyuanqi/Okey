package channels

import (
	"strings"
	"testing"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func setExcludedModels(t *testing.T, db *gorm.DB, poolID int, code string, excluded ...string) {
	t.Helper()
	site := models.Pool{CategoryRules: models.PoolCategoryRules{
		code: {Discount: 1, ExcludedModels: excluded},
	}}
	if err := db.Model(&models.Pool{}).Where("id = ?", poolID).Select("CategoryRules").Updates(&site).Error; err != nil {
		t.Fatal(err)
	}
}

func TestExcludedModelsPerSiteSelectionAndSnapshot(t *testing.T) {
	ctx := t.Context()
	const code = "openai_gpt"
	env := seedSubmission(t, false,
		models.Template{Name: "home", ChannelType: 1, Models: "b,a,A,off", Extra: &models.TemplateExtra{ModelMapping: `{"a":"template/a","A":"template/A"}`}},
		models.Template{Name: "far", PoolId: 902, ChannelType: 1, Models: "a,b,off"})
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "a,b,A,off", Disabled: "off"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&models.CategoryModelMappings{CategoryCode: code, Mappings: `{"a":"up/a","b":"up/b"}`}).Error; err != nil {
		t.Fatal(err)
	}
	setExcludedModels(t, env.db, 901, code, "a")
	setExcludedModels(t, env.db, 902, "anthropic_claude", "a")
	rows, err := (Service{}).Types(ctx, Caller{})
	if err != nil || len(rows) != 2 {
		t.Fatalf("upload catalogue: %+v, %v", rows, err)
	}
	for _, row := range rows {
		if row["pool_id"] == int64(901) {
			if row["models"] != "b,A" || row["model_mapping"] != `{"A":"template/A"}` {
				t.Fatalf("site-specific upload catalogue: %+v", row)
			}
		} else if row["models"] != "a,b" {
			t.Fatalf("wrong category affected: %+v", row)
		}
	}
	edit, err := (Service{}).EditingTypes(ctx, Caller{})
	if err != nil || len(edit) != 2 {
		t.Fatalf("edit catalogue: %+v, %v", edit, err)
	}
	for _, row := range edit {
		if row["pool_id"] == int64(901) && row["models"] != "b,a,A" {
			t.Fatal("new-upload exclusions affected the existing-channel editor")
		}
	}
	req := CreateRequest{Type: 1, CategoryCode: code, Mode: "batch", Key: "fixture-1\nfixture-2", RequestId: "exclude-one"}
	first, err := Create(ctx, env.db, 7, false, req)
	if err != nil || len(first.Matches) != 2 || env.pushes() != 2 {
		t.Fatalf("first upload: %+v, %v", first.Matches, err)
	}
	var homeID int
	for _, match := range first.Matches {
		ch := env.far.pushed[0].Channel
		want, mapping := "a,b", `{"a":"up/a","b":"up/b"}`
		if match.PoolID == 901 {
			homeID = match.ChannelID
			ch = env.home.pushed[0].Channel
			want, mapping = "b,A", `{"A":"template/A","b":"up/b"}`
		}
		sp := env.readSpec(t, match.ChannelID)
		if !match.OK || match.Models != want || ch.Models != want || ch.ModelMapping != mapping || sp.Models != want || sp.ModelMapping != mapping {
			t.Fatalf("incorrect model selection for site %d: receipt %q, pushed %q, mapping %s", match.PoolID, match.Models, ch.Models, ch.ModelMapping)
		}
	}
	req.RequestId, req.Models = "exact-selection", "a"
	next, err := Create(ctx, env.db, 7, false, req)
	if err != nil || len(next.Matches) != 1 || next.Matches[0].PoolID != 902 || env.pushes() != 3 {
		t.Fatalf("only the far site should match: %+v, %v", next.Matches, err)
	}
	setExcludedModels(t, env.db, 902, code, "a")
	req.RequestId = "exclude-all"
	if _, err := Create(ctx, env.db, 7, false, req); !isStatus(err, 400) || !isUploadPrecheckError(err) || !strings.Contains(err.Error(), "不推送模型") || env.pushes() != 3 {
		t.Fatalf("all targets excluded: %v, writes %d", err, env.pushes())
	}
	setExcludedModels(t, env.db, 901, code)
	if _, err := Create(ctx, env.db, 7, false, req); err != nil || env.pushes() != 4 || env.home.pushed[1].Channel.Models != "a" {
		t.Fatalf("cleared rule: %v, writes %d", err, env.pushes())
	}
	if env.readSpec(t, homeID).Models != "b,A" {
		t.Fatal("clearing an exclusion changed an existing channel")
	}
}

func TestExcludedModelsOpenRouterLegacyAliases(t *testing.T) {
	env := seedSubmission(t, false, models.Template{
		Name: "router", ChannelType: typeOpenRouter, Models: "vendor/base,vendor/other,vendor/keep",
		Extra: &models.TemplateExtra{ModelMapping: `{"vendor/base":"up/base","vendor/other":"up/other","vendor/keep":"up/keep"}`},
	})
	if err := env.db.Create(&models.TypeModels{ChannelType: typeOpenRouter, Models: "vendor/base,vendor/other,vendor/keep"}).Error; err != nil {
		t.Fatal(err)
	}
	setExcludedModels(t, env.db, 901, "openrouter_claude", "vendor/base", "other")
	req := CreateRequest{Type: typeOpenRouter, Mode: "single", Key: "sk-or-fixture", Models: "base,vendor/other,keep"}
	got, err := Create(t.Context(), env.db, 7, false, req)
	if err != nil || len(got.Matches) != 1 || env.pushes() != 1 {
		t.Fatalf("legacy upload: %+v, %v", got.Matches, err)
	}
	ch := env.home.pushed[0].Channel
	if ch.Models != "keep" || ch.ModelMapping != `{"keep":"up/keep"}` {
		t.Fatalf("legacy alias or mapping escaped: %s, %s", ch.Models, ch.ModelMapping)
	}
}

func TestExcludedModelsBeforeBedrockRouting(t *testing.T) {
	db, receiver, group := seedAws(t)
	const roster = "keep,omit"
	if err := db.Model(&models.Template{}).Where("channel_type = ?", typeAWS).Update("models", roster).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&models.TypeModels{ChannelType: typeAWS, Models: roster},
		&models.AWSRegionBucket{Code: "us", Enabled: true, Regions: []string{"us-east-1"}},
		&models.AWSModelRedirect{Code: "us", Mappings: map[string]string{"omit": "profile-x", "keep": "profile-y"}},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	setExcludedModels(t, db, 901, "aws_bedrock", "omit")
	req := CreateRequest{Type: typeAWS, GroupID: group.Id, KeyMode: "bedrock", Key: "fixture|secret|us-east-1", Models: roster}
	got, err := Create(t.Context(), db, 7, false, req)
	if err != nil || len(got.Matches) != 1 || len(receiver.pushed) != 1 {
		t.Fatalf("regional upload: %+v, %v", got.Matches, err)
	}
	if got.Matches[0].Models != "keep" || receiver.pushed[0].Models != "keep" || receiver.pushed[0].ModelMapping != `{"keep":"profile-y"}` {
		t.Fatal("excluded model survived regional mapping")
	}
}

func TestExcludedModelsRecheckedBeforeWrite(t *testing.T) {
	env := seedSubmission(t, false)
	hit := matchedHit{tpl: Template{PoolID: 901, ChannelType: 1}, ch: newapi.ChannelInput{Models: "keep,omit"}}
	setExcludedModels(t, env.db, 901, "openai_gpt", "unrelated")
	if err := hit.checkWriteAllowed(t.Context(), env.db, nil); err != nil {
		t.Fatal(err)
	}
	setExcludedModels(t, env.db, 901, "openai_gpt", "omit")
	if err := hit.checkWriteAllowed(t.Context(), env.db, nil); !isUploadPrecheckError(err) {
		t.Fatalf("newly blocked model must prevent a stale write, got %v", err)
	}
}
