package service

import (
	"context"
	"encoding/json"
	"testing"

	"go-admin/app/nasub/models"
)

func TestLegacyWindowKeyRequiresOneKnownCredentialAcrossAllSites(t *testing.T) {
	db := familyDB(t)
	ctx := context.Background()
	supply, channels := seedBillBatch(t, db, 41, 901, 0, "single", 5, 8)
	if err := db.Model(&models.Supply{}).Where("id = ?", supply.Id).Updates(map[string]any{"mode": "single", "key_count": 1}).Error; err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		key, ok, err := legacyWindowKey(ctx, db, supply.Id, 20, 40)
		if err != nil || ok != (want != "") || key != want {
			t.Fatalf("legacyWindowKey=(%q,%t,%v), want %q", key, ok, err, want)
		}
	}
	check("slot:0")
	put := func(channel int, history []models.BillingKeyVersion) {
		t.Helper()
		raw, err := json.Marshal(history)
		if err != nil {
			t.Fatal(err)
		}
		p := models.ChannelPlacement{ChannelId: channel, PoolId: 2, BillingKeyHistory: raw}
		if err := db.Save(&p).Error; err != nil {
			t.Fatal(err)
		}
	}
	stable := []models.BillingKeyVersion{{From: 0, Slots: []string{"key-A"}}, {From: 40, Slots: []string{"key-B"}}}
	put(channels[0], stable)
	check("") // second placement has only the legacy slot identity
	put(channels[1], stable)
	check("key-A")
	put(channels[1], []models.BillingKeyVersion{{From: 0, Slots: []string{"key-A"}}, {From: 30}, {From: 31, Slots: []string{"key-A"}}})
	check("")
	put(channels[1], []models.BillingKeyVersion{{From: 0, Slots: []string{"key-A"}}, {From: 30, Slots: []string{"key-B"}}})
	check("")
	put(channels[1], []models.BillingKeyVersion{{From: 0, Slots: []string{"old", "secondary"}}, {From: 20, Slots: []string{"key-A"}}})
	check("key-A")
	if err := db.Model(&models.Supply{}).Where("id = ?", supply.Id).Update("mode", "multi_to_single").Error; err != nil {
		t.Fatal(err)
	}
	check("")
}
