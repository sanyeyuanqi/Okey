package service

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/service/dto"
)

func TestModelPlatformCodesAreNormalizedEditableAndStableForLegacyClients(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	svc := ModelPlatforms{Service: coreservice.Service{Orm: db}}
	ctx := context.Background()
	first, err := svc.Save(ctx, 0, dto.ModelPlatformSaveReq{Name: "Anthropic", Code: "  ANTHROPIC_Main-1  ", CategoryCodes: []string{"anthropic_claude"}}, 7, "operator")
	if err != nil || first.Code != "anthropic_main-1" {
		t.Fatalf("explicit platform code was not normalized: %+v / %v", first, err)
	}
	for _, req := range []dto.ModelPlatformSaveReq{
		{Name: "Other", Code: "ANTHROPIC_MAIN-1"},
		{Name: "Bad", Code: "_leading"},
		{Name: "Bad", Code: "-leading"},
		{Name: "Bad", Code: "contains space"},
		{Name: "Bad", Code: "分类码"},
		{Name: "Bad", Code: "a/b"},
		{Name: "Bad", Code: strings.Repeat("a", 65)},
	} {
		if _, err := svc.Save(ctx, 0, req, 7, "operator"); err == nil || !isValidation(err) {
			t.Fatalf("invalid or duplicate platform code accepted: %+v / %v", req, err)
		}
	}
	for _, blank := range []string{"", "   "} {
		updated, err := svc.Save(ctx, first.ID, dto.ModelPlatformSaveReq{Name: "Renamed", Code: blank, CategoryCodes: first.CategoryCodes}, 7, "operator")
		if err != nil || updated.Code != first.Code || updated.ID != first.ID {
			t.Fatalf("legacy edit changed a stable platform code: %+v / %v", updated, err)
		}
	}
	updated, err := svc.Save(ctx, first.ID, dto.ModelPlatformSaveReq{Name: "Renamed", Code: "  New-Code_2 ", CategoryCodes: first.CategoryCodes}, 7, "operator")
	if err != nil || updated.Code != "new-code_2" || !reflect.DeepEqual(updated.CategoryCodes, first.CategoryCodes) {
		t.Fatalf("explicit platform code edit changed category membership: %+v / %v", updated, err)
	}
	rows, err := svc.List(ctx)
	if err != nil || len(rows) != 1 || rows[0].Code != updated.Code {
		t.Fatalf("platform GET did not return the saved code: %+v / %v", rows, err)
	}
}

func TestModelPlatformLegacyCreateGeneratesStableCodesWithCollisionSuffixes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	platformOwnershipSchema(t, db)
	svc := ModelPlatforms{Service: coreservice.Service{Orm: db}}
	for _, tc := range []struct{ name, want string }{
		{"Anthropic", "anthropic"}, {"Anthropic!", "anthropic_2"}, {"Anthropic?", "anthropic_3"},
	} {
		saved, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: tc.name}, 7, "operator")
		if err != nil || saved.Code != tc.want {
			t.Fatalf("legacy create code %q: %+v / %v", tc.name, saved, err)
		}
	}
	reserved, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "Reserved", Code: "platform_5"}, 7, "operator")
	if err != nil || reserved.ID != 4 {
		t.Fatalf("unexpected reserved fixture: %+v / %v", reserved, err)
	}
	created, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "中文平台"}, 7, "operator")
	if err != nil || created.ID != 5 || created.Code != "platform_5_2" {
		t.Fatalf("non-ASCII fallback code collided or was unstable: %+v / %v", created, err)
	}
	if _, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: "Explicit duplicate", Code: "platform_5_2"}, 7, "operator"); err == nil || !isValidation(err) {
		t.Fatalf("explicit duplicate was silently assigned a suffix: %v", err)
	}
}

func TestModelPlatformCodeUniquenessSerializesConcurrentWrites(t *testing.T) {
	dsn := filepath.Join(t.TempDir(), "platform-codes.sqlite") + "?_pragma=busy_timeout(5000)"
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
	start := make(chan struct{})
	results := make(chan error, 2)
	for i, db := range []*gorm.DB{firstDB, secondDB} {
		go func(index int, orm *gorm.DB) {
			<-start
			svc := ModelPlatforms{Service: coreservice.Service{Orm: orm}}
			name := []string{"First", "Second"}[index]
			_, err := svc.Save(context.Background(), 0, dto.ModelPlatformSaveReq{Name: name, Code: "Shared"}, 7, "operator")
			results <- err
		}(i, db)
	}
	close(start)
	succeeded, conflicted := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			succeeded++
		} else if isValidation(err) && strings.Contains(err.Error(), "shared") {
			conflicted++
		} else {
			t.Fatalf("unexpected concurrent platform code error: %v", err)
		}
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("duplicate code raced through validation: successes=%d conflicts=%d", succeeded, conflicted)
	}
}
