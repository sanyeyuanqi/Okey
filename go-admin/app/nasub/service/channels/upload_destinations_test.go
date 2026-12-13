package channels

import (
	"context"
	"os"
	"testing"

	"go-admin/app/nasub/models"
)

// The routing suite exercises delivery against local fixtures. Pause-specific
// tests override this setting with t.Setenv.
func TestMain(m *testing.M) {
	if err := os.Setenv(NewKeyUploadsEnv, "true"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestUploadPausePrecedesDatabaseAndKeyHandling(t *testing.T) {
	t.Setenv(NewKeyUploadsEnv, "")
	ctx := context.Background()
	if ready, err := UploadsAvailable(ctx, nil); ready || err != nil {
		t.Fatal("paused upload catalog should be empty without reading site rules")
	}
	if _, err := Create(ctx, nil, 7, false, CreateRequest{RetryOfSupply: 1}); !isStatus(err, 503) {
		t.Fatalf("paused refill: %v", err)
	}
	if err := RetryPlacement(ctx, nil, 1, 2); !isStatus(err, 503) {
		t.Fatalf("paused placement retry: %v", err)
	}
}

func TestUploadDestinationsRequireExplicitSupportedReceiver(t *testing.T) {
	for _, tc := range []struct {
		name                string
		configured, enabled bool
		categories          []string
		want                bool
	}{
		{"unconfigured", false, true, nil, false},
		{"disabled", true, false, nil, false},
		{"empty", true, true, []string{}, false},
		{"configuration-only", true, true, []string{"anthropic_enterprise"}, false},
		{"azure-claude-only", true, true, []string{"azure_claude"}, true},
		{"vertex-claude-only", true, true, []string{"google_vt_claude"}, true},
		{"vercel-claude-only", true, true, []string{"vercel_claude"}, true},
		{"unknown", true, true, []string{"not-an-adapter"}, false},
		{"all-supported", true, true, nil, true},
		{"one-supported", true, true, []string{"aws_bedrock"}, true},
		{"mixed", true, true, []string{"azure_claude", "openai_gpt"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := gateDB(t)
			site := models.Pool{Name: tc.name, BaseUrl: "https://receiver.example", IntakeConfigured: tc.configured, AcceptNew: tc.enabled, AcceptedCategories: tc.categories}
			if err := db.Create(&site).Error; err != nil {
				t.Fatal(err)
			}
			got, err := UploadsAvailable(context.Background(), db)
			if err != nil || got != tc.want {
				t.Fatalf("ready=%v, want %v, error=%v", got, tc.want, err)
			}
			if err := db.Delete(&site).Error; err != nil {
				t.Fatal(err)
			}
			if got, err := UploadsAvailable(context.Background(), db); err != nil || got {
				t.Fatalf("deleted receiver enabled uploads: %v/%v", got, err)
			}
		})
	}
}

func TestUploadDestinationsReadFailureFailsClosed(t *testing.T) {
	if ready, err := UploadsAvailable(context.Background(), nil); ready || err == nil {
		t.Fatal("missing DB must fail closed")
	}
	db := gateDB(t)
	if err := db.Migrator().DropTable(&models.Pool{}); err != nil {
		t.Fatal(err)
	}
	if ready, err := UploadsAvailable(context.Background(), db); ready || err == nil {
		t.Fatal("failed policy read must fail closed")
	}
}
