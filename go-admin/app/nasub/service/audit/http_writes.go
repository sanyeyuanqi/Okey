package audit

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

type writesKey struct{}

// Keep the original insert inside its business transaction. Only new,
// successfully inserted actor events for this request can be completed.
type RequestWrites struct {
	mu   sync.Mutex
	rows []*models.AuditLog
}

func TrackWrites(ctx context.Context) context.Context {
	return context.WithValue(ctx, writesKey{}, &RequestWrites{})
}

func TrackedWrites(ctx context.Context) *RequestWrites {
	writes, _ := ctx.Value(writesKey{}).(*RequestWrites)
	return writes
}

func (w *RequestWrites) add(row *models.AuditLog) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.rows = append(w.rows, row)
}

// Some APIs return an HTTP 200 envelope with a business error code.
func ResponseSucceeded(status, business int) bool {
	return status >= 200 && status < 300 && (business == 0 || business >= 200 && business < 300)
}

// Complete fills the actual response codes, which aren't available to the
// service before it returns. A rolled-back insert doesn't suppress the
// middleware's fallback event. Never match an event by time or action.
func (w *RequestWrites) Complete(parent context.Context, db *gorm.DB, status, business int) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.rows) == 0 {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	recorded := false
	for _, row := range w.rows {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(row.Detail, &fields); err != nil {
			return true, err
		}
		if fields["http_status"] != nil {
			recorded = true
			continue
		}
		if fields == nil {
			fields = make(map[string]json.RawMessage)
		}
		if status > 0 {
			fields["http_status"] = json.RawMessage(strconv.Itoa(status))
		}
		if business != 0 {
			fields["business_status"] = json.RawMessage(strconv.Itoa(business))
		}
		detail, err := json.Marshal(fields)
		if err != nil {
			return true, err
		}
		result := db.WithContext(ctx).Model(&models.AuditLog{}).
			Where("id = ? AND actor_id = ?", row.Id, row.ActorId).
			UpdateColumns(map[string]any{"detail": json.RawMessage(detail), "success": row.Success && ResponseSucceeded(status, business)})
		if result.Error != nil {
			return true, result.Error
		}
		recorded = recorded || result.RowsAffected > 0
	}
	return recorded, nil
}
