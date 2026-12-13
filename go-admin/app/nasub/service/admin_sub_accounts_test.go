package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
	common "go-admin/common/models"
)

func adminSubAccountsDB(t *testing.T) (*gorm.DB, *AdminSubAccounts, int) {
	t.Helper()
	db := familyDB(t)
	parentRole := seedFamilyRole(t, db, models.RoleKeyPortal)
	childRole := seedFamilyRole(t, db, models.RoleKeyPortalSub)
	for _, seed := range []struct {
		id, parent, level int
		status            string
	}{
		{200, 9, 2, "2"}, {201, 99, 2, "2"}, {202, 9, 2, "1"}, {203, 9, 1, "2"}, {204, 9, 2, "2"},
		{300, 200, 3, "2"}, {301, 200, 3, "1"}, {302, 201, 3, "2"}, {303, 203, 3, "2"}, {304, 204, 3, "2"}, {305, 200, 3, "2"}, {306, 999, 3, "2"}, {307, 200, 1, "2"}, {308, 202, 3, "2"},
	} {
		roleID := parentRole
		if seed.level == 3 {
			roleID = childRole
		}
		u := adminmodels.SysUser{UserId: seed.id, Username: "account-" + string(rune(seed.id)), NickName: "name", RoleId: roleID, Status: seed.status, Password: "existing-password"}
		u.CreateBy = seed.parent
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.PortalProfile{UserId: seed.id, Level: seed.level}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&adminmodels.SysUser{}, []int{204, 305}).Error; err != nil {
		t.Fatal(err)
	}
	svc := &AdminSubAccounts{}
	svc.Orm = db
	return db, svc, childRole
}

func TestAdminSubAccountListScopesThroughParentAndReportsRealChannelUsage(t *testing.T) {
	db, svc, _ := adminSubAccountsDB(t)
	for i, quota := range []*float64{floatPtr(10), floatPtr(20), floatPtr(5)} {
		ch := models.Channel{Model: common.Model{Id: 10001 + i}, OwnerUserId: 300, CachedUsedQuota: quota}
		if err := db.Create(&ch).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Delete(&models.Channel{}, 10003).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Channel{Model: common.Model{Id: 10004}, OwnerUserId: 301}).Error; err != nil {
		t.Fatal(err)
	}
	caller := channels.Caller{UserID: 9, Username: "operator"}
	var rows []dto.AdminSubAccountView
	var count int64
	if err := svc.List(context.Background(), caller, dto.AdminSubAccountsGetPageReq{}, &rows, &count); err != nil {
		t.Fatal(err)
	}
	if count != 3 || len(rows) != 3 {
		t.Fatalf("scoped list count=%d rows=%+v", count, rows)
	}
	byID := make(map[int]dto.AdminSubAccountView)
	for _, row := range rows {
		byID[row.UserID] = row
	}
	if _, ok := byID[302]; ok {
		t.Fatal("another operator's child leaked")
	}
	child := byID[300]
	if child.ParentID != 200 || child.ParentUsername == "" || child.Channels != 2 || child.UsedUSD == nil || *child.UsedUSD != 17.5 {
		t.Fatalf("real channel usage or parent metadata = %+v", child)
	}
	if byID[301].UsedUSD != nil {
		t.Fatal("missing snapshot was presented as zero consumption")
	}
	if byID[308].UsedUSD == nil || *byID[308].UsedUSD != 0 {
		t.Fatal("known zero usage should remain zero")
	}
	q := dto.AdminSubAccountsGetPageReq{ParentID: 200, Status: "2"}
	q.PageSize = 1
	if err := svc.List(context.Background(), caller, q, &rows, &count); err != nil {
		t.Fatal(err)
	}
	if count != 1 || len(rows) != 1 || rows[0].UserID != 300 {
		t.Fatalf("filter/pagination=%d %+v", count, rows)
	}
	all := caller
	all.AllData = true
	if err := svc.List(context.Background(), all, dto.AdminSubAccountsGetPageReq{}, &rows, &count); err != nil {
		t.Fatal(err)
	}
	if count != 4 {
		t.Fatalf("all-data count=%d want4", count)
	}
}

func TestAdminSubAccountCreationPreservesParentRoleDefaultCredentialAndAuditActor(t *testing.T) {
	db, svc, childRole := adminSubAccountsDB(t)
	caller := channels.Caller{UserID: 9, Username: "actual-operator"}
	for _, parentID := range []int{0, 201, 202, 203, 204, 999} {
		if _, err := svc.Create(context.Background(), caller, dto.AdminSubAccountCreateReq{Username: "rejected-child", NickName: "child", ParentID: parentID}); err == nil {
			t.Fatalf("invalid/unreachable parent %d accepted", parentID)
		}
	}
	id, err := svc.Create(context.Background(), caller, dto.AdminSubAccountCreateReq{Username: "created-child", NickName: "  child-name  ", ParentID: 200})
	if err != nil {
		t.Fatal(err)
	}
	var child adminmodels.SysUser
	if err := db.First(&child, id).Error; err != nil {
		t.Fatal(err)
	}
	var profile models.PortalProfile
	if err := db.First(&profile, "user_id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	if child.CreateBy != 200 || child.RoleId != childRole || child.Status != "2" || child.NickName != "child-name" || profile.Level != models.LevelSub {
		t.Fatalf("new identity = %+v / %+v", child, profile)
	}
	if bcrypt.CompareHashAndPassword([]byte(child.Password), []byte(adminmodels.DefaultAccountPassword)) != nil || child.Password == adminmodels.DefaultAccountPassword {
		t.Fatal("creation default credential is incorrect or plaintext")
	}
	var record models.AuditLog
	if err := db.Where("action = ? AND target_id = ?", "user.admin_create_sub_account", id).First(&record).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(record.Detail), `"target_role":"nasub_portal_sub"`) || strings.Contains(string(record.Detail), `"role":`) {
		t.Fatalf("subaccount role must be distinct from the operator role: %s", record.Detail)
	}
	if record.ActorId != 9 || record.ActorName != "actual-operator" {
		t.Fatalf("audit actor=%+v", record)
	}
	if _, err := svc.Create(context.Background(), caller, dto.AdminSubAccountCreateReq{Username: "created-child", NickName: "other", ParentID: 200}); err == nil {
		t.Fatal("duplicate username accepted")
	}
	all := caller
	all.AllData = true
	if _, err := svc.Create(context.Background(), all, dto.AdminSubAccountCreateReq{Username: "global-created", NickName: "global", ParentID: 201}); err != nil {
		t.Fatalf("all-data parent access rejected: %v", err)
	}
}

func TestAdminSubAccountUpdatesStayScopedAndCannotChangeIdentity(t *testing.T) {
	db, svc, childRole := adminSubAccountsDB(t)
	caller := channels.Caller{UserID: 9, Username: "operator"}
	request := dto.AdminSubAccountUpdateReq{ID: 300, NickName: "updated", Status: "1", Password: "new-password"}
	if err := svc.Update(context.Background(), caller, request); err != nil {
		t.Fatal(err)
	}
	var row adminmodels.SysUser
	db.First(&row, 300)
	if row.CreateBy != 200 || row.RoleId != childRole || row.Status != "1" || row.UpdateBy != 9 || row.NickName != "updated" {
		t.Fatalf("updated identity=%+v", row)
	}
	if bcrypt.CompareHashAndPassword([]byte(row.Password), []byte("new-password")) != nil {
		t.Fatal("chosen password was not stored correctly")
	}
	beforeHash := row.Password
	if err := svc.Update(context.Background(), caller, dto.AdminSubAccountUpdateReq{ID: 300, NickName: "renamed"}); err != nil {
		t.Fatal(err)
	}
	db.First(&row, 300)
	if row.Password != beforeHash || row.Status != "1" {
		t.Fatal("omitted password/status changed existing values")
	}
	for _, id := range []int{302, 303, 304, 305, 306, 307, 200, 999} {
		err := svc.Update(context.Background(), caller, dto.AdminSubAccountUpdateReq{ID: id, NickName: "forbidden"})
		var invalid ValidationError
		if !errors.As(err, &invalid) || invalid.Error() != "子账户不存在或无权管理" {
			t.Fatalf("target %d error=%v", id, err)
		}
	}
	for _, req := range []dto.AdminSubAccountUpdateReq{{ID: 300, NickName: " "}, {ID: 300, NickName: "n", Status: "3"}, {ID: 300, NickName: "n", Password: "short"}} {
		if err := svc.Update(context.Background(), caller, req); err == nil {
			t.Fatal("invalid edit was accepted")
		}
	}
	var auditRows []models.AuditLog
	db.Where("action = ?", "user.admin_update_sub_account").Find(&auditRows)
	if len(auditRows) != 2 || auditRows[0].ActorId != 9 || strings.Contains(string(auditRows[0].Detail), "new-password") {
		t.Fatalf("unsafe or missing update audit=%+v", auditRows)
	}
	for _, supplier := range []channels.Caller{{UserID: 200, Supplier: true, AllData: true}, {UserID: 0, AllData: true}} {
		if err := svc.Update(context.Background(), supplier, request); err == nil {
			t.Fatal("non-backend caller changed a child")
		}
	}
}

func TestAdminSubAccountCreationRollsBackIfProfileInsertFails(t *testing.T) {
	db, svc, _ := adminSubAccountsDB(t)
	sentinel := errors.New("isolated profile write failure")
	if err := db.Callback().Create().Before("gorm:create").Register("test:admin-child-profile-failure", func(tx *gorm.DB) {
		if tx.Statement.Table == "nasub_portal_profile" {
			tx.AddError(sentinel)
		}
	}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.Create(context.Background(), channels.Caller{UserID: 9, Username: "operator"}, dto.AdminSubAccountCreateReq{Username: "rollback-child", NickName: "rollback", ParentID: 200})
	if !errors.Is(err, sentinel) {
		t.Fatalf("profile failure=%v", err)
	}
	var count int64
	db.Model(&adminmodels.SysUser{}).Where("username = ?", "rollback-child").Count(&count)
	if count != 0 {
		t.Fatal("failed profile creation left an unpaired user")
	}
}

func floatPtr(value float64) *float64 { return &value }
