package version

import (
	"testing"

	admin "go-admin/app/admin/models"
	nasub "go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestKeyManagementActionsMigration(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE nasub_channel (id INTEGER PRIMARY KEY, label TEXT, deleted_at BIGINT DEFAULT 0)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO nasub_channel (id, label) VALUES (1, 'existing batch')").Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := addKeyManagementActions(db, "1811600000000", "nasub-key-management"); err != nil {
			t.Fatal(err)
		}
	}
	var channel nasub.Channel
	if err := db.First(&channel, 1).Error; err != nil || channel.Label != "existing batch" ||
		channel.AdminTag != "" || channel.PriorityBoost {
		t.Fatalf("migration changed the existing channel: %+v %v", channel, err)
	}
	paths := []string{"/api/v1/nasub/channels/batch-tag", "/api/v1/nasub/channels/:id/boost", "/api/v1/nasub/channels/:id/recalculate-priority"}
	var registered, assigned int64
	if err := db.Model(&admin.SysApi{}).Where("path IN ? AND action = 'POST'", paths).Count(&registered).Error; err != nil || registered != 3 {
		t.Fatalf("registered %d channel APIs: %v", registered, err)
	}
	if err := db.Table("casbin_rule").Where("ptype = 'p' AND v1 IN ?", paths).Count(&assigned).Error; err != nil || assigned != 0 {
		t.Fatalf("automatically granted %d channel APIs: %v", assigned, err)
	}
}
