package channels

import (
	"encoding/json"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

func uploadCounts(submitted, deduped int, matches []MatchOutcome) *models.SupplyUploadCounts {
	counts := &models.SupplyUploadCounts{Submitted: submitted, Skipped: deduped}
	for _, m := range matches {
		switch {
		case m.OK && m.NewAPIID > 0:
			counts.Added++
		case m.Msg == duplicateStored || m.Msg == duplicateInUpload:
			counts.Skipped++
		default:
			counts.Failed++
		}
	}
	return counts
}

// An older attempt can finish later than a new one. The conditional write
// also makes migration backfill and repeated receipt delivery idempotent.
func writeUploadCounts(db *gorm.DB, id int, submittedAt int64, counts *models.SupplyUploadCounts) error {
	raw, err := json.Marshal(counts)
	if err != nil {
		return err
	}
	return db.Model(&models.Supply{}).Where("id = ? AND latest_upload_at < ?", id, submittedAt).
		UpdateColumns(map[string]any{"latest_upload": string(raw), "latest_upload_at": submittedAt}).Error
}

// BackfillGroupUploadCounts preserves the receipts still present at upgrade.
// A local row ID alone is not evidence of a successful upstream creation.
func BackfillGroupUploadCounts(db *gorm.DB) error {
	var jobs []models.ChannelUploadJob
	return db.Where("status = ? AND result IS NOT NULL", jobSucceeded).
		Select("id, submitted_at, key_count, result").FindInBatches(&jobs, 200, func(tx *gorm.DB, _ int) error {
		for _, job := range jobs {
			var receipt UploadReceipt
			if err := json.Unmarshal(job.Result, &receipt); err != nil {
				return err
			}
			if receipt.SupplyID <= 0 || receipt.Replayed || len(receipt.Matches) == 0 {
				continue
			}
			if err := writeUploadCounts(tx, receipt.SupplyID, job.SubmittedAt.UnixNano(), uploadCounts(job.KeyCount, receipt.Deduped, receipt.Matches)); err != nil {
				return err
			}
		}
		return nil
	}).Error
}
