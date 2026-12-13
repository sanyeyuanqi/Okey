package service

import (
	"context"
	"testing"

	"golang.org/x/crypto/bcrypt"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/service/dto"
)

func TestSupplierCreationCredentialsPreserveDefaultAndChildPolicy(t *testing.T) {
	db := familyDB(t)
	seedFamilyRole(t, db, "nasub_portal")
	seedFamilyRole(t, db, "nasub_portal_sub")
	svc := &Suppliers{}
	svc.Orm = db
	ctx := context.Background()
	var supplierID, childID int
	for i, clientPassword := range []string{"", "supplier-chosen-initial"} {
		name := []string{"default-supplier", "override-supplier"}[i]
		id, err := svc.CreateSupplier(ctx, dto.SupplierCreateReq{Username: name, NickName: name, Password: clientPassword}, 1, "admin")
		if err != nil {
			t.Fatalf("create supplier without client credential: %v", err)
		}
		supplierID = id
		childName := []string{"default-child", "override-child"}[i]
		cid, err := svc.CreateSubSupplier(ctx, int64(id), dto.SubCreateReq{Username: childName, NickName: childName, Password: clientPassword}, name)
		if err != nil {
			t.Fatalf("create child without client credential: %v", err)
		}
		childID = cid
		for _, uid := range []int{id, cid} {
			wantPassword := adminmodels.DefaultAccountPassword
			if uid == id && clientPassword != "" {
				wantPassword = clientPassword
			}
			var row adminmodels.SysUser
			if err := db.First(&row, uid).Error; err != nil {
				t.Fatal(err)
			}
			if row.Password == wantPassword {
				t.Fatal("initial password was stored in plaintext")
			}
			if err := bcrypt.CompareHashAndPassword([]byte(row.Password), []byte(wantPassword)); err != nil {
				t.Fatalf("expected initial password does not authenticate: %v", err)
			}
			if uid == cid && clientPassword != "" && bcrypt.CompareHashAndPassword([]byte(row.Password), []byte(clientPassword)) == nil {
				t.Fatal("supplier credential overrode the child's fixed default")
			}
		}
	}
	// Creating further identities did not replace the first supplier's default,
	// and explicit password changes remain independent of the creation rule.
	if err := svc.UpdateSupplier(ctx, dto.SupplierUpdateReq{Id: supplierID, NickName: "supplier-renamed", Password: "supplier-chosen-password"}, 1, "admin"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateSubSupplier(ctx, int64(supplierID), dto.SubUpdateReq{Id: childID, NickName: "child-renamed", Password: "child-chosen-password"}, "supplier-renamed"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		id       int
		password string
	}{{supplierID, "supplier-chosen-password"}, {childID, "child-chosen-password"}} {
		var row adminmodels.SysUser
		if err := db.First(&row, tc.id).Error; err != nil {
			t.Fatal(err)
		}
		if err := bcrypt.CompareHashAndPassword([]byte(row.Password), []byte(tc.password)); err != nil {
			t.Fatalf("explicit password change was overridden: %v", err)
		}
		if bcrypt.CompareHashAndPassword([]byte(row.Password), []byte(adminmodels.DefaultAccountPassword)) == nil {
			t.Fatal("explicit password change retained the initial credential")
		}
	}
}
