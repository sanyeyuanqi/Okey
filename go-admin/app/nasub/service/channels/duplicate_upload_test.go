package channels

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-admin/app/nasub/models"
)

func setDuplicateRule(t *testing.T, env *submissionEnv, pool int, reject bool) {
	t.Helper()
	rules, err := json.Marshal(models.PoolCategoryRules{"openai_gpt": {RejectDuplicateKey: reject}})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.db.Model(&models.Pool{}).Where("id = ?", pool).UpdateColumn("category_rules", string(rules)).Error; err != nil {
		t.Fatal(err)
	}
}

func TestDuplicatePolicyUsesSiteCategoryAndCurrentKeyAcrossOwners(t *testing.T) {
	env := seedSubmission(t, false,
		models.Template{Name: "home", ChannelType: 1, Models: "a"},
		models.Template{Name: "far", PoolId: 902, ChannelType: 1, Models: "a"})
	env.makeSupplier(t, models.LevelSupplier)
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "a"}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// These keys were already present before the rule changed.
	req := CreateRequest{Type: 1, CategoryCode: "openai_gpt", Mode: "batch", Key: "token-a\ntoken-b", RequestId: "original"}
	first, err := Create(ctx, env.db, 7, false, req)
	if err != nil || len(first.Channels) != 2 {
		t.Fatalf("seed: %+v %v", first, err)
	}
	setDuplicateRule(t, env, 901, true)
	if got, err := Create(ctx, env.db, 7, false, req); err != nil || !got.Replayed || env.pushes() != 2 {
		t.Fatalf("replay: %+v %v", got, err)
	}
	req.RequestId, req.Key = "overlap", "token-c\ntoken-b"
	res, err := Create(ctx, env.db, 8, false, req)
	if err != nil || len(res.Channels) != 1 || len(env.home.pushed) != 1 || len(env.far.pushed) != 2 {
		t.Fatalf("cross-owner/site: %+v %v", res, err)
	}
	for _, match := range res.Matches {
		if match.PoolID == 901 && match.Msg != duplicateStored || match.PoolID == 902 && !match.OK {
			t.Fatalf("site receipt: %+v", res.Matches)
		}
	}
	if _, err := Create(ctx, env.db, 8, false, CreateRequest{RetryOfSupply: res.SupplyID, Key: req.Key}); !isStatus(err, 409) {
		t.Fatalf("refill must respect another batch's credential: %v", err)
	}
	setDuplicateRule(t, env, 901, false)
	if got, err := Create(ctx, env.db, 8, false, CreateRequest{RetryOfSupply: res.SupplyID, Key: req.Key}); err != nil || len(got.Channels) != 1 || len(env.home.pushed) != 2 || len(env.far.pushed) != 2 {
		t.Fatalf("refill after enabling acceptance: %+v %v", got, err)
	}

	setDuplicateRule(t, env, 901, true)
	setDuplicateRule(t, env, 902, true)
	req.RequestId, req.Mode, req.Key = "single", "single", "token-c"
	if _, err := Create(ctx, env.db, 7, false, req); !isStatus(err, 409) || strings.Contains(err.Error(), req.Key) || env.pushes() != 4 {
		t.Fatalf("single / aggregate overlap: %v", err)
	}
	req.RequestId, req.Mode, req.Key = "in-one-input", "batch", "unused-token\nunused-token"
	if _, err := Create(ctx, env.db, 7, false, req); !isStatus(err, 409) || !strings.Contains(err.Error(), duplicateInUpload) || env.pushes() != 4 {
		t.Fatalf("within aggregate: %v", err)
	}
	setDuplicateRule(t, env, 902, false)
	req.RequestId = "permits-repeated-input"
	if got, err := Create(ctx, env.db, 7, false, req); err != nil || len(got.Channels) != 1 || env.far.pushed[2].Channel.Key != req.Key {
		t.Fatalf("site accepting duplicates: %+v %v", got, err)
	}
}

func TestDuplicatePolicyConcurrentDifferentRequests(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "site", ChannelType: 1, Models: "a"})
	setDuplicateRule(t, env, 901, true)
	env.home.gate = &pushGate{quorum: 2}
	results := make(chan error, 2)
	start := make(chan struct{})
	for _, id := range []string{"first-request", "second-request"} {
		go func() {
			<-start
			_, err := Create(context.Background(), env.db, 7, false, CreateRequest{Type: 1, Mode: "single", Key: "same", RequestId: id})
			results <- err
		}()
	}
	close(start)
	success, duplicates := 0, 0
	for range 2 {
		select {
		case err := <-results:
			switch {
			case err == nil:
				success++
			case isStatus(err, 409) && strings.Contains(err.Error(), duplicateStored):
				duplicates++
			default:
				t.Fatalf("concurrent create: %v", err)
			}
		case <-time.After(8 * time.Second):
			t.Fatal("duplicate locks did not release")
		}
	}
	if success != 1 || duplicates != 1 || env.pushes() != 1 {
		t.Fatalf("success %d, duplicate %d, upstream %d", success, duplicates, env.pushes())
	}
	var reservations int64
	if err := env.db.Model(&models.ChannelUploadReservation{}).Count(&reservations).Error; err != nil || reservations != 0 {
		t.Fatalf("duplicate rejected before the upstream write left %d reservations: %v", reservations, err)
	}
}

func TestDuplicatePolicyKeyRotationAndCategoryBoundary(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "site", ChannelType: 1, Models: "a"})
	setDuplicateRule(t, env, 901, true)
	ctx := context.Background()
	req := CreateRequest{Type: 1, Key: "old", Mode: "single"}
	seed, err := Create(ctx, env.db, 7, false, req)
	if err != nil {
		t.Fatal(err)
	}
	slots := billingSlots("new", "single", "")
	if err := rotateBillingKeys(ctx, env.db, seed.Channels[0].ID, 901, slots, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	other, err := currentSiteKeys(ctx, env.db, 901, 14, 0)
	if err != nil || len(other) > 0 {
		t.Fatalf("other category: %v %v", other, err)
	}
	req.Key = "new"
	if _, err := Create(ctx, env.db, 7, false, req); !isStatus(err, 409) {
		t.Fatalf("rotated key: %v", err)
	}
	req.Key = "old"
	if _, err := Create(ctx, env.db, 7, false, req); err != nil {
		t.Fatalf("expired key: %v", err)
	}
	if err := env.db.Model(&models.ChannelPlacement{}).Where("channel_id = ?", seed.Channels[0].ID).UpdateColumn("billing_key_history", nil).Error; err != nil {
		t.Fatal(err)
	}
	req.Key = "unseen"
	if _, err := Create(ctx, env.db, 7, false, req); err != nil {
		t.Fatalf("legacy unknown row prevented new key: %v", err)
	}
}
