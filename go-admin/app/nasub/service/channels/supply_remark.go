package channels

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"go-admin/app/nasub/service/audit"
)

// SetSupplyRemark only updates the batch metadata within the caller's scope.
func (Service) SetSupplyRemark(ctx context.Context, orm *gorm.DB, caller Caller, id int, remark string) error {
	if caller.Supplier || caller.UserID <= 0 {
		return errf(http.StatusForbidden, "无权编辑批次备注")
	}
	if id <= 0 {
		return errf(http.StatusBadRequest, "无效的批次 id")
	}
	remark = strings.TrimSpace(remark)
	if utf8.RuneCountInString(remark) > 500 {
		return errf(http.StatusBadRequest, "批次备注最多 500 个字符")
	}
	q, err := filteredSupplies(ctx, orm, caller, SuppliesQuery{SupplyID: id})
	if err != nil {
		return err
	}
	result := q.Update("remark", remark)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		// A driver can report zero changed rows when the stored value matches.
		var count int64
		if err := q.Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errf(http.StatusNotFound, "批次不存在")
		}
	}
	if err := audit.Write(ctx, orm, audit.Record{
		ActorID: int(caller.UserID), ActorName: caller.Username,
		Action: "supply.remark", Target: "supply", TargetID: itoa(id), Success: true,
		Detail: audit.Detail{"cleared": remark == ""},
	}); err != nil {
		logf("audit supply.remark: %v", err)
	}
	return nil
}
