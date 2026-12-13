package version

import (
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestAWSRegionsMigrationReplay(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	const version, app = "1808900000000", "nasub-aws-regions"
	if err := applyAWSRegions(db, version, app); err != nil {
		t.Fatal(err)
	}
	row := models.AWSRegionBucket{Code: "us", Enabled: false, Regions: []string{"us-west-1"}}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyAWSRegions(db, version, app); err != nil {
		t.Fatal(err)
	}
	var after models.AWSRegionBucket
	if err := db.First(&after, "code = ?", "us").Error; err != nil || after.Enabled || len(after.Regions) != 1 || after.Regions[0] != "us-west-1" {
		t.Fatalf("replay changed admin settings: %+v / %v", after, err)
	}
	var count int64
	if err := db.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, app).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("migration records after replay: %d / %v", count, err)
	}
}
