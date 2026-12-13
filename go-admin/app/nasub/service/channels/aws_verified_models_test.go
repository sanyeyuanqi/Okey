package channels

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestVerifiedAWSModelsFromSuccessfulSiblingPlacements(t *testing.T) {
	env := seedSubmission(t, false)
	if err := env.db.AutoMigrate(&models.SettleBillChannel{}, &models.RequestLog{}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{71, 72} {
		supply := models.Supply{Label: "same", Type: typeAWS, OwnerUserId: 8}
		supply.Id = id
		if err := env.db.Create(&supply).Error; err != nil {
			t.Fatal(err)
		}
	}
	add := func(owner, batch, slot int, pool int64, credential, bucket, state string, names ...string) int {
		t.Helper()
		spec, err := json.Marshal(Spec{ChannelInput: newapi.ChannelInput{Type: typeAWS}, AWSBucket: bucket,
			UploadKeySlot: slot, AWSVerifiedModels: names})
		if err != nil {
			t.Fatal(err)
		}
		row := models.Channel{SupplyId: &batch, OwnerUserId: owner, AdminId: 7, Label: "same", Spec: spec}
		if err := env.db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		pl := models.ChannelPlacement{ChannelId: row.Id, PoolId: pool, NewapiChannelId: &row.Id, State: state}
		if credential != "" {
			pl.BillingKeyHistory, err = json.Marshal([]models.BillingKeyVersion{{Slots: []string{credential}}})
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := env.db.Create(&pl).Error; err != nil {
			t.Fatal(err)
		}
		return row.Id
	}
	add(8, 71, 0, 901, "one", "us", "created", "alpha", "alpha", "bravo")
	add(8, 71, 0, 901, "one", "us", "created", "bravo", "charlie")
	add(8, 71, 0, 901, "one", "eu", "created", "delta")
	add(8, 71, 0, 901, "one", "global", "failed", "failed")
	add(8, 71, 1, 901, "one", "eu", "created", "other-slot")
	add(8, 71, 0, 901, "two", "us", "created", "other-key")
	add(8, 71, 0, 902, "one", "us", "created", "other-site")
	add(8, 72, 0, 901, "one", "us", "created", "other-supply")
	add(9, 71, 0, 901, "one", "us", "created", "other-owner")
	gone := add(8, 71, 0, 901, "one", "us", "created", "gone")
	if err := env.db.Model(&models.ChannelPlacement{}).Where("channel_id = ?", gone).Update("state_hash", 0).Error; err != nil {
		t.Fatal(err)
	}
	legacy := add(8, 71, 0, 901, "one", "eu", "created")
	noFingerprint := add(8, 71, 0, 901, "", "global", "created", "alone")
	anchor := add(8, 71, 0, 901, "one", "global", "created", "echo")
	caller := Caller{UserID: 8, Supplier: true}
	ctx := context.Background()
	svc := Service{}
	// Only the anchor is on the visible page.
	page, err := svc.ListPage(ctx, caller, ListQuery{FlatView: true, PageSize: 1})
	if err != nil || len(page.List) != 1 || page.List[0].ID != anchor {
		t.Fatalf("unexpected page: %+v, %v", page, err)
	}
	want := map[string][]string{"us": {"alpha", "bravo", "charlie"}, "eu": {"delta"}, "global": {"echo"}}
	if got := page.List[0].AWSVerifiedModelsByBucket; !reflect.DeepEqual(got, want) {
		t.Fatalf("verified buckets = %v, want %v", got, want)
	}
	for id, want := range map[int]map[string][]string{
		anchor: want, legacy: nil, noFingerprint: {"global": {"alone"}},
	} {
		it, err := svc.Get(ctx, caller, id)
		if err != nil || !reflect.DeepEqual(it.AWSVerifiedModelsByBucket, want) {
			t.Fatalf("channel %d: verified buckets = %v, want %v, err %v", id, it.AWSVerifiedModelsByBucket, want, err)
		}
	}
}
