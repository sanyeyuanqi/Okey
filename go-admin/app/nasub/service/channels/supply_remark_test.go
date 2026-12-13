package channels

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/go-admin-team/go-admin-core/v2/sdk"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/connection"
)

func TestSupplyRemarkIsScopedAndInternal(t *testing.T) {
	db := supplyDB(t)
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	sdk.Runtime.SetDbByTenant("*", db)
	t.Cleanup(func() { sdk.Runtime.SetDbByTenant("*", nil) })
	batch := models.Supply{OwnerUserId: 9, AdminId: 7, Label: "test", KeyCount: 2}
	if err := db.Create(&batch).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	svc := Service{}
	admin := Caller{UserID: 7, Username: "editor"}
	supplier := Caller{UserID: 9, Supplier: true, AllData: true}
	setRemark := func(caller Caller, text string, wantStatus int) {
		t.Helper()
		err := svc.SetSupplyRemark(ctx, db, caller, batch.Id, text)
		if wantStatus == http.StatusOK {
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		var clientError *connection.Error
		if !errors.As(err, &clientError) || clientError.Status != wantStatus {
			t.Fatalf("status = %v, want %d", err, wantStatus)
		}
	}
	setRemark(Caller{UserID: 8}, "out of scope", http.StatusNotFound)
	setRemark(supplier, "supplier write", http.StatusForbidden)
	setRemark(admin, strings.Repeat("字", 501), http.StatusBadRequest)
	setRemark(admin, "  仅后台可见的备注  ", http.StatusOK)
	for _, tc := range []struct {
		caller Caller
		want   string
	}{{admin, "仅后台可见的备注"}, {supplier, ""}} {
		rows, count, err := svc.ListSupplies(ctx, tc.caller, SuppliesQuery{SupplyID: batch.Id, Grouped: true})
		if err != nil || count != 1 || len(rows) != 1 || rows[0].Remark != tc.want || rows[0].KeyCount != 2 {
			t.Fatalf("rows = %+v, count = %d, err = %v", rows, count, err)
		}
	}
	setRemark(Caller{UserID: 1, AllData: true}, "", http.StatusOK)
	if err := db.First(&batch, batch.Id).Error; err != nil || batch.Remark != "" {
		t.Fatalf("cleared remark = %q, err = %v", batch.Remark, err)
	}
	var events []models.AuditLog
	if err := db.Order("id").Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || string(events[0].Detail) != `{"cleared":false}` || string(events[1].Detail) != `{"cleared":true}` {
		t.Fatalf("audit records = %+v", events)
	}
}
