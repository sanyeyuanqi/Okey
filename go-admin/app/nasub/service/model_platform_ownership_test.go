package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func platformOwnershipSchema(t *testing.T, db *gorm.DB) {
	t.Helper()
	if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}, &models.ModelPlatformCatalogLock{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.ModelPlatformCatalogLock{ID: 1}).Error; err != nil {
		t.Fatal(err)
	}
}

func TestModelPlatformSharedCategoryMembershipsChangeIndependently(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	for _, row := range []models.ModelPlatform{{ID: 1, Name: "Legacy A"}, {ID: 2, Name: "Legacy B"}} {
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&models.ModelPlatformCategory{PlatformID: row.ID, Code: "anthropic"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	svc := &ModelPlatforms{Service: coreservice.Service{Orm: db}}
	ctx := context.Background()
	if _, err := svc.Save(ctx, 1, dto.ModelPlatformSaveReq{Name: "Renamed A", CategoryCodes: []string{"anthropic", "azure_claude"}}, 7, "operator"); err != nil {
		t.Fatalf("retained legacy duplicate was rejected: %v", err)
	}
	if _, err := svc.Save(ctx, 2, dto.ModelPlatformSaveReq{Name: "Legacy B", CategoryCodes: []string{"anthropic"}}, 7, "operator"); err != nil {
		t.Fatalf("retaining the second platform's membership failed: %v", err)
	}
	if _, err := svc.Save(ctx, 0, dto.ModelPlatformSaveReq{Name: "New C", CategoryCodes: []string{"anthropic"}}, 7, "operator"); err != nil {
		t.Fatalf("new platform could not select a category used by two other platforms: %v", err)
	}
	if _, err := svc.Save(ctx, 1, dto.ModelPlatformSaveReq{Name: "Renamed A", CategoryCodes: []string{"azure_claude"}}, 7, "operator"); err != nil {
		t.Fatalf("releasing a legacy duplicate was rejected: %v", err)
	}
	if _, err := svc.Save(ctx, 1, dto.ModelPlatformSaveReq{Name: "Renamed A", CategoryCodes: []string{"anthropic", "azure_claude"}}, 7, "operator"); err != nil {
		t.Fatalf("editing could not restore a shared category: %v", err)
	}
	if err := svc.Delete(ctx, 2, 7, "operator"); err != nil {
		t.Fatal(err)
	}
	var platforms []int
	if err := db.Model(&models.ModelPlatformCategory{}).Where("code = ?", "anthropic_claude").Order("platform_id").Pluck("platform_id", &platforms).Error; err != nil || len(platforms) != 2 || platforms[0] != 1 || platforms[1] != 3 {
		t.Fatalf("deleting one platform affected shared category memberships: %v / %v", platforms, err)
	}
}

func TestModelPlatformConcurrentAssignmentsRetainBothMemberships(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "ownership.sqlite") + "?_pragma=busy_timeout(5000)"
	openDB := func() *gorm.DB {
		t.Helper()
		db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		conn.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = conn.Close() })
		return db
	}
	firstDB := openDB()
	platformOwnershipSchema(t, firstDB)
	secondDB := openDB()
	for _, row := range []models.ModelPlatform{{ID: 1, Name: "Platform A"}, {ID: 2, Name: "Platform B"}} {
		if err := firstDB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for i, db := range []*gorm.DB{firstDB, secondDB} {
		go func(id int, orm *gorm.DB) {
			<-start
			svc := ModelPlatforms{Service: coreservice.Service{Orm: orm}}
			name := map[int]string{1: "Platform A", 2: "Platform B"}[id]
			_, err := svc.Save(context.Background(), id, dto.ModelPlatformSaveReq{Name: name, CategoryCodes: []string{"azure_claude"}}, 7, "operator")
			results <- err
		}(i+1, db)
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("concurrent category selection failed: %v", err)
		}
	}
	var count int64
	if err := firstDB.Model(&models.ModelPlatformCategory{}).Where("code = ?", "azure_claude").Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("expected a membership on each platform: %d / %v", count, err)
	}
}
