package version

import (
	"bytes"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	common "go-admin/common/models"
)

func TestAddPoolAuthModePreservesOldCredentialAndSession(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE nasub_pool (id INTEGER PRIMARY KEY, pat BLOB, login_session BLOB)").Error; err != nil {
		t.Fatal(err)
	}
	secret, session := []byte{0, 1, 2}, []byte{3, 4, 5}
	if err := db.Exec("INSERT INTO nasub_pool VALUES (?, ?, ?)", 1, secret, session).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := addPoolAuthMode(db, "1809500000000", "nasub-pool-auth"); err != nil {
			t.Fatal(err)
		}
	}
	var row struct {
		AuthMode     string
		NewAPIUser   int `gorm:"column:new_api_user"`
		Pat          []byte
		LoginSession []byte
	}
	if err := db.Table("nasub_pool").Where("id = ?", 1).Take(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.AuthMode != "" || row.NewAPIUser != 0 || !bytes.Equal(secret, row.Pat) || !bytes.Equal(session, row.LoginSession) {
		t.Fatal("migration modified an existing site's authentication or session")
	}
}
