package channels

import (
	"context"
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

func TestVerifiedBedrockModelsAfterEdit(t *testing.T) {
	before := Spec{AWSRegion: "us-east-1", AWSVerifiedModels: []string{"haiku", "sonnet", "nova"}}
	before.Models = "haiku,sonnet,nova"
	before.ModelMapping = `{"haiku":"us.haiku","sonnet":"us.sonnet","nova":"us.nova"}`
	after := before
	after.Models = "haiku,sonnet,added"
	after.ModelMapping = `{"added":"us.added", "sonnet":"us.new", "haiku":"us.haiku"}`
	if got := verifiedBedrockModelsAfterEdit(before, after, false); !slices.Equal(got, []string{"haiku"}) {
		t.Fatalf("retained models = %v", got)
	}
	if got := verifiedBedrockModelsAfterEdit(before, before, true); len(got) != 0 {
		t.Fatalf("rotated key retained %v", got)
	}
}

func TestLoadAWSBucketModelMappingsIsScopedToSelectedBucket(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&models.AWSModelRedirect{}); err != nil {
		t.Fatal(err)
	}
	for _, bucket := range []string{"eu", "us"} {
		row := models.AWSModelRedirect{Code: bucket, Mappings: map[string]string{"public": bucket + "-profile"}}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for bucket, target := range map[string]string{"": "", "us": "us-profile", "eu": "eu-profile", "global": ""} {
		got, err := loadAWSBucketModelMappings(context.Background(), db, bucket)
		if err != nil || got["public"] != target {
			t.Errorf("%s = %v: %v", bucket, got, err)
		}
	}
}
