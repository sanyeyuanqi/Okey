package channels

import (
	"context"
	"testing"

	"go-admin/app/nasub/models"
)

func TestSupplierCostPriorityUsesDenseRanksForActiveSupplierFamilies(t *testing.T) {
	db := gateDB(t)
	if err := db.AutoMigrate(&models.PortalProfile{}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"CREATE TABLE sys_user (user_id INTEGER PRIMARY KEY, create_by INTEGER, status TEXT, deleted_at INTEGER)",
		`INSERT INTO sys_user VALUES (1,0,'2',0),(2,0,'2',0),(3,0,'2',0),(4,0,'2',0),(5,4,'2',0),
			(6,0,'1',0),(7,0,'2',1),(8,0,'2',0),(9,0,'2',0),(10,0,'2',0),(11,0,'2',0)`,
		`INSERT INTO nasub_portal_profile (user_id, level, cost_price)
			VALUES (1,1,5),(2,1,3),(3,1,3),(4,2,1),(5,3,99),(6,1,98),(7,1,97),
				(8,1,96),(9,1,95),(10,1,0),(11,1,-2)`,
		`INSERT INTO nasub_channel (owner_user_id, want_status, deleted_at)
			VALUES (1,1,0),(1,1,0),(2,1,0),(3,1,0),(5,1,0),(6,1,0),(7,1,0),(8,2,0),(9,1,1),(10,1,0),(11,1,0)`,
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []struct {
		id   int
		rank int64
	}{{1, 1}, {2, 2}, {3, 2}, {4, 3}, {5, 3}, {6, 0}, {7, 0}, {8, 0}, {9, 0}, {10, 0}, {11, 0}, {12, 0}} {
		got, err := supplierCostPriority(context.Background(), db, want.id)
		if err != nil {
			t.Fatal(err)
		}
		if want.rank == 0 && got != nil || want.rank > 0 && (got == nil || *got != want.rank) {
			t.Fatalf("owner %d expected cost rank %d, got %v", want.id, want.rank, got)
		}
	}
}
