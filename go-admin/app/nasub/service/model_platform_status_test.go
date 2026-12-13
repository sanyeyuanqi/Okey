package service

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/glebarez/sqlite"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestModelPlatformStatusPersistsWithoutReplacingIdentityOrHistoricalBindings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	svc := ModelPlatforms{Service: coreservice.Service{Orm: db}}
	ctx := context.Background()
	created, err := svc.Save(ctx, 0, dto.ModelPlatformSaveReq{Name: "Anthropic", Code: "anthropic", CategoryCodes: []string{"anthropic_claude"}}, 7, "operator")
	if err != nil || !created.Enabled {
		t.Fatalf("new platform did not default to enabled: %+v / %v", created, err)
	}
	if err := db.Create(&models.ModelPlatformCategory{PlatformID: created.ID, Code: "aws_new"}).Error; err != nil {
		t.Fatal(err)
	}
	var before models.ModelPlatform
	var beforeLinks []models.ModelPlatformCategory
	if err := db.First(&before, created.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Order("code").Find(&beforeLinks).Error; err != nil {
		t.Fatal(err)
	}
	disabled := false
	view, err := svc.SetStatus(ctx, created.ID, dto.ModelPlatformStatusReq{Enabled: &disabled}, 8, "editor")
	if err != nil || view.Enabled || view.Name != created.Name || view.Code != created.Code || !reflect.DeepEqual(view.CategoryCodes, created.CategoryCodes) {
		t.Fatalf("status change replaced platform data or exposed retired links: %+v / %v", view, err)
	}
	var after models.ModelPlatform
	var afterLinks []models.ModelPlatformCategory
	if err := db.First(&after, created.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Order("code").Find(&afterLinks).Error; err != nil {
		t.Fatal(err)
	}
	if !after.Disabled || after.Name != before.Name || !reflect.DeepEqual(after.Code, before.Code) || !after.CreatedAt.Equal(before.CreatedAt) || !reflect.DeepEqual(afterLinks, beforeLinks) {
		t.Fatalf("status write changed identity or memberships: before=%+v after=%+v links=%+v -> %+v", before, after, beforeLinks, afterLinks)
	}
	list, err := svc.List(ctx)
	if err != nil || len(list) != 1 || list[0].Enabled {
		t.Fatalf("GET lost the disabled flag: %+v / %v", list, err)
	}
	// A legacy full form has no enabled field and must preserve the current flag.
	updated, err := svc.Save(ctx, created.ID, dto.ModelPlatformSaveReq{Name: "Renamed", CategoryCodes: created.CategoryCodes}, 8, "editor")
	if err != nil || updated.Enabled {
		t.Fatalf("ordinary metadata save re-enabled a disabled platform: %+v / %v", updated, err)
	}
	for _, req := range []dto.ModelPlatformStatusReq{{}, {Enabled: nil}} {
		if _, err := svc.SetStatus(ctx, created.ID, req, 8, "editor"); err == nil || !isValidation(err) {
			t.Fatalf("omitted enabled flag silently changed status: %v", err)
		}
	}
	if _, err := svc.SetStatus(ctx, created.ID+100, dto.ModelPlatformStatusReq{Enabled: &disabled}, 8, "editor"); err == nil || !isValidation(err) {
		t.Fatalf("nonexistent platform status was accepted: %v", err)
	}
	enabled := true
	view, err = svc.SetStatus(ctx, created.ID, dto.ModelPlatformStatusReq{Enabled: &enabled}, 8, "editor")
	if err != nil || !view.Enabled || view.Name != "Renamed" {
		t.Fatalf("platform could not be enabled again: %+v / %v", view, err)
	}
}

func TestModelPlatformStatusAndMetadataWritesSerializeWithoutStaleOverwrite(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "platform-status.sqlite") + "?_pragma=busy_timeout(5000)"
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
	first := ModelPlatforms{Service: coreservice.Service{Orm: firstDB}}
	second := ModelPlatforms{Service: coreservice.Service{Orm: secondDB}}
	created, err := first.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "Initial", CategoryCodes: []string{"anthropic_claude"}}, 7, "operator")
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		enabled := false
		_, err := first.SetStatus(context.Background(), created.ID, dto.ModelPlatformStatusReq{Enabled: &enabled}, 7, "operator")
		results <- err
	}()
	go func() {
		<-start
		_, err := second.Save(context.Background(), created.ID, dto.ModelPlatformSaveReq{Name: "Renamed", Code: "renamed", CategoryCodes: []string{"azure_claude"}}, 7, "operator")
		results <- err
	}()
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("concurrent status/metadata operation failed: %v", err)
		}
	}
	rows, err := first.List(context.Background())
	if err != nil || len(rows) != 1 || rows[0].Enabled || rows[0].Name != "Renamed" || rows[0].Code != "renamed" || !reflect.DeepEqual(rows[0].CategoryCodes, []string{"azure_claude"}) {
		t.Fatalf("status or metadata overwrote the other concurrent update: %+v / %v", rows, err)
	}
}
