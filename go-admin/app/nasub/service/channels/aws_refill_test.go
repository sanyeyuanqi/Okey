package channels

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
)

func TestRegionalAWSKeyRotationKeepsSigningRegion(t *testing.T) {
	env, supplyID := refillBatch(t, 7)
	var row models.Channel
	if err := env.db.Where("supply_id = ?", supplyID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	spec := ParseSpec(row.Spec)
	spec.Type, spec.AWSBucket, spec.AWSRegion = typeAWS, "eu", "eu-west-1"
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.db.Model(&row).Update("spec", json.RawMessage(raw)).Error; err != nil {
		t.Fatal(err)
	}
	rotate := func(input string) error {
		_, err := (Service{}).SetKey(context.Background(), Caller{UserID: 7, AllData: true}, row.Id, input, nil, nil, RelayPolicy{}, 7, "test")
		return err
	}
	if err := rotate("fixture,https://proxy.example.org"); err == nil || len(env.home.setKeys) != 0 {
		t.Fatalf("proxy replacement should be rejected before use: %v", err)
	}
	const fixture = "AKIAEXAMPLE000000000|example-secret"
	if err := rotate(fixture); err != nil {
		t.Fatal(err)
	}
	if len(env.home.setKeys) != 1 || !strings.Contains(env.home.setKeys[0], fixture+"|eu-west-1") {
		t.Fatal("new key was not bound to the saved region")
	}
	if err := rotate("ABSKexample"); err != nil {
		t.Fatal(err)
	}
	if err := env.db.First(&row, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	if ParseSpec(row.Spec).Extra.Public().AWSKeyType != "api_key" {
		t.Fatal("changing Bedrock key format did not update the adapter settings")
	}
}

func TestCompletedAWSBucketsIncludesConvergedDeletedAndLegacy(t *testing.T) {
	env, supplyID := refillBatch(t, 7)
	ctx := context.Background()
	template := env.templateID(t, "A")
	var home models.Channel
	if err := env.db.Where("supply_id = ? AND template_id = ?", supplyID, template).First(&home).Error; err != nil {
		t.Fatal(err)
	}
	check := func(bucket string, present bool) {
		t.Helper()
		slots, _, err := completedPlacements(ctx, env.db, supplyID)
		done := slots[0]
		if err != nil {
			t.Fatal(err)
		}
		if done[template][bucket] != present || done[template]["eu"] {
			t.Fatalf("unexpected completed buckets %v", done)
		}
	}
	check("", true)
	sp := ParseSpec(home.Spec)
	sp.AWSBucket = "us"
	raw, err := json.Marshal(sp)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.db.Model(&home).Update("spec", json.RawMessage(raw)).Error; err != nil {
		t.Fatal(err)
	}
	check("us", true)
	check("", false)
	if err := env.db.Model(&home).Update("want_status", 2).Error; err != nil {
		t.Fatal(err)
	}
	check("us", false)
	if err := SoftDeleteChannel(ctx, env.db, home.Id, 7); err != nil {
		t.Fatal(err)
	}
	check("us", true)
}
