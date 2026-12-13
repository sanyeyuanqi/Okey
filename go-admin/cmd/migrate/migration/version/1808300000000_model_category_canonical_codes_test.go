package version

import (
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

const (
	canonicalCodesTestVersion = "nasub-model-platforms-1808300000000"
	canonicalCodesTestApp     = "nasub-model-platforms"
)

func canonicalCodesMigrationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&common.Migration{}, &models.TypeModels{}, &models.CategoryModels{},
		&models.ModelPlatform{}, &models.ModelPlatformCategory{}, &models.ModelPlatformCatalogLock{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ModelPlatformCatalogLock{ID: 1, Revision: 7}).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func canonicalCodesCategoryRows(t *testing.T, db *gorm.DB) []models.CategoryModels {
	t.Helper()
	var rows []models.CategoryModels
	if err := db.Unscoped().Order("code").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func canonicalCodesPlatformLinks(t *testing.T, db *gorm.DB) []models.ModelPlatformCategory {
	t.Helper()
	var rows []models.ModelPlatformCategory
	if err := db.Order("platform_id, code").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func canonicalCodesMarkerCount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&common.Migration{}).
		Where("version = ? AND app_code = ?", canonicalCodesTestVersion, canonicalCodesTestApp).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func TestModelCategoryCanonicalCodesMigrationRenamesAndPreservesConfiguration(t *testing.T) {
	for _, deleted := range []bool{false, true} {
		name := "active"
		if deleted {
			name = "soft_deleted"
		}
		t.Run(name, func(t *testing.T) {
			db := canonicalCodesMigrationDB(t)
			madeAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
			row := models.CategoryModels{
				Code: "anthropic_ent", Models: "user-model,disabled-model", Disabled: "disabled-model",
				ControlBy: common.ControlBy{CreateBy: 42, UpdateBy: 67},
				ModelTime: common.ModelTime{CreatedAt: madeAt, UpdatedAt: madeAt.Add(time.Hour)},
			}
			if deleted {
				row.DeletedAt = 1767326645000
			}
			if err := db.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			unrelated := models.CategoryModels{Code: "vercel_claude", Models: "untouched-model"}
			if err := db.Create(&unrelated).Error; err != nil {
				t.Fatal(err)
			}
			before := canonicalCodesCategoryRows(t, db)
			for i := range before {
				if before[i].Code == "anthropic_ent" {
					before[i].Code = "anthropic_enterprise"
				}
			}
			numeric := models.TypeModels{
				ChannelType: 14, Models: "numeric-model,numeric-disabled", Disabled: "numeric-disabled",
				ControlBy: common.ControlBy{CreateBy: 91, UpdateBy: 92},
				ModelTime: common.ModelTime{CreatedAt: madeAt, UpdatedAt: madeAt.Add(2 * time.Hour)},
			}
			if err := db.Create(&numeric).Error; err != nil {
				t.Fatal(err)
			}
			var numericBefore models.TypeModels
			if err := db.Unscoped().First(&numericBefore, numeric.Id).Error; err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := applyModelCategoryCanonicalCodes(db, canonicalCodesTestVersion, canonicalCodesTestApp); err != nil {
					t.Fatal(err)
				}
				if after := canonicalCodesCategoryRows(t, db); !reflect.DeepEqual(after, before) {
					t.Fatalf("rename or replay changed model values or metadata: got %+v, want %+v", after, before)
				}
				var numericAfter models.TypeModels
				if err := db.Unscoped().First(&numericAfter, numeric.Id).Error; err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(numericAfter, numericBefore) {
					t.Fatalf("migration changed numeric configuration: got %+v, want %+v", numericAfter, numericBefore)
				}
			}
			if count := canonicalCodesMarkerCount(t, db); count != 1 {
				t.Fatalf("migration marker not idempotent: %d", count)
			}
		})
	}
}

func TestModelCategoryCanonicalCodesMigrationPreservesPlatformMemberships(t *testing.T) {
	db := canonicalCodesMigrationDB(t)
	for _, row := range []models.ModelPlatform{{ID: 1, Name: "Both aliases"}, {ID: 2, Name: "Legacy owner"}, {ID: 3, Name: "Canonical owner"}} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	renames := [][2]string{
		{"openai", "openai_gpt"},
		{"azure", "azure_gpt"},
		{"anthropic", "anthropic_claude"},
		{"openrouter", "openrouter_claude"},
		{"awsb", "aws_bedrock"},
		{"anthropic_ent", "anthropic_enterprise"},
	}
	var seed, want []models.ModelPlatformCategory
	for _, rename := range renames {
		seed = append(seed,
			models.ModelPlatformCategory{PlatformID: 1, Code: rename[0]},
			models.ModelPlatformCategory{PlatformID: 1, Code: rename[1]},
			models.ModelPlatformCategory{PlatformID: 2, Code: rename[0]},
			models.ModelPlatformCategory{PlatformID: 3, Code: rename[1]})
		for _, id := range []int{1, 2, 3} {
			want = append(want, models.ModelPlatformCategory{PlatformID: id, Code: rename[1]})
		}
	}
	untouched := []models.ModelPlatformCategory{{PlatformID: 1, Code: "ai_studio"}, {PlatformID: 2, Code: "legacy_custom"}}
	seed = append(seed, untouched...)
	want = append(want, untouched...)
	sort.Slice(want, func(i, j int) bool {
		if want[i].PlatformID != want[j].PlatformID {
			return want[i].PlatformID < want[j].PlatformID
		}
		return want[i].Code < want[j].Code
	})
	if err := db.Create(&seed).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := applyModelCategoryCanonicalCodes(db, canonicalCodesTestVersion, canonicalCodesTestApp); err != nil {
			t.Fatal(err)
		}
		if got := canonicalCodesPlatformLinks(t, db); !reflect.DeepEqual(got, want) {
			t.Fatalf("migration changed ownership or retained an alias: got %+v, want %+v", got, want)
		}
	}
	if count := canonicalCodesMarkerCount(t, db); count != 1 {
		t.Fatalf("migration marker not idempotent: %d", count)
	}
}

func TestModelCategoryCanonicalCodesMigrationCollapsesIdenticalConfiguration(t *testing.T) {
	db := canonicalCodesMigrationDB(t)
	madeAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	canonical := models.CategoryModels{
		Code: "anthropic_enterprise", Models: "user-model,off", Disabled: "off",
		ControlBy: common.ControlBy{CreateBy: 71, UpdateBy: 72},
		ModelTime: common.ModelTime{CreatedAt: madeAt, UpdatedAt: madeAt.Add(time.Hour)},
	}
	legacy := canonical
	legacy.Code, legacy.CreateBy, legacy.UpdateBy = "anthropic_ent", 61, 62
	legacy.CreatedAt, legacy.UpdatedAt = madeAt.Add(-time.Hour), madeAt
	if err := db.Create(&canonical).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	var expected models.CategoryModels
	if err := db.Unscoped().Where("code = ?", canonical.Code).First(&expected).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := applyModelCategoryCanonicalCodes(db, canonicalCodesTestVersion, canonicalCodesTestApp); err != nil {
			t.Fatal(err)
		}
		if got := canonicalCodesCategoryRows(t, db); !reflect.DeepEqual(got, []models.CategoryModels{expected}) {
			t.Fatalf("identical duplicate collapse changed canonical configuration: got %+v, want %+v", got, expected)
		}
	}
	if count := canonicalCodesMarkerCount(t, db); count != 1 {
		t.Fatalf("migration marker not idempotent: %d", count)
	}
}

func TestModelCategoryCanonicalCodesMigrationRollsBackConflictingConfiguration(t *testing.T) {
	for _, conflict := range []string{"models", "disabled", "deleted_at"} {
		t.Run(conflict, func(t *testing.T) {
			db := canonicalCodesMigrationDB(t)
			legacy := models.CategoryModels{Code: "anthropic_ent", Models: "shared-model,off", Disabled: "off"}
			canonical := legacy
			canonical.Code = "anthropic_enterprise"
			switch conflict {
			case "models":
				canonical.Models = "canonical-model,off"
			case "disabled":
				canonical.Disabled = ""
			case "deleted_at":
				canonical.DeletedAt = 1767326645000
			}
			if err := db.Create(&legacy).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&canonical).Error; err != nil {
				t.Fatal(err)
			}
			links := []models.ModelPlatformCategory{{PlatformID: 1, Code: "openai"}, {PlatformID: 2, Code: "anthropic_ent"}}
			if err := db.Create(&links).Error; err != nil {
				t.Fatal(err)
			}
			beforeCategories := canonicalCodesCategoryRows(t, db)
			beforeLinks := canonicalCodesPlatformLinks(t, db)
			for range 2 {
				if err := applyModelCategoryCanonicalCodes(db, canonicalCodesTestVersion, canonicalCodesTestApp); err == nil {
					t.Fatal("migration accepted competing user configurations")
				}
				if got := canonicalCodesCategoryRows(t, db); !reflect.DeepEqual(got, beforeCategories) {
					t.Fatalf("failed migration changed competing configurations: got %+v, want %+v", got, beforeCategories)
				}
				if got := canonicalCodesPlatformLinks(t, db); !reflect.DeepEqual(got, beforeLinks) {
					t.Fatalf("failed migration changed platform links: got %+v, want %+v", got, beforeLinks)
				}
				var lock models.ModelPlatformCatalogLock
				if err := db.First(&lock, 1).Error; err != nil {
					t.Fatal(err)
				}
				if lock.Revision != 7 {
					t.Fatalf("failed migration committed its catalogue lock update: %d", lock.Revision)
				}
				if count := canonicalCodesMarkerCount(t, db); count != 0 {
					t.Fatalf("failed migration wrote completion marker: %d", count)
				}
			}
		})
	}
}
