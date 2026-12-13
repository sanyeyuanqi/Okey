package channels

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestClaudeCategorySubmission(t *testing.T) {
	account := func(project string) string {
		return `{"type":"service_account","project_id":"` + project + `","private_key":"example","client_email":"test@example.invalid"}`
	}
	for _, tc := range []struct {
		code, sibling, first, second, base string
		intake, adapter                    int
	}{
		{"azure_claude", "anthropic_claude", "foundry-one|example-first", "foundry-one|example-second|2025-04-01-preview", "https://foundry-one.services.ai.azure.com/anthropic", models.ChannelTypeAzureClaude, typeAnthropic},
		{"google_vt_claude", "google_vt_gemini", account("project-one"), account("project-two"), "", models.ChannelTypeVertexClaude, typeVertex},
		{"vercel_claude", "anthropic_claude", "vck_first", "vck_second", "https://ai-gateway.vercel.sh", models.ChannelTypeVercelClaude, typeAnthropic},
	} {
		t.Run(tc.code, func(t *testing.T) {
			env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: tc.intake, Models: "public,disabled", GroupName: "default"})
			if err := env.db.AutoMigrate(&models.CategoryModels{}, &models.BaseURLAllowlist{}); err != nil {
				t.Fatal(err)
			}
			if err := env.db.Create(&models.CategoryModels{Code: tc.code, Models: "public,disabled", Disabled: "disabled"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := env.db.Create(&models.CategoryModelMappings{CategoryCode: tc.code, Mappings: `{"public":"claude-deployment"}`}).Error; err != nil {
				t.Fatal(err)
			}
			accept := func(code string) {
				t.Helper()
				categories, err := json.Marshal([]string{code})
				if err != nil {
					t.Fatal(err)
				}
				if err := env.db.Model(&models.Pool{}).Where("id = ?", 901).UpdateColumn("accepted_categories", string(categories)).Error; err != nil {
					t.Fatal(err)
				}
			}
			ctx := context.Background()
			accept(tc.code)
			for _, mode := range []string{"single", "batch"} {
				req := CreateRequest{Type: tc.intake, CategoryCode: tc.code, Mode: mode, Key: tc.first, Proxy: "http://proxy.example:8080"}
				if mode == "batch" {
					req.Key += "\n" + tc.second
					req.Models = "public"
				}
				before := env.pushes()
				result, err := Create(ctx, env.db, 7, false, req)
				if err != nil || len(result.Channels) != 1 || env.pushes() != before+1 {
					t.Fatalf("%s expected one created channel, got %+v, %v", mode, result, err)
				}
				wire := env.home.pushed[before]
				if wire.Channel.Type != tc.adapter || wire.Channel.BaseURL != tc.base || wire.Channel.Models != "public" || wire.Channel.ModelMapping != `{"public":"claude-deployment"}` || wire.Channel.Setting != composeSetting(req.Proxy, 0, 0) {
					t.Fatalf("%s wrong upstream adapter, endpoint, models, mapping or proxy", mode)
				}
				if mode == "batch" && (wire.Mode != "multi_to_single" || wire.MultiKeyMode != "random") {
					t.Fatal("batch must use one multi-key channel")
				}
				if tc.intake == models.ChannelTypeVertexClaude {
					if wire.Channel.Other != `{"default":"us-east5"}` || wire.Channel.Public().VertexKeyType != "json" {
						t.Fatal("Vertex must use Claude region and service-account credentials")
					}
					if mode == "batch" {
						var accounts []map[string]string
						if json.Unmarshal([]byte(wire.Channel.Key), &accounts) != nil || len(accounts) != 2 || accounts[1]["project_id"] != "project-two" {
							t.Fatal("invalid upstream Vertex key array")
						}
					} else {
						var credential map[string]string
						if json.Unmarshal([]byte(wire.Channel.Key), &credential) != nil || credential["project_id"] != "project-one" {
							t.Fatal("invalid upstream Vertex key object")
						}
					}
				} else {
					wantKey := req.Key
					if tc.intake == models.ChannelTypeAzureClaude {
						wantKey = "example-first"
						if mode == "batch" {
							wantKey += "\nexample-second"
						}
					}
					if wire.Channel.Key != wantKey {
						t.Fatal("wrong upstream key format")
					}
				}
				var row models.Channel
				if err := env.db.First(&row, result.Channels[0].ID).Error; err != nil {
					t.Fatal(err)
				}
				spec := ParseSpec(row.Spec)
				if spec.UploadCategory != tc.code || spec.Type != tc.intake || spec.Key != "" {
					t.Fatal("local category or key storage mismatch")
				}
				if tc.intake == models.ChannelTypeAzureClaude && spec.Extra.BaseURL != tc.base {
					t.Fatal("configuration retry would lose the Foundry endpoint")
				}
			}
			accept(tc.sibling)
			before := env.pushes()
			if _, err := Create(ctx, env.db, 7, false, CreateRequest{Type: tc.intake, Key: tc.first}); err == nil || !strings.Contains(err.Error(), "接收") || env.pushes() != before {
				t.Fatalf("accepting only the sibling adapter should block this category, got %v", err)
			}
		})
	}
}

type vertexEditAPI struct {
	*submissionAPI
	key   string
	extra newapi.Extra
	edits int
}

func (v *vertexEditAPI) SetKey(_ context.Context, _ int, key, _, _ string, extra newapi.Extra) error {
	v.key, v.extra = key, extra
	v.edits++
	return nil
}

func TestVertexClaudeAPIKeySubmissionAndRotation(t *testing.T) {
	const code = "google_vt_claude"
	const apiSettings = `{"vertex_key_type":"api_key","vertex_project_id":"example-proj"}`
	for _, mode := range []string{"single", "batch"} {
		t.Run(mode, func(t *testing.T) {
			env := seedSubmission(t, false, models.Template{Name: "vertex", ChannelType: models.ChannelTypeVertexClaude, Models: "claude"})
			env.makeSupplier(t, 1)
			if err := env.db.Create(&models.CategoryModels{Code: code, Models: "claude"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := env.db.Model(&models.Pool{}).Where("id = ?", 901).UpdateColumn("accepted_categories", `["google_vt_claude"]`).Error; err != nil {
				t.Fatal(err)
			}
			site := &vertexEditAPI{submissionAPI: env.home}
			env.sites[0].API = site
			apiKeys, accounts := "AQ.fixture-first", vertexClaudeExample
			wireMode := "single"
			if mode == "batch" {
				apiKeys += "\nAIzaFixtureSecond"
				accounts += "\n" + strings.ReplaceAll(vertexClaudeExample, "example-proj", "second-proj")
				wireMode = "multi_to_single"
			}
			ctx := t.Context()
			extra := func(settings string) json.RawMessage {
				raw, err := json.Marshal(newapi.Extra{Settings: settings})
				if err != nil {
					t.Fatal(err)
				}
				return raw
			}
			req := CreateRequest{CategoryCode: code, Type: models.ChannelTypeVertexClaude, Mode: mode, Key: apiKeys, Extra: extra(apiSettings)}
			for _, bad := range []struct{ key, settings string }{
				{accounts, apiSettings}, {apiKeys, `{"vertex_key_type":"json"}`},
				{apiKeys, `{"vertex_key_type":"api_key","vertex_project_id":"project/path"}`},
			} {
				invalid := req
				invalid.Key, invalid.Extra = bad.key, extra(bad.settings)
				if _, err := Create(ctx, env.db, 8, false, invalid); !isUploadPrecheckError(err) || env.pushes() != 0 {
					t.Fatalf("invalid upload should fail before pushing: %v", err)
				}
			}
			result, err := Create(ctx, env.db, 8, false, req)
			if err != nil || len(result.Channels) != 1 || env.pushes() != 1 {
				t.Fatalf("expected a single created channel: %v", err)
			}
			wire := site.pushed[0]
			if wire.Mode != wireMode || wire.Channel.Key != apiKeys || wire.Channel.Type != typeVertex || wire.Channel.Settings != apiSettings || wire.Channel.Other != `{"default":"us-east5"}` {
				t.Fatal("incorrect upstream Vertex mode, key or settings")
			}
			id := result.Channels[0].ID
			caller := Caller{UserID: 8, Supplier: true}
			edit := func(key string, patch json.RawMessage) error {
				_, err := (Service{}).SetKey(ctx, caller, id, key, nil, patch, RelayPolicy{}, 8, "supplier")
				return err
			}
			jsonPatch := extra(`{"vertex_key_type":"json"}`)
			for _, invalid := range []struct {
				key   string
				patch json.RawMessage
			}{
				{"", jsonPatch}, {apiKeys, jsonPatch}, {accounts, nil},
				{"sk-ant-fixture", nil}, {apiKeys, extra(`{"vertex_key_type":"api_key","vertex_project_id":"x/y"}`)},
				{apiKeys, json.RawMessage(`{"base_url":"https://alternate.example"}`)},
			} {
				if err := edit(invalid.key, invalid.patch); !isStatus(err, 400) || site.edits != 0 {
					t.Fatalf("invalid edit reached the site or was accepted: %v", err)
				}
			}
			env.sites[0].Reason = "offline"
			if err := edit(accounts, jsonPatch); !isStatus(err, 409) || site.edits != 0 {
				t.Fatalf("unreachable site must keep its existing credential format: %v", err)
			}
			env.sites[0].Reason = ""
			if err := edit("", json.RawMessage(`{"other":"global"}`)); err != nil || site.key != "" || site.extra.Settings != apiSettings {
				t.Fatalf("region-only edit lost the selected credential format: %v", err)
			}
			if err := edit(apiKeys, nil); err != nil || site.key != apiKeys || site.extra.Settings != apiSettings {
				t.Fatalf("API-key replacement failed: %v", err)
			}
			if err := edit(accounts, jsonPatch); err != nil {
				t.Fatal(err)
			}
			normalized, err := normalizeVertexClaudeCredentials(accounts, wireMode)
			if err != nil || site.key != vertexWireKey(normalized, wireMode) || site.extra.Other != `{"default":"global"}` || site.extra.Public().VertexKeyType != "json" {
				t.Fatal("JSON replacement must keep the region and use normalized service accounts")
			}
			if err := edit(apiKeys, extra(apiSettings)); err != nil || site.key != apiKeys || site.extra.Settings != apiSettings {
				t.Fatalf("API-key format change failed: %v", err)
			}
			var row models.Channel
			if err := env.db.First(&row, id).Error; err != nil {
				t.Fatal(err)
			}
			if sp := ParseSpec(row.Spec); sp.Extra.Settings != apiSettings || sp.Key != "" || strings.Contains(string(row.Spec), "fixture-first") {
				t.Fatal("channel must store settings without storing the credential")
			}
		})
	}
}
