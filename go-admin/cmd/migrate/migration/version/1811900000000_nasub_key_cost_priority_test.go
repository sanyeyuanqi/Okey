package version

import (
	"testing"

	nasub "go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestKeyCostPriorityMigrationKeepsHistoricPrioritiesUnset(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"CREATE TABLE nasub_channel (id INTEGER PRIMARY KEY, deleted_at INTEGER DEFAULT 0)",
		"INSERT INTO nasub_channel (id) VALUES (1)",
		"CREATE TABLE nasub_channel_placement (channel_id INTEGER, pool_id INTEGER, deleted_at INTEGER DEFAULT 0)",
		"INSERT INTO nasub_channel_placement (channel_id, pool_id) VALUES (1, 1)",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := addKeyCostPriority(db, "1811900000000", "nasub-key-management"); err != nil {
			t.Fatal(err)
		}
	}
	var channel nasub.Channel
	if err := db.First(&channel, 1).Error; err != nil || channel.CostPriority != nil {
		t.Fatalf("unexpected rank on existing channel: %v %v", channel.CostPriority, err)
	}
	var placement nasub.ChannelPlacement
	if err := db.Select("priority_base").Where("channel_id = ? AND pool_id = ?", 1, 1).Take(&placement).Error; err != nil || placement.PriorityBase != nil {
		t.Fatalf("unexpected stored priority on existing placement: %v %v", placement.PriorityBase, err)
	}
}
