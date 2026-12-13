package channels

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/secret"
)

// Submission fixtures install fake sites without starting the runtime.
func useTestBillingBox(t *testing.T) {
	t.Helper()
	box, err := secret.New(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	original := billingBox
	t.Cleanup(func() { billingBox = original })
	billingBox = func() *secret.Box { return box }
}

func TestBillingSlotIdentitiesAcrossRegionsAndReordering(t *testing.T) {
	useTestBillingBox(t)
	a := billingSlots("first|test-one\nsecond|test-one", "multi_to_single", "test-one")
	b := billingSlots("second|test-two\nfirst|test-two", "multi_to_single", "test-two")
	if a[0] != b[1] || a[1] != b[0] || a[0] == a[1] || strings.Contains(a[0], "first") {
		t.Fatal("credential ordering across placements mismatch")
	}
}

func TestBillingSlotRotationPreservesPreviousLogAttribution(t *testing.T) {
	useTestBillingBox(t)
	env := seedSubmission(t, false, models.Template{Name: "test model", ChannelType: 1, BaseUrl: "https://example.com", Models: "a"})
	ctx := context.Background()
	res, err := Create(ctx, env.db, 7, false, CreateRequest{Label: "batch", Type: 1, GroupID: env.group.Id, Models: "a", Mode: "single", Key: "test-old"})
	if err != nil {
		t.Fatal(err)
	}
	id := res.Channels[0].ID
	if _, err := (Service{}).SetKey(ctx, Caller{UserID: 7, AllData: true}, id, "test-new", nil, nil, RelayPolicy{}, 7, "test"); err != nil {
		t.Fatal(err)
	}
	var p models.ChannelPlacement
	if err := env.db.Where("channel_id = ?", id).First(&p).Error; err != nil {
		t.Fatal(err)
	}
	var epochs []models.BillingKeyVersion
	if err := json.Unmarshal(p.BillingKeyHistory, &epochs); err != nil || len(epochs) != 3 {
		t.Fatalf("rotation history: %d versions, %v", len(epochs), err)
	}
	if got := models.BillingKeyAt(epochs, epochs[1].From-1, nil); got != billingBox().BillingFingerprint("test-old") {
		t.Fatal("late pre-rotation log used the new credential")
	}
	if got := models.BillingKeyAt(epochs, epochs[1].From, nil); got != models.UnresolvedBillingKey {
		t.Fatal("rotation boundary should be ambiguous")
	}
	if got := models.BillingKeyAt(epochs, epochs[2].From, nil); got != billingBox().BillingFingerprint("test-new") {
		t.Fatal("post-rotation log used the old credential")
	}
}

func TestOverlappingRemoteRotationsLeaveUncertainIdentity(t *testing.T) {
	env := seedSubmission(t, false)
	p := models.ChannelPlacement{ChannelId: 1002, PoolId: 901}
	if err := env.db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// The second independent writer finishes its upstream call before the
	// first one does: their arrival order at the site cannot be determined.
	err := rotateBillingKeys(ctx, env.db, p.ChannelId, p.PoolId, []string{"first"}, func(context.Context) error {
		return rotateBillingKeys(ctx, env.db, p.ChannelId, p.PoolId, []string{"second"}, func(context.Context) error { return nil })
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.db.First(&p).Error; err != nil {
		t.Fatal(err)
	}
	var versions []models.BillingKeyVersion
	if err := json.Unmarshal(p.BillingKeyHistory, &versions); err != nil {
		t.Fatal(err)
	}
	if len(versions) == 0 || models.BillingKeyAt(versions, versions[len(versions)-1].From+100, nil) != models.UnresolvedBillingKey {
		t.Fatal("concurrent writers resolved to an unverified credential")
	}
}
