package worker

import (
	"context"
	"log"

	"gorm.io/gorm"

	"go-admin/app/nasub/service/audit"
)

// A worker event describes a business change, without inventing an HTTP
// request or attributing a scheduled job to the last signed-in user.
func recordSystemWrite(ctx context.Context, db *gorm.DB, action, target, targetID string, success bool, detail audit.Detail) {
	if err := audit.Write(ctx, db, audit.Record{
		ActorName: "system", Action: action, Target: target, TargetID: targetID,
		Success: success, Detail: detail,
	}); err != nil {
		log.Printf("audit %s %s %s: %v", action, target, targetID, err)
	}
}
