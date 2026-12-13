package requestlog

import (
	"encoding/json"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestAttributeBillingKeysBySiteTimeAndExportedSlot(t *testing.T) {
	db := testDB(t)
	for pool, slots := range map[int64][]string{1: {"third", "first"}, 2: {"second", "fourth"}} {
		history, err := json.Marshal([]models.BillingKeyVersion{{From: 20, Slots: slots}})
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.ChannelPlacement{PoolId: pool, ChannelId: 1001, BillingKeyHistory: history}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, other := range []string{`{"admin_info":{"multi_key_index":1}}`, `"{\"admin_info\":{\"multi_key_index\":1}}"`} {
		idx := (newapi.LogRow{Other: json.RawMessage(other)}).MultiKeyIndex()
		if idx == nil || *idx != 1 {
			t.Fatal("missing key index")
		}
		logs := []models.RequestLog{{CreatedAt: 21, ChannelId: 1001, KeyIndex: idx}, {CreatedAt: 19, ChannelId: 1001, KeyIndex: idx}, {CreatedAt: 21, ChannelId: 1001}}
		if err := attributeBillingKeys(db, 1, logs); err != nil {
			t.Fatal(err)
		}
		if logs[0].BillingKey != "first" || logs[1].BillingKey != "" || logs[2].BillingKey != models.UnresolvedBillingKey {
			t.Fatal("incorrect credential for log")
		}
		if err := attributeBillingKeys(db, 2, logs); err != nil || logs[0].BillingKey != "fourth" {
			t.Fatalf("incorrect second site placement: %v", err)
		}
	}
}
