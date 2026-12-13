package version

import (
	"reflect"
	"sort"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

const (
	googleCodesTestVersion = "nasub-model-platforms-1808400000000"
	googleCodesTestApp     = "nasub-model-platforms"
)

func googleCodesMarkerCount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&common.Migration{}).
		Where("version = ? AND app_code = ?", googleCodesTestVersion, googleCodesTestApp).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func TestGoogleModelCategoryCodesMigrationPreservesSupplementaryAndNumericConfiguration(t *testing.T) {
	for _, deleted := range []bool{false, true} {
		name := "active"
		if deleted {
			name = "soft_deleted"
		}
		t.Run(name, func(t *testing.T) {
			db := canonicalCodesMigrationDB(t)
			madeAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
			row := models.CategoryModels{
				Code: "vertexai_claude", Models: "user-model,disabled-model", Disabled: "disabled-model",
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
				if before[i].Code == "vertexai_claude" {
					before[i].Code = "google_vt_claude"
				}
			}
			sort.Slice(before, func(i, j int) bool { return before[i].Code < before[j].Code })
			for _, channelType := range []int{24, 41} {
				numeric := models.TypeModels{
					ChannelType: channelType, Models: "numeric-model,numeric-disabled", Disabled: "numeric-disabled",
					ControlBy: common.ControlBy{CreateBy: 91, UpdateBy: 92},
					ModelTime: common.ModelTime{CreatedAt: madeAt, UpdatedAt: madeAt.Add(2 * time.Hour)},
				}
				if err := db.Create(&numeric).Error; err != nil {
					t.Fatal(err)
				}
			}
			var numericBefore []models.TypeModels
			if err := db.Unscoped().Order("id").Find(&numericBefore).Error; err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := applyGoogleModelCategoryCodes(db, googleCodesTestVersion, googleCodesTestApp); err != nil {
					t.Fatal(err)
				}
				if after := canonicalCodesCategoryRows(t, db); !reflect.DeepEqual(after, before) {
					t.Fatalf("rename or replay changed model values or metadata: got %+v, want %+v", after, before)
				}
				var numericAfter []models.TypeModels
				if err := db.Unscoped().Order("id").Find(&numericAfter).Error; err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(numericAfter, numericBefore) {
					t.Fatalf("migration changed numeric Google channel identities or configuration: got %+v, want %+v", numericAfter, numericBefore)
				}
			}
			if count := googleCodesMarkerCount(t, db); count != 1 {
				t.Fatalf("migration marker not idempotent: %d", count)
			}
		})
	}
}

func TestGoogleModelCategoryCodesMigrationPreservesPlatformMemberships(t *testing.T) {
	db := canonicalCodesMigrationDB(t)
	for _, row := range []models.ModelPlatform{{ID: 1, Name: "Both aliases"}, {ID: 2, Name: "Legacy owner"}, {ID: 3, Name: "Canonical owner"}} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	renames := [][2]string{
		{"ai_studio", "google_as_gemini"},
		{"vertexai", "google_vt_gemini"},
		{"vertexai_claude", "google_vt_claude"},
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
	untouched := []models.ModelPlatformCategory{{PlatformID: 1, Code: "openai_gpt"}, {PlatformID: 2, Code: "legacy_custom"}}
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
		if err := applyGoogleModelCategoryCodes(db, googleCodesTestVersion, googleCodesTestApp); err != nil {
			t.Fatal(err)
		}
		if got := canonicalCodesPlatformLinks(t, db); !reflect.DeepEqual(got, want) {
			t.Fatalf("migration changed ownership or retained a Google alias: got %+v, want %+v", got, want)
		}
	}
	if count := googleCodesMarkerCount(t, db); count != 1 {
		t.Fatalf("migration marker not idempotent: %d", count)
	}
}

func TestGoogleModelCategoryCodesMigrationCollapsesIdenticalConfiguration(t *testing.T) {
	db := canonicalCodesMigrationDB(t)
	madeAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
	canonical := models.CategoryModels{
		Code: "google_vt_claude", Models: "user-model,off", Disabled: "off",
		ControlBy: common.ControlBy{CreateBy: 71, UpdateBy: 72},
		ModelTime: common.ModelTime{CreatedAt: madeAt, UpdatedAt: madeAt.Add(time.Hour)},
	}
	legacy := canonical
	legacy.Code, legacy.CreateBy, legacy.UpdateBy = "vertexai_claude", 61, 62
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
		if err := applyGoogleModelCategoryCodes(db, googleCodesTestVersion, googleCodesTestApp); err != nil {
			t.Fatal(err)
		}
		if got := canonicalCodesCategoryRows(t, db); !reflect.DeepEqual(got, []models.CategoryModels{expected}) {
			t.Fatalf("identical duplicate collapse changed canonical configuration: got %+v, want %+v", got, expected)
		}
	}
	if count := googleCodesMarkerCount(t, db); count != 1 {
		t.Fatalf("migration marker not idempotent: %d", count)
	}
}

func TestGoogleModelCategoryCodesMigrationRollsBackConflictingConfiguration(t *testing.T) {
	for _, conflict := range []string{"models", "disabled", "deleted_at"} {
		t.Run(conflict, func(t *testing.T) {
			db := canonicalCodesMigrationDB(t)
			legacy := models.CategoryModels{Code: "vertexai_claude", Models: "shared-model,off", Disabled: "off"}
			canonical := legacy
			canonical.Code = "google_vt_claude"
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
			links := []models.ModelPlatformCategory{
				{PlatformID: 1, Code: "ai_studio"},
				{PlatformID: 2, Code: "vertexai"},
				{PlatformID: 3, Code: "vertexai_claude"},
			}
			if err := db.Create(&links).Error; err != nil {
				t.Fatal(err)
			}
			beforeCategories := canonicalCodesCategoryRows(t, db)
			beforeLinks := canonicalCodesPlatformLinks(t, db)
			for range 2 {
				if err := applyGoogleModelCategoryCodes(db, googleCodesTestVersion, googleCodesTestApp); err == nil {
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
				if count := googleCodesMarkerCount(t, db); count != 0 {
					t.Fatalf("failed migration wrote completion marker: %d", count)
				}
			}
		})
	}
}
