package channels

import (
	"context"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestKeyDisplaySuffix(t *testing.T) {
	for key, want := range map[string]string{
		"sk-proj-example0123456789":                  "6789",
		"abcd":                                       "",
		"resource|example0123456789|2026-12-01":      "",
		"{\"private_key\":\"example0123456789\"}":    "",
		"sk-example0123456789\nsk-example9876543210": "",
	} {
		if got := keyDisplaySuffix(key); got != want {
			t.Errorf("keyDisplaySuffix returned %q, want %q", got, want)
		}
	}
}

func TestUploadKeyFormatFollowsSelectedCategory(t *testing.T) {
	const account = `{"project_id":"fixture-project","private_key":"fixture-private-key","client_email":"fixture@example.invalid","type":"service_account"}`
	vertexAPIKey := newapi.Extra{Settings: `{"vertex_key_type":"api_key"}`}
	tests := []struct {
		name    string
		request CreateRequest
		extra   newapi.Extra
		key     string
		bad     bool
	}{
		{name: "opaque keys remain supported", request: CreateRequest{Type: typeAnthropic}, key: "fixture"},
		{name: "provider token accepted", request: CreateRequest{Type: typeOpenRouter}, key: "sk-or-fixture"},
		{name: "wrong token prefix", request: CreateRequest{Type: typeOpenAI}, key: "sk-ant-fixture", bad: true},
		{name: "multi-field credentials in plain category", request: CreateRequest{Type: typeAIStudio}, key: "region|credential|version", bad: true},
		{name: "URL in place of key", request: CreateRequest{Type: typeOpenAI}, key: "HTTPS://fixture.example", bad: true},
		{name: "legacy Bedrock mix", request: CreateRequest{Type: typeAWS, Mode: "multi_to_single"}, key: "AKIAFIXTURE|fixture-secret\nABSKfixture"},
		{name: "Bedrock explicit region", request: CreateRequest{Type: typeAWS, KeyMode: "bedrock"}, key: "ABSKfixture|us-east-1"},
		{name: "Bedrock rejects pasted STS token as region", request: CreateRequest{Type: typeAWS}, key: "AKIAFIXTURE|fixture-secret|FwoGZXIvZXhhbXBsZQ==", bad: true},
		{name: "Bedrock rejects proxy format", request: CreateRequest{Type: typeAWS, KeyMode: "bedrock"}, key: "fixture,https://fixture.example", bad: true},
		{name: "Vertex compact JSON", request: CreateRequest{Type: typeVertex}, key: account},
		{name: "Vertex formatted JSON", request: CreateRequest{Type: typeVertex}, key: strings.ReplaceAll(account, ",", ",\n  ")},
		{name: "Vertex account batch", request: CreateRequest{Type: typeVertex, Mode: "batch"}, key: account + "\n" + account},
		{name: "Vertex JSON requires credential fields", request: CreateRequest{Type: typeVertex}, key: `{"project_id":"fixture-project"}`, bad: true},
		{name: "Vertex JSON rejects an API token", request: CreateRequest{Type: typeVertex}, key: "AIzafake", bad: true},
		{name: "Vertex Google token", request: CreateRequest{Type: typeVertex}, extra: vertexAPIKey, key: "AIzafake"},
		{name: "Vertex API key rejects account JSON", request: CreateRequest{Type: typeVertex}, extra: vertexAPIKey, key: account, bad: true},
		{name: "Vertex API key batch", request: CreateRequest{Type: typeVertex, Mode: "batch"}, extra: vertexAPIKey, key: "AIzafake\nAQ.fixture"},
		{name: "Vertex API key batch rejects mixed formats", request: CreateRequest{Type: typeVertex, Mode: "multi_to_single"}, extra: vertexAPIKey, key: "AIzafake\n" + account, bad: true},
		{name: "Vertex API key batch rejects another provider", request: CreateRequest{Type: typeVertex, Mode: "batch"}, extra: vertexAPIKey, key: "AIzafake\nsk-ant-fixture", bad: true},
		{name: "Vertex single API key rejects multiple keys", request: CreateRequest{Type: typeVertex, Mode: "single"}, extra: vertexAPIKey, key: "AIzafake\nAQ.fixture", bad: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateUploadKeyFormat(tc.request, tc.extra, tc.key)
			if isUploadPrecheckError(err) != tc.bad || tc.bad && !isStatus(err, 400) || !tc.bad && err != nil {
				t.Fatalf("unexpected format result: %v", err)
			}
		})
	}
}

func TestCreateRejectsWrongKeyBeforeWritingOrPushingBatch(t *testing.T) {
	fixture := seedSubmission(t, false, models.Template{
		Name: "OpenAI fixture", ChannelType: typeOpenAI, Models: "fixture-model", GroupName: "default",
	})
	_, err := Create(context.Background(), fixture.db, 7, false, CreateRequest{Type: typeOpenAI, Mode: "batch",
		Key: "opaque-first-key\nsk-ant-deliberately-mismatched", Models: "fixture-model",
	})
	if !isUploadPrecheckError(err) || !isStatus(err, 400) || !strings.Contains(err.Error(), "第 2 行") || strings.Contains(err.Error(), "deliberately-mismatched") {
		t.Fatalf("expected a redacted format error naming only the invalid line: %v", err)
	}
	var count int64
	if err := fixture.db.Model(&models.Supply{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 || fixture.pushes() != 0 {
		t.Fatalf("invalid batch created %d local batches and %d upstream channels", count, fixture.pushes())
	}
}
