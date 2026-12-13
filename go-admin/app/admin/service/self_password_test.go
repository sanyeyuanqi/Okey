package service

import (
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"go-admin/app/admin/models"
)

func seedPasswordAccount(t *testing.T, db *gorm.DB, id, role int, status string) models.SysUser {
	t.Helper()
	account := models.SysUser{UserId: id, Username: "password-account", NickName: "keep-name", RoleId: role,
		Status: status, Password: "current-password", DeptId: 99}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	return account
}

func TestSelfPasswordChangeWorksForEveryAccountRole(t *testing.T) {
	for _, role := range []int{1, 2, 3, 4} {
		t.Run(string(rune('0'+role)), func(t *testing.T) {
			db := accountServiceDB(t)
			account := seedPasswordAccount(t, db, 90, role, "2")
			svc := SysUser{Service: accountService(db)}
			if err := svc.UpdatePwd(account.UserId, "current-password", "chosen-password"); err != nil {
				t.Fatal(err)
			}
			var after models.SysUser
			if err := db.First(&after, account.UserId).Error; err != nil {
				t.Fatal(err)
			}
			if after.Password == "chosen-password" || bcrypt.CompareHashAndPassword([]byte(after.Password), []byte("chosen-password")) != nil {
				t.Fatal("new password was not stored as a usable bcrypt hash")
			}
			if bcrypt.CompareHashAndPassword([]byte(after.Password), []byte("current-password")) == nil {
				t.Fatal("old password still authenticates")
			}
			if after.NickName != account.NickName || after.RoleId != role || after.DeptId != account.DeptId || after.Status != "2" {
				t.Fatal("password change modified unrelated account fields")
			}
			if err := svc.UpdatePwd(account.UserId, "current-password", "another-password"); !errors.Is(err, ErrCurrentPassword) {
				t.Fatalf("stale current password accepted: %v", err)
			}
		})
	}
}

func TestSelfPasswordChangeRejectsInvalidInputWithoutChangingHash(t *testing.T) {
	for _, tc := range []struct {
		name, old, next string
		want            error
	}{
		{"empty-current", "", "chosen-password", ErrCurrentPassword},
		{"wrong-current", "wrong-password", "chosen-password", ErrCurrentPassword},
		{"empty-next", "current-password", "", ErrPasswordPolicy},
		{"short-next", "current-password", "12345", ErrPasswordPolicy},
		{"long-next", "current-password", strings.Repeat("a", 21), ErrPasswordPolicy},
		{"bcrypt-overflow", "current-password", strings.Repeat("a", 73), ErrPasswordPolicy},
		{"same-password", "current-password", "current-password", ErrPasswordUnchanged},
		{"unicode-length", "current-password", strings.Repeat("🙂", 11), ErrPasswordPolicy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := accountServiceDB(t)
			account := seedPasswordAccount(t, db, 90, 3, "2")
			svc := SysUser{Service: accountService(db)}
			if err := svc.UpdatePwd(account.UserId, tc.old, tc.next); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			var after models.SysUser
			if err := db.First(&after, account.UserId).Error; err != nil {
				t.Fatal(err)
			}
			if after.Password != account.Password {
				t.Fatal("rejected change altered stored password")
			}
		})
	}
}

func TestSelfPasswordChangeRejectsInactiveAndMissingAccounts(t *testing.T) {
	db := accountServiceDB(t)
	svc := SysUser{Service: accountService(db)}
	seedPasswordAccount(t, db, 90, 3, "1")
	for _, id := range []int{0, -1, 90, 9999} {
		if err := svc.UpdatePwd(id, "current-password", "chosen-password"); !errors.Is(err, ErrPasswordAccount) {
			t.Fatalf("account %d: %v", id, err)
		}
	}
}

func TestSelfPasswordChangeDoesNotOverwriteConcurrentReset(t *testing.T) {
	db := accountServiceDB(t)
	account := seedPasswordAccount(t, db, 90, 3, "2")
	resetHash, err := bcrypt.GenerateFromPassword([]byte("admin-reset-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a reset after the old password was read and verified, immediately
	// before this UPDATE. Use the current transaction rather than a second DB.
	if err := db.Callback().Update().Before("gorm:update").Register("test:concurrent-reset", func(tx *gorm.DB) {
		_, err := tx.Statement.ConnPool.ExecContext(tx.Statement.Context,
			"UPDATE sys_user SET password = ? WHERE user_id = ?", string(resetHash), account.UserId)
		if err != nil {
			tx.AddError(err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	svc := SysUser{Service: accountService(db)}
	if err := svc.UpdatePwd(account.UserId, "current-password", "chosen-password"); !errors.Is(err, ErrPasswordChanged) {
		t.Fatalf("concurrent reset was not detected: %v", err)
	}
	var after models.SysUser
	if err := db.First(&after, account.UserId).Error; err != nil {
		t.Fatal(err)
	}
	if after.Password != string(resetHash) {
		t.Fatal("concurrent reset was overwritten")
	}
}
