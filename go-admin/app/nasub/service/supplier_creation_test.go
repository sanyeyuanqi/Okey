package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

func TestCreateSupplierStoresOptionalPricesAndInitialGroupAtomically(t *testing.T) {
	db := familyDB(t)
	seedFamilyRole(t, db, models.RoleKeyPortal)
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.SupplierGroupMember{}, &models.SupplierGroupChange{}); err != nil {
		t.Fatal(err)
	}
	group := models.SupplierGroup{Name: "新供应商归属组"}
	if err := db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	svc := &Suppliers{}
	svc.Orm = db
	ctx := context.Background()
	cost, sale := .812345, 0.0
	password := "new-supplier-secret"
	id, err := svc.CreateSupplier(ctx, dto.SupplierCreateReq{
		Username: " priced-supplier ", NickName: " 档案供应商 ", Password: password,
		CostPrice: &cost, SalePrice: &sale, SupplierGroupID: group.Id,
	}, 9, "operator")
	if err != nil {
		t.Fatal(err)
	}
	var user adminmodels.SysUser
	var profile models.PortalProfile
	var member models.SupplierGroupMember
	var change models.SupplierGroupChange
	for _, row := range []any{&user, &profile, &member} {
		if err := db.First(row, id).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Where("user_id = ?", id).First(&change).Error; err != nil {
		t.Fatal(err)
	}
	if user.Username != "priced-supplier" || user.NickName != "档案供应商" || user.CreateBy != 9 || user.Status != "2" || profile.Level != models.LevelMaster {
		t.Fatal("supplier identity, status or ownership changed")
	}
	if profile.CostPrice == nil || *profile.CostPrice != cost || profile.SalePrice == nil || *profile.SalePrice != 0 {
		t.Fatal("optional prices lost a value or collapsed explicit zero to null")
	}
	if member.GroupID != group.Id || change.GroupID != group.Id || change.StartsAt <= 0 {
		t.Fatal("initial affiliation and its effective history were not both stored")
	}
	if bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)) != nil || user.Password == password {
		t.Fatal("explicit initial credential was not hashed correctly")
	}
	var event models.AuditLog
	if err := db.Where("action = ? AND target_id = ?", "user.create_supplier", fmt.Sprint(id)).First(&event).Error; err != nil {
		t.Fatal(err)
	}
	if !event.Success || event.ActorId != 9 || strings.Contains(string(event.Detail), password) || strings.Contains(string(event.Detail), user.Password) {
		t.Fatal("supplier audit lost identity/success or exposed a credential")
	}
	var detail map[string]any
	if err := json.Unmarshal(event.Detail, &detail); err != nil || detail["supplier_group_id"] != float64(group.Id) || detail["cost_price"] != cost || detail["sale_price"] != sale {
		t.Fatalf("nonsecret creation metadata missing from audit: %v", err)
	}
	var list []dto.SupplierView
	var count int64
	if err := svc.List(ctx, channels.Caller{UserID: 9}, dto.SuppliersGetPageReq{}, &list, &count); err != nil || count != 1 || len(list) != 1 {
		t.Fatalf("list failed: %v, count=%d", err, count)
	}
	if list[0].CostPrice == nil || *list[0].CostPrice != cost || list[0].SalePrice == nil || *list[0].SalePrice != 0 {
		t.Fatal("prices were not exposed by the ordinary supplier list")
	}
	// Older requests neither need group tables nor implicitly invent prices.
	legacyID, err := svc.CreateSupplier(ctx, dto.SupplierCreateReq{Username: "legacy-supplier", NickName: "Legacy"}, 9, "operator")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.First(&models.PortalProfile{}, legacyID).Error; err != nil {
		t.Fatal(err)
	}
	var legacy models.PortalProfile
	db.First(&legacy, legacyID)
	if legacy.CostPrice != nil || legacy.SalePrice != nil {
		t.Fatal("omitted prices must stay null")
	}
	var legacyMembership int64
	db.Model(&models.SupplierGroupMember{}).Where("user_id = ?", legacyID).Count(&legacyMembership)
	if legacyMembership != 0 {
		t.Fatal("unassigned supplier unexpectedly received a group")
	}
}

func TestCreateSupplierRejectsInvalidMetadataAndRollsBackGroupFailure(t *testing.T) {
	db := familyDB(t)
	seedFamilyRole(t, db, models.RoleKeyPortal)
	if err := db.AutoMigrate(&models.SupplierGroup{}, &models.SupplierGroupMember{}, &models.SupplierGroupChange{}); err != nil {
		t.Fatal(err)
	}
	svc := &Suppliers{}
	svc.Orm = db
	cases := []dto.SupplierCreateReq{
		{Password: "short"}, {Password: strings.Repeat("a", 73)}, {Password: strings.Repeat("密", 25)},
		{Password: string([]byte{0xff, 0xfe, 'a', 'b', 'c', 'd'})}, {SupplierGroupID: -1}, {SupplierGroupID: 999},
	}
	for _, v := range []float64{-1, 1e9 + 1, .1234567, math.NaN(), math.Inf(1)} {
		cost, sale := v, v
		cases = append(cases, dto.SupplierCreateReq{CostPrice: &cost}, dto.SupplierCreateReq{SalePrice: &sale})
	}
	for i, req := range cases {
		req.Username, req.NickName = fmt.Sprintf("invalid-%d", i), "Invalid"
		id, err := svc.CreateSupplier(context.Background(), req, 9, "operator")
		var validation ValidationError
		if id != 0 || !errors.As(err, &validation) {
			t.Fatalf("invalid creation %d was not rejected by validation", i)
		}
	}
	group := models.SupplierGroup{Name: "valid"}
	db.Create(&group)
	// Fail the final write after user/profile/member have already been inserted.
	const callback = "test:reject_supplier_affiliation_history"
	if err := db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Table == "nasub_supplier_group_change" {
			tx.AddError(errors.New("affiliation history unavailable"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Callback().Create().Remove(callback) })
	id, err := svc.CreateSupplier(context.Background(), dto.SupplierCreateReq{Username: "must-rollback", NickName: "Rollback", SupplierGroupID: group.Id}, 9, "operator")
	if id != 0 || err == nil {
		t.Fatal("failed affiliation history still returned a created supplier")
	}
	for _, model := range []any{&adminmodels.SysUser{}, &models.PortalProfile{}, &models.SupplierGroupMember{}, &models.SupplierGroupChange{}, &models.AuditLog{}} {
		var n int64
		if err := db.Model(model).Count(&n).Error; err != nil || n != 0 {
			t.Fatalf("invalid/failed creation left a partial %T record: count=%d, err=%v", model, n, err)
		}
	}
}

func TestSupplierCreationAcceptsByteBoundaryAndHashesHashLookingPassword(t *testing.T) {
	for _, password := range []string{strings.Repeat("密", 24), "$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"} {
		if err := validateSupplierCreationOptions(dto.SupplierCreateReq{Password: password}); err != nil {
			t.Fatalf("valid credential rejected: %v", err)
		}
		hash, err := supplierInitialPasswordHash(password)
		if err != nil || hash == password || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
			t.Fatal("raw chosen credential was not independently hashed")
		}
	}
}
