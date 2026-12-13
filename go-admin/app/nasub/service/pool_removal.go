package service

import (
	"context"
	"fmt"
	"net/http"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/connection"
)

// Remove forgets the local destination, including its saved credentials. Existing
// placements and bills retain their pool ID. No request is sent to delete upstream channels.
func (e *Pools) Remove(ctx context.Context, id, by int, byName string) error {
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Unscoped().Where("id = ?", id).Delete(&models.Pool{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return &connection.Error{Status: http.StatusNotFound, Msg: "站点不存在"}
		}
		if err := tx.Model(&models.Template{}).Where("pool_id = ? AND enabled = ?", id, true).
			Update("enabled", false).Error; err != nil {
			return err
		}
		return audit.Write(ctx, tx, audit.Record{ActorID: by, ActorName: byName, Action: "pool.delete",
			Target: "pool", TargetID: fmt.Sprint(id), Success: true})
	})
	if err == nil {
		runtime.Reload(context.WithoutCancel(ctx))
	}
	return err
}
