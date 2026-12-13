package channels

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/baseurl"
	"go-admin/app/nasub/service/newapi"
)

func TestFoundryClaudeKeyUsesOneOfficialAllowedResource(t *testing.T) {
	db := seedSubmission(t, false).db
	if err := db.AutoMigrate(&models.BaseURLAllowlist{}); err != nil {
		t.Fatal(err)
	}
	const host = "https://fixture.services.ai.azure.com"
	const valid = "fixture|example-key\n" + host + ":443/anthropic/v1/messages|another-key|2025-04-01-preview"
	ctx := context.Background()
	key, base, err := parseConfiguredAzureClaudeKey(ctx, db, valid)
	if err != nil || key != "example-key\nanother-key" || base != host+"/anthropic" {
		t.Fatalf("Foundry batch did not yield two bare keys and its shared Anthropic base URL: %v", err)
	}
	for _, invalid := range []string{
		"fixture|example-key\nother|another-key", "fixture|vck_mismatched", "fixture|example-key|",
		"fixture.openai.azure.com|example-key", "https://outside.example/anthropic|example-key",
		"http://fixture.services.ai.azure.com|example-key", host + ":9000|example-key",
		host + "/deployments/other|example-key", host + "?domain=other|example-key",
		host + "@outside.example|example-key", "https://outside.example@fixture.services.ai.azure.com|example-key",
	} {
		if _, _, err := parseConfiguredAzureClaudeKey(ctx, db, invalid); !isUploadPrecheckError(err) || !isStatus(err, 400) {
			t.Errorf("accepted invalid Foundry credential: %q", invalid)
		}
	}
	if err := db.Create(&models.BaseURLAllowlist{Code: baseurl.Azure, Patterns: []string{"another.services.ai.azure.com"}}).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := parseConfiguredAzureClaudeKey(ctx, db, valid); !isUploadPrecheckError(err) || !isStatus(err, 400) {
		t.Fatal("ignored site's Azure address rules")
	}
	if err := db.Migrator().DropTable(&models.BaseURLAllowlist{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := parseConfiguredAzureClaudeKey(ctx, db, valid); err == nil || isUploadPrecheckError(err) {
		t.Fatalf("reading unavailable address configuration should return a database error: %v", err)
	}
}

const vertexClaudeExample = `{"type":"service_account","project_id":"example-proj","private_key":"fixture-key","client_email":"example@example.invalid"}`

func TestVertexClaudeCredentialWireFormatsAndGoogleTokenEndpoint(t *testing.T) {
	pretty := strings.ReplaceAll(vertexClaudeExample, ",", ",\n")
	key, err := normalizeVertexClaudeCredentials(pretty, "single")
	if err != nil || strings.Contains(key, "\n") || !json.Valid([]byte(vertexWireKey(key, "single"))) {
		t.Fatalf("could not normalize one formatted JSON object: %v", err)
	}
	keys, err := normalizeVertexClaudeCredentials(vertexClaudeExample+"\n"+vertexClaudeExample, "multi_to_single")
	var wire []map[string]string
	if err != nil || json.Unmarshal([]byte(vertexWireKey(keys, "multi_to_single")), &wire) != nil ||
		len(wire) != 2 || wire[1]["token_uri"] != "https://oauth2.googleapis.com/token" {
		t.Fatalf("could not produce Vertex multi-key JSON array: %v", err)
	}
	for _, invalid := range []string{
		`{"project_id":"example-proj"}`,
		strings.Replace(vertexClaudeExample, "service_account", "authorized_user", 1),
		strings.TrimSuffix(vertexClaudeExample, "}") + `,"token_uri":"https://other.example/token"}`,
	} {
		if _, err := normalizeVertexClaudeCredentials(invalid, "single"); !isUploadPrecheckError(err) || !isStatus(err, 400) {
			t.Errorf("invalid Vertex credentials accepted")
		}
	}
}

func TestVertexClaudeRegionAndKeySettings(t *testing.T) {
	x, err := normalizeVertexClaudeExtra(newapi.Extra{})
	if err != nil || x.Other != `{"default":"us-east5"}` || x.Public().VertexKeyType != "json" {
		t.Fatalf("unexpected defaults: %+v %v", x, err)
	}
	regionMap := `{"claude-sonnet-4":"us-east5","default":"global"}`
	x, err = normalizeVertexClaudeExtra(newapi.Extra{Other: regionMap})
	if err != nil || x.Other != regionMap {
		t.Fatal("lost per-model Vertex regions")
	}
	for _, settings := range []string{
		`{"vertex_key_type":"api_key"}`,
		`{"vertex_key_type":"api_key","vertex_project_id":"example-project"}`,
		`{"vertex_key_type":"api_key","vertex_project_id":"123456789012"}`,
		`{"vertex_key_type":"api_key","vertex_project_id":""}`,
	} {
		x, err := normalizeVertexClaudeExtra(newapi.Extra{Settings: settings})
		if err != nil || x.Settings != settings {
			t.Fatalf("lost Vertex API key settings: %v", err)
		}
	}
	for _, invalid := range []newapi.Extra{
		{BaseURL: "https://alternate.example"}, {Settings: `{"vertex_key_type":"other"}`},
		{Settings: `{"vertex_key_type":null}`}, {Settings: `{"vertex_project_id":false}`},
		{Settings: `{"vertex_project_id":"foo/bar"}`}, {Settings: `{"vertex_project_id":"another.example:443"}`},
		{Other: `{"default":"other.example/path"}`}, {Other: `{"default":null}`},
	} {
		if _, err := normalizeVertexClaudeExtra(invalid); !isStatus(err, 400) {
			t.Errorf("invalid Vertex settings accepted")
		}
	}
}

func TestVercelClaudeAcceptsOnlyGatewayKeys(t *testing.T) {
	req := CreateRequest{Type: models.ChannelTypeVercelClaude, Mode: "multi_to_single"}
	if err := validateUploadKeyFormat(req, newapi.Extra{}, "vck_example1\ngw_example2"); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"vck_", "gw_", "vcp_personal-token", "sk-ant-example", "vck_example|some-url", "vck_example\nother-token"} {
		if err := validateUploadKeyFormat(req, newapi.Extra{}, invalid); !isUploadPrecheckError(err) || !isStatus(err, 400) {
			t.Errorf("invalid Vercel credential accepted")
		}
	}
}
