package channels

import (
	"context"
	"testing"

	"github.com/go-admin-team/go-admin-core/v2/sdk"

	"go-admin/app/nasub/models"
)

func TestSupplyStatusAuditTargetsTheBatch(t *testing.T) {
	db := syncSupplyDB(t)
	previous := sdk.Runtime.GetDbByTenant("*")
	sdk.Runtime.SetDbByTenant("*", db)
	t.Cleanup(func() { sdk.Runtime.SetDbByTenant("*", previous) })
	seedSyncSupply(t, db, 71, 1)
	caller := Caller{UserID: 42, Username: "operator", AllData: true}
	if _, err := (Service{}).SetSupplyStatus(context.Background(), caller, 71, 2, 42, caller.Username); err != nil {
		t.Fatal(err)
	}
	var rows []models.AuditLog
	if err := db.Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Action != "supply.status" || rows[0].TargetType != "supply" ||
		rows[0].TargetId != "71" || rows[0].ActorId != 42 || !rows[0].Success {
		t.Fatalf("batch events=%+v", rows)
	}
}
