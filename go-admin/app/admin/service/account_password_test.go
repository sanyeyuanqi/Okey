package service

import (
	"testing"

	vd "github.com/bytedance/go-tagexpr/v2/validator"
	"golang.org/x/crypto/bcrypt"

	"go-admin/app/admin/models"
	"go-admin/app/admin/service/dto"
	"go-admin/common/actions"
)

func TestNewAdministratorAccountsUseFixedInitialPassword(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysUser{Service: accountService(db)}
	existing := models.SysUser{UserId: 99, Username: "existing-account", RoleId: 2, Status: "2", Password: "existing-password"}
	if err := db.Create(&existing).Error; err != nil {
		t.Fatal(err)
	}
	originalHash := existing.Password
	for _, tc := range []struct {
		name, password string
		role           int
	}{
		{"new-admin-default", "", 1}, {"new-operator-default", "client-cannot-override", 2},
	} {
		req := &dto.SysUserInsertReq{Username: tc.name, NickName: tc.name, Password: tc.password, RoleId: tc.role, Status: "2"}
		if err := vd.Validate(req); err != nil {
			t.Fatalf("create binding rejected optional password: %v", err)
		}
		if err := svc.Insert(req); err != nil {
			t.Fatal(err)
		}
		var row models.SysUser
		if err := db.Where("username = ?", tc.name).First(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.Password == models.DefaultAccountPassword {
			t.Fatal("initial password was stored in plaintext")
		}
		if err := bcrypt.CompareHashAndPassword([]byte(row.Password), []byte("123456")); err != nil {
			t.Fatalf("fixed initial password does not authenticate: %v", err)
		}
		if tc.password != "" && bcrypt.CompareHashAndPassword([]byte(row.Password), []byte(tc.password)) == nil {
			t.Fatal("client password overrode the initial credential")
		}
	}
	var after models.SysUser
	if err := db.First(&after, 99).Error; err != nil {
		t.Fatal(err)
	}
	if after.Password != originalHash {
		t.Fatal("creating another account changed an existing credential")
	}
}

func TestAdministratorPasswordResetStillAcceptsChosenPassword(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysUser{Service: accountService(db)}
	if err := svc.Insert(&dto.SysUserInsertReq{Username: "reset-created-admin", NickName: "reset", RoleId: 2, Status: "2"}); err != nil {
		t.Fatal(err)
	}
	var account models.SysUser
	if err := db.Where("username = ?", "reset-created-admin").First(&account).Error; err != nil {
		t.Fatal(err)
	}
	if err := svc.ResetPwd(&dto.ResetSysUserPwdReq{UserId: account.UserId, Password: "chosen-new-password"}, &actions.DataPermission{DataScope: "1"}); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&account, account.UserId).Error; err != nil {
		t.Fatal(err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(account.Password), []byte("chosen-new-password")); err != nil {
		t.Fatalf("explicit reset was overridden: %v", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(account.Password), []byte(models.DefaultAccountPassword)) == nil {
		t.Fatal("explicit reset kept the initial password")
	}
}
