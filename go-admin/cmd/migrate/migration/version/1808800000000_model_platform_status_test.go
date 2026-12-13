package version

import (
	"reflect"
	"testing"
	"time"

	"go-admin/app/nasub/models"
)

func TestModelPlatformStatusMigrationDefaultsEnabledAndPreservesDataOnReplay(t *testing.T) {
	db := platformCodesMigrationDB(t, &partialPlatformWithCodes{})
	madeAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	for _, row := range []partialPlatformWithCodes{
		{ID: 3, Name: "Anthropic", Code: platformCodesString("anthropic"), CreatedAt: madeAt, UpdatedAt: madeAt.Add(time.Hour)},
		{ID: 9, Name: "Google", Code: platformCodesString("google"), CreatedAt: madeAt, UpdatedAt: madeAt.Add(2 * time.Hour)},
	} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.ModelPlatformCategory{PlatformID: 3, Code: "anthropic_claude"}).Error; err != nil {
		t.Fatal(err)
	}
	before := platformCodesState(t, db)
	const version, app = "1808800000000", "nasub-model-platforms"
	if err := applyModelPlatformStatus(db, version, app); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&models.ModelPlatform{}).Where("disabled <> ?", false).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("legacy platform was not enabled by default: %d / %v", count, err)
	}
	if after := platformCodesState(t, db); !reflect.DeepEqual(after, before) {
		t.Fatalf("status migration changed platform identities, timestamps or configuration: before=%+v after=%+v", before, after)
	}
	if err := db.Model(&models.ModelPlatform{}).Where("id = ?", 3).UpdateColumn("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := applyModelPlatformStatus(db, version, app); err != nil {
		t.Fatal(err)
	}
	if err := applyModelPlatformGroups(db, "1808100000000", app); err != nil {
		t.Fatal(err)
	}
	var disabled models.ModelPlatform
	if err := db.First(&disabled, 3).Error; err != nil || !disabled.Disabled {
		t.Fatalf("migration replay re-enabled an intentionally disabled row: %+v / %v", disabled, err)
	}
	newRow := models.ModelPlatform{Name: "New platform"}
	if err := db.Create(&newRow).Error; err != nil || newRow.Disabled {
		t.Fatalf("new platform did not default to enabled: %+v / %v", newRow, err)
	}
}

func TestModelPlatformStatusMigrationIsSafeOnFreshSchema(t *testing.T) {
	db := platformCodesMigrationDB(t, nil)
	const version, app = "1808800000000", "nasub-model-platforms"
	for range 2 {
		if err := applyModelPlatformStatus(db, version, app); err != nil {
			t.Fatal(err)
		}
	}
	row := models.ModelPlatform{Name: "Fresh platform"}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	var after models.ModelPlatform
	if err := db.First(&after, row.ID).Error; err != nil || after.Disabled {
		t.Fatalf("fresh schema defaulted new platform to disabled: %+v / %v", after, err)
	}
}
