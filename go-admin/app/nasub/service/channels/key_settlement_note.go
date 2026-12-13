package channels

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"go-admin/app/nasub/models"
)

// SetKeySettlementNote stores the internal metadata for one active channel.
func (Service) SetKeySettlementNote(ctx context.Context, db *gorm.DB, c Caller, id int, text string) error {
	if err := requireKeyManagementScope(c); err != nil {
		return err
	}
	if id <= 0 {
		return errf(http.StatusBadRequest, "渠道 ID 无效")
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > 500 || strings.ContainsRune(text, 0) {
		return errf(http.StatusBadRequest, "结算备注最多 500 个字符")
	}
	// SQL error traces must not quote the text stored by this update.
	q := db.WithContext(ctx).Session(&gorm.Session{Logger: logger.Discard}).
		Model(&models.Channel{}).Where("id = ?", id)
	result := q.Updates(map[string]any{"settlement_note": text, "update_by": int(c.UserID)})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		var count int64
		if err := q.Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return errf(http.StatusNotFound, "渠道不存在")
		}
	}
	return nil
}
