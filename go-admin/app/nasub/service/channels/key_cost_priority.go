package channels

import (
	"context"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// A lower cost earns a larger New API priority. DENSE_RANK assigns the
// same rank to equal costs independently of their supplier/channel counts.
func supplierCostPriority(ctx context.Context, db *gorm.DB, ownerID int) (*int64, error) {
	if ownerID <= 0 {
		return nil, nil
	}
	query := db.WithContext(ctx)
	ownerSupplier := query.Table("nasub_portal_profile profile").
		Joins("JOIN sys_user account ON account.user_id = profile.user_id AND account.deleted_at = 0 AND account.status = '2'").
		Where("profile.user_id = ?", ownerID).
		Where(`profile.level <> ? OR EXISTS (
			SELECT 1 FROM nasub_portal_profile parent
			WHERE parent.user_id = account.create_by AND parent.level = ?
		)`, models.LevelSub, models.LevelMaster).
		Select("CASE WHEN profile.level = ? THEN account.create_by ELSE profile.user_id END", models.LevelSub)
	activePrices := query.Table("nasub_portal_profile supplier").
		Joins("JOIN sys_user account ON account.user_id = supplier.user_id AND account.deleted_at = 0 AND account.status = '2'").
		Where("supplier.level <> ? AND supplier.cost_price > 0 AND supplier.cost_price <= ?", models.LevelSub, 1e9).
		Where(`(EXISTS (
			SELECT 1 FROM nasub_channel c
			WHERE c.owner_user_id = supplier.user_id AND c.deleted_at = 0 AND c.want_status = 1
		) OR (supplier.level = ? AND EXISTS (
			SELECT 1 FROM sys_user sub
			JOIN nasub_portal_profile profile ON profile.user_id = sub.user_id AND profile.level = ?
			JOIN nasub_channel c ON c.owner_user_id = sub.user_id AND c.deleted_at = 0 AND c.want_status = 1
			WHERE sub.create_by = supplier.user_id AND sub.deleted_at = 0 AND sub.status = '2'
		)))`, models.LevelMaster, models.LevelSub).
		Select("supplier.user_id, DENSE_RANK() OVER (ORDER BY supplier.cost_price DESC) AS cost_rank")
	var row struct{ CostRank *int64 }
	err := query.Table("(?) ranked", activePrices).Select("cost_rank").
		Where("ranked.user_id = (?)", ownerSupplier).Scan(&row).Error
	return row.CostRank, err
}
