package service

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func supplierStatusValue(value string) *string { return &value }

func TestSupplierStatusOnlyPreservesAccountIdentity(t *testing.T) {
	db := familyDB(t)
	seedFamilyUser(t, db, 200, "supplier-status", 9)
	seedFamilyProfile(t, db, 200, models.LevelMaster)
	var before adminmodels.SysUser
	if err := db.First(&before, 200).Error; err != nil {
		t.Fatal(err)
	}
	svc := Suppliers{}
	svc.Orm = db
	for _, value := range []string{"1", "2"} {
		if err := svc.UpdateSupplier(context.Background(), dto.SupplierUpdateReq{Id: 200, Status: supplierStatusValue(value)}, 9, "operator"); err != nil {
			t.Fatal(err)
		}
		var after adminmodels.SysUser
		if err := db.First(&after, 200).Error; err != nil {
			t.Fatal(err)
		}
		if after.Status != value || after.UpdateBy != 9 {
			t.Fatal("status-only update missed status or actor")
		}
		if after.Username != before.Username || after.NickName != before.NickName || after.Password != before.Password || after.RoleId != before.RoleId || after.CreateBy != before.CreateBy {
			t.Fatal("status-only update changed account identity, details or credential")
		}
	}
	var events []models.AuditLog
	if err := db.Where("action = ?", "user.supplier_status").Order("id").Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("got %d status audit events, want 2", len(events))
	}
	var detail map[string]any
	if err := json.Unmarshal(events[0].Detail, &detail); err != nil {
		t.Fatal(err)
	}
	if detail["old_status"] != "2" || detail["status"] != "1" || !events[0].Success {
		t.Fatal("status audit did not record the before/after result")
	}
}

func TestSupplierStatusRejectsInvalidTargetsAndMixedDetails(t *testing.T) {
	db := familyDB(t)
	for _, item := range []struct{ id, level int }{{1, models.LevelMaster}, {200, models.LevelMaster}, {201, models.LevelSub}, {202, 0}} {
		seedFamilyUser(t, db, item.id, fmt.Sprint("status-target-", item.id), 9)
		if item.level != 0 {
			seedFamilyProfile(t, db, item.id, item.level)
		}
	}
	svc := Suppliers{}
	svc.Orm = db
	for _, tc := range []struct {
		name  string
		req   dto.SupplierUpdateReq
		actor int
	}{
		{"invalid enum", dto.SupplierUpdateReq{Id: 200, Status: supplierStatusValue("0")}, 9},
		{"empty enum", dto.SupplierUpdateReq{Id: 200, Status: supplierStatusValue("")}, 9},
		{"root", dto.SupplierUpdateReq{Id: 1, Status: supplierStatusValue("1")}, 9},
		{"child", dto.SupplierUpdateReq{Id: 201, Status: supplierStatusValue("1")}, 9},
		{"not supplier", dto.SupplierUpdateReq{Id: 202, Status: supplierStatusValue("1")}, 9},
		{"self disable", dto.SupplierUpdateReq{Id: 200, Status: supplierStatusValue("1")}, 200},
		{"mixed nickname", dto.SupplierUpdateReq{Id: 200, Status: supplierStatusValue("1"), NickName: "changed"}, 9},
		{"mixed password", dto.SupplierUpdateReq{Id: 200, Status: supplierStatusValue("1"), Password: "changed-password"}, 9},
		{"mixed role tier", dto.SupplierUpdateReq{Id: 200, Status: supplierStatusValue("1"), Level: 2}, 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := svc.UpdateSupplier(context.Background(), tc.req, tc.actor, "operator"); err == nil {
				t.Fatal("invalid status mutation was accepted")
			}
		})
	}
	var changed int64
	if err := db.Model(&adminmodels.SysUser{}).Where("status <> ?", "2").Count(&changed).Error; err != nil || changed != 0 {
		t.Fatal("a rejected update changed an account")
	}
}
