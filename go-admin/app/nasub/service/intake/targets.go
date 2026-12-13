package intake

import (
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
)

// EnsureTargets reserves persistent local IDs in the same transaction as a
// site's explicit rule save. It performs no upstream operations. The rule and
// model catalogue are checked later, at upload time, so enabling a category
// again returns to the same ID and does not duplicate an earlier placement.
func EnsureTargets(tx *gorm.DB, poolID int64) error {
	if poolID <= 0 {
		return fmt.Errorf("invalid intake pool ID %d", poolID)
	}
	var existing []string
	if err := tx.Model(&models.Template{}).Where("pool_id = ? AND intake_key IS NOT NULL", poolID).
		Pluck("intake_key", &existing).Error; err != nil {
		return err
	}
	present := make(map[string]bool, len(existing))
	for _, k := range existing {
		present[k] = true
	}
	var missing []models.Template
	for _, channelType := range models.UploadChannelTypes() {
		key := fmt.Sprintf("%d/%d", poolID, channelType)
		if present[key] {
			continue
		}
		// The storage name has a separate unique index that also includes all
		// operator-named historical templates. The display name is derived on read.
		missing = append(missing, models.Template{IntakeKey: &key, Name: "intake-" + uuid.NewString(),
			PoolId: poolID, ChannelType: channelType, Enabled: true, GroupName: "default", Weight: 1})
	}
	if len(missing) == 0 {
		return nil
	}
	return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "intake_key"}}, DoNothing: true}).Create(&missing).Error
}
