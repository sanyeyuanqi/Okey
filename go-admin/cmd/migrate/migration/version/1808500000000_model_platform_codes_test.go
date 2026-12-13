package version

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

const (
	platformCodesTestVersion = "nasub-model-platforms-1808500000000"
	platformCodesTestApp     = "nasub-model-platforms"
)

type legacyPlatformBeforeCodes struct {
	ID        int    `gorm:"primaryKey"`
	Name      string `gorm:"size:80;not null;uniqueIndex"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (*legacyPlatformBeforeCodes) TableName() string { return "nasub_model_platform" }

type partialPlatformWithCodes struct {
	ID        int     `gorm:"primaryKey"`
	Name      string  `gorm:"size:80;not null;uniqueIndex"`
	Code      *string `gorm:"size:64;default:null"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (*partialPlatformWithCodes) TableName() string { return "nasub_model_platform" }

func platformCodesMigrationDB(t *testing.T, platformSchema any) *gorm.DB {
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
	if err := db.AutoMigrate(&common.Migration{}, &models.ModelPlatformCatalogLock{},
		&models.ModelPlatformCategory{}, &models.TypeModels{}, &models.CategoryModels{}); err != nil {
		t.Fatal(err)
	}
	if platformSchema != nil {
		if err := db.AutoMigrate(platformSchema); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Create(&models.ModelPlatformCatalogLock{ID: 1, Revision: 9}).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func platformCodesString(value string) *string { return &value }

func platformCodesMarkerCount(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	var count int64
	if err := db.Model(&common.Migration{}).
		Where("version = ? AND app_code = ?", platformCodesTestVersion, platformCodesTestApp).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func platformCodesRows(t *testing.T, db *gorm.DB) []models.ModelPlatform {
	t.Helper()
	var rows []models.ModelPlatform
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func assertPlatformCodes(t *testing.T, db *gorm.DB, want map[int]string) {
	t.Helper()
	rows := platformCodesRows(t, db)
	if len(rows) != len(want) {
		t.Fatalf("platform count changed: got %d, want %d", len(rows), len(want))
	}
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		if expected, ok := want[row.ID]; !ok || row.Code == nil || *row.Code != expected {
			t.Fatalf("platform #%d code=%v, want %q", row.ID, row.Code, expected)
		}
		if !models.IsValidModelPlatformCode(*row.Code) || seen[*row.Code] {
			t.Fatalf("generated code invalid or duplicated: %q", *row.Code)
		}
		seen[*row.Code] = true
	}
}

type platformCodesUnchangedState struct {
	Platforms  []legacyPlatformBeforeCodes
	Membership []models.ModelPlatformCategory
	Numeric    []models.TypeModels
	Categories []models.CategoryModels
}

func platformCodesState(t *testing.T, db *gorm.DB) platformCodesUnchangedState {
	t.Helper()
	var out platformCodesUnchangedState
	if err := db.Order("id").Find(&out.Platforms).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Order("platform_id, code").Find(&out.Membership).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Unscoped().Order("id").Find(&out.Numeric).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Unscoped().Order("code").Find(&out.Categories).Error; err != nil {
		t.Fatal(err)
	}
	return out
}

func TestModelPlatformCodesMigrationBackfillsPopulatedLegacyTableAndOldMigrationReplays(t *testing.T) {
	for _, oldMigrationFirst := range []bool{false, true} {
		name := "column_missing"
		if oldMigrationFirst {
			name = "old_automigrate_first"
		}
		t.Run(name, func(t *testing.T) {
			db := platformCodesMigrationDB(t, &legacyPlatformBeforeCodes{})
			madeAt := time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)
			rows := []legacyPlatformBeforeCodes{
				{ID: 40, Name: "Claude / Demo", CreatedAt: madeAt, UpdatedAt: madeAt.Add(time.Hour)},
				{ID: 3, Name: "Claude Demo", CreatedAt: madeAt, UpdatedAt: madeAt.Add(2 * time.Hour)},
				{ID: 9, Name: "演示平台", CreatedAt: madeAt, UpdatedAt: madeAt.Add(3 * time.Hour)},
				{ID: 12, Name: strings.Repeat("a", 64) + " one", CreatedAt: madeAt, UpdatedAt: madeAt.Add(4 * time.Hour)},
				{ID: 13, Name: strings.Repeat("a", 64) + " two", CreatedAt: madeAt, UpdatedAt: madeAt.Add(5 * time.Hour)},
			}
			if err := db.Create(&rows).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&[]models.ModelPlatformCategory{{PlatformID: 3, Code: "openrouter_claude"}, {PlatformID: 9, Code: "google_vt_claude"}}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&models.TypeModels{ChannelType: 20, Models: "numeric,disabled", Disabled: "disabled"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&models.CategoryModels{Code: "anthropic_enterprise", Models: "supplementary,off", Disabled: "off"}).Error; err != nil {
				t.Fatal(err)
			}
			before := platformCodesState(t, db)
			const oldVersion = "nasub-model-platforms-1808100000000"
			if oldMigrationFirst {
				if err := applyModelPlatformGroups(db, oldVersion, platformCodesTestApp); err != nil {
					t.Fatalf("old AutoMigrate rejected multiple existing rows before backfill: %v", err)
				}
				for _, row := range platformCodesRows(t, db) {
					if row.Code != nil {
						t.Fatalf("old AutoMigrate gave unassigned platform #%d a non-NULL code: %v", row.ID, row.Code)
					}
				}
			}
			want := map[int]string{
				3: "claude_demo", 9: "platform_9", 12: strings.Repeat("a", 64),
				13: strings.Repeat("a", 62) + "_2", 40: "claude_demo_2",
			}
			for range 2 {
				if err := applyModelPlatformCodes(db, platformCodesTestVersion, platformCodesTestApp); err != nil {
					t.Fatal(err)
				}
				assertPlatformCodes(t, db, want)
				if after := platformCodesState(t, db); !reflect.DeepEqual(after, before) {
					t.Fatalf("backfill changed names, timestamps, memberships or model settings: got %+v, want %+v", after, before)
				}
			}
			if err := applyModelPlatformGroups(db, oldVersion, platformCodesTestApp); err != nil {
				t.Fatalf("old migration replay failed after code backfill: %v", err)
			}
			assertPlatformCodes(t, db, want)
			if after := platformCodesState(t, db); !reflect.DeepEqual(after, before) {
				t.Fatalf("old migration replay changed platform or model data: got %+v, want %+v", after, before)
			}
			if count := platformCodesMarkerCount(t, db); count != 1 {
				t.Fatalf("migration marker not idempotent: %d", count)
			}
		})
	}
}

func TestModelPlatformCodesMigrationReservesExplicitCodesBeforePartialBackfill(t *testing.T) {
	db := platformCodesMigrationDB(t, &partialPlatformWithCodes{})
	rows := []partialPlatformWithCodes{
		{ID: 5, Name: "Custom Slug"},
		{ID: 10, Name: "User selected", Code: platformCodesString(" CUSTOM_SLUG ")},
		{ID: 20, Name: "Custom-Slug", Code: platformCodesString(" \t ")},
		{ID: 30, Name: "Existing display", Code: platformCodesString("Existing_Code")},
		{ID: 40, Name: "!!!", Code: platformCodesString("")},
		{ID: 50, Name: "custom/slug"},
	}
	for i := range rows {
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	before := platformCodesState(t, db)
	want := map[int]string{5: "custom_slug_2", 10: "custom_slug", 20: "custom-slug", 30: "existing_code", 40: "platform_40", 50: "custom_slug_3"}
	for range 2 {
		if err := applyModelPlatformCodes(db, platformCodesTestVersion, platformCodesTestApp); err != nil {
			t.Fatal(err)
		}
		assertPlatformCodes(t, db, want)
		if after := platformCodesState(t, db); !reflect.DeepEqual(after, before) {
			t.Fatalf("partial backfill changed non-code fields: got %+v, want %+v", after, before)
		}
	}
	if !db.Migrator().HasIndex(&models.ModelPlatform{}, "uidx_nasub_model_platform_code") || platformCodesMarkerCount(t, db) != 1 {
		t.Fatal("partial backfill did not finish its unique index and one completion marker")
	}
}

func TestModelPlatformCodesMigrationRejectsConflictingOrInvalidExplicitCodes(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		name, thirdCode := "normalized_duplicate", "mixed_code"
		if invalid {
			name, thirdCode = "invalid_code", "bad code"
		}
		t.Run(name, func(t *testing.T) {
			db := platformCodesMigrationDB(t, &partialPlatformWithCodes{})
			rows := []partialPlatformWithCodes{
				{ID: 1, Name: "Pending backfill"},
				{ID: 2, Name: "Existing A", Code: platformCodesString(" Mixed_Code ")},
				{ID: 3, Name: "Existing B", Code: platformCodesString(thirdCode)},
			}
			for i := range rows {
				if err := db.Create(&rows[i]).Error; err != nil {
					t.Fatal(err)
				}
			}
			before := platformCodesRows(t, db)
			for range 2 {
				err := applyModelPlatformCodes(db, platformCodesTestVersion, platformCodesTestApp)
				if err == nil || !strings.Contains(err.Error(), thirdCode) || !strings.Contains(err.Error(), "#3") {
					t.Fatalf("invalid explicit identity was not reported clearly: %v", err)
				}
				if after := platformCodesRows(t, db); !reflect.DeepEqual(after, before) {
					t.Fatalf("rejected migration rewrote explicit codes or backfilled pending rows: got %+v, want %+v", after, before)
				}
				var lock models.ModelPlatformCatalogLock
				if err := db.First(&lock, 1).Error; err != nil || lock.Revision != 9 {
					t.Fatalf("rejected migration committed its lock revision: %+v / %v", lock, err)
				}
				if platformCodesMarkerCount(t, db) != 0 || db.Migrator().HasIndex(&models.ModelPlatform{}, "uidx_nasub_model_platform_code") {
					t.Fatal("rejected migration created its index or completion marker")
				}
			}
		})
	}
}

func TestModelPlatformCodesMigrationFreshTableKeepsDefaultNullAndEnforcesUniqueness(t *testing.T) {
	db := platformCodesMigrationDB(t, nil)
	if err := applyModelPlatformCodes(db, platformCodesTestVersion, platformCodesTestApp); err != nil {
		t.Fatal(err)
	}
	if rows := platformCodesRows(t, db); len(rows) != 0 {
		t.Fatalf("fresh migration invented platforms: %+v", rows)
	}
	for _, name := range []string{"Old writer 1", "Old writer 2"} {
		if err := db.Exec("INSERT INTO nasub_model_platform (name) VALUES (?)", name).Error; err != nil {
			t.Fatalf("default NULL code rejected a second legacy insert: %v", err)
		}
	}
	for _, row := range platformCodesRows(t, db) {
		if row.Code != nil {
			t.Fatalf("omitted code did not default to NULL: %+v", row)
		}
	}
	if err := applyModelPlatformCodes(db, platformCodesTestVersion, platformCodesTestApp); err != nil {
		t.Fatal(err)
	}
	assertPlatformCodes(t, db, map[int]string{1: "old_writer_1", 2: "old_writer_2"})
	if err := db.Create(&models.ModelPlatform{Name: "Duplicate explicit code", Code: platformCodesString("old_writer_1")}).Error; err == nil {
		t.Fatal("database accepted a duplicate platform code")
	}
	if count := platformCodesMarkerCount(t, db); count != 1 {
		t.Fatalf("fresh table replay duplicated completion marker: %d", count)
	}
}

func TestModelPlatformCodesMigrationCanResumeAfterIndexCreationFails(t *testing.T) {
	db := platformCodesMigrationDB(t, &legacyPlatformBeforeCodes{})
	if err := db.Create(&legacyPlatformBeforeCodes{ID: 17, Name: "Resume Me"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE index_name_owner (id integer)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE INDEX uidx_nasub_model_platform_code ON index_name_owner (id)").Error; err != nil {
		t.Fatal(err)
	}
	before := platformCodesState(t, db)
	if err := applyModelPlatformCodes(db, platformCodesTestVersion, platformCodesTestApp); err == nil {
		t.Fatal("index creation failure did not fail the migration")
	}
	assertPlatformCodes(t, db, map[int]string{17: "resume_me"})
	if count := platformCodesMarkerCount(t, db); count != 0 {
		t.Fatalf("index failure wrote completion marker: %d", count)
	}
	if err := db.Exec("DROP INDEX uidx_nasub_model_platform_code").Error; err != nil {
		t.Fatal(err)
	}
	if err := applyModelPlatformCodes(db, platformCodesTestVersion, platformCodesTestApp); err != nil {
		t.Fatal(err)
	}
	assertPlatformCodes(t, db, map[int]string{17: "resume_me"})
	if after := platformCodesState(t, db); !reflect.DeepEqual(after, before) {
		t.Fatalf("resuming index creation changed unrelated data: got %+v, want %+v", after, before)
	}
	if count := platformCodesMarkerCount(t, db); count != 1 {
		t.Fatalf("resumed migration completion marker=%d", count)
	}
}
