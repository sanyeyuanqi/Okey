package version

import (
	"testing"
	"time"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestGroupReceiptMigrationOnExistingBatchTable(t *testing.T) {
	db := openGenMenuDB(t)
	if err := db.AutoMigrate(&models.ChannelUploadJob{}, &common.Migration{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE nasub_supply (id INTEGER PRIMARY KEY, deleted_at BIGINT DEFAULT 0)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO nasub_supply (id) VALUES (3),(4)").Error; err != nil {
		t.Fatal(err)
	}
	insert := func(id int64, when time.Time, receipt string) {
		t.Helper()
		if err := db.Create(&models.ChannelUploadJob{OwnerID: id, RequestID: "a", SubmittedAt: when, Status: "succeeded", KeyCount: 1, Result: []byte(receipt)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	newer := time.Now().UTC().Truncate(time.Second)
	insert(1, newer, `{"supply_id":3,"ids":[11],"matches":[{"ok":false,"msg":"rejected","channel_id":11}]}`)
	insert(2, newer.Add(-time.Hour), `{"supply_id":3,"ids":[11],"matches":[{"ok":true,"newapi_channel_id":101}]}`)
	insert(3, newer.Add(time.Minute), `{"supply_id":4,"ids":[12],"replayed":true}`)
	for range 2 {
		if err := preserveGroupUploadReceipts(db, "1811200000000", "nasub-group-upload-receipts"); err != nil {
			t.Fatal(err)
		}
	}
	var rows []models.Supply
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].LatestUpload == nil || rows[0].LatestUpload.Added != 0 || rows[0].LatestUpload.Failed != 1 || rows[1].LatestUpload != nil {
		t.Fatalf("unexpected batch receipts %+v", rows)
	}
}
