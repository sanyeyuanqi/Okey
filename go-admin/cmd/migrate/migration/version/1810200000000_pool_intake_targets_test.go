package version

import (
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestIntakeTargetMigrationOnlyBackfillsExplicitSites(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Pool{}, &models.Template{}, &common.Migration{}); err != nil {
		t.Fatal(err)
	}
	legacy := models.Template{Name: "legacy", PoolId: 10, ChannelType: 14, Enabled: true, Models: "unchanged"}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []models.Pool{{Id: 10, Name: "configured", BaseUrl: "https://one.example", IntakeConfigured: true}, {Id: 11, Name: "old", BaseUrl: "https://two.example", AcceptNew: true}} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Migrator().DropIndex(&models.Template{}, "uidx_nasub_template_intake_key"); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("ALTER TABLE nasub_template DROP COLUMN intake_key").Error; err != nil {
		t.Fatal(err)
	}
	var initial []int
	for i := 0; i < 2; i++ {
		if err := addPoolIntakeTargets(db, "1810200000000", "nasub-pool-intake"); err != nil {
			t.Fatal(err)
		}
		var targets []models.Template
		if err := db.Order("id").Find(&targets).Error; err != nil {
			t.Fatal(err)
		}
		var ids []int
		for _, t := range targets {
			if t.IntakeKey != nil && t.PoolId == 10 {
				ids = append(ids, t.Id)
			}
		}
		if len(targets) != 1+len(models.UploadChannelTypes()) || len(ids) != len(models.UploadChannelTypes()) || targets[0].Id != legacy.Id || targets[0].Models != "unchanged" {
			t.Fatal("old site or historical templates were modified")
		}
		if i == 1 && !slices.Equal(initial, ids) {
			t.Fatal("migration replay changed destination IDs")
		}
		initial = ids
	}
}
