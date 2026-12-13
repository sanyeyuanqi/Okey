package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestAWSModelRedirectsMigrationReplay(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	const version, app = "1809100000000", "nasub-aws-channel-settings"
	if err := applyAWSModelRedirects(db, version, app); err != nil {
		t.Fatal(err)
	}
	row := models.AWSModelRedirect{Code: "global", Mappings: map[string]string{"global-alias": "global-profile"}}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyAWSModelRedirects(db, version, app); err != nil {
		t.Fatal(err)
	}
	var after models.AWSModelRedirect
	if err := db.First(&after, "code = ?", "global").Error; err != nil || after.Mappings["global-alias"] != "global-profile" {
		t.Fatalf("migration replay changed stored maps: %v / %v", after.Mappings, err)
	}
	var count int64
	if err := db.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, app).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("migration marker count = %d: %v", count, err)
	}
}
