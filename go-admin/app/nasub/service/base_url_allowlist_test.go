package service

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/baseurl"
	"go-admin/app/nasub/service/dto"
)

func TestBaseURLAllowlistRoundTripAndExplicitEmpty(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "allowlist.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err = db.AutoMigrate(&models.BaseURLAllowlist{}); err != nil {
		t.Fatal(err)
	}
	s := BaseURLAllowlist{}
	s.Orm = db
	ctx := context.Background()
	v, err := s.Get(ctx)
	if err != nil || len(v.Categories) != 2 || len(v.Categories[0].Patterns) != 3 || len(v.Categories[1].Patterns) != 4 {
		t.Fatalf("default settings %v %v", v, err)
	}
	for _, tc := range []struct{ patterns, want []string }{
		{[]string{"CUSTOM.EXAMPLE.COM", "custom.example.com"}, []string{"custom.example.com"}},
		{[]string{}, []string{}},
	} {
		if _, err := s.Save(ctx, baseurl.AWS, dto.BaseURLAllowlistSaveReq{Patterns: tc.patterns}, 8); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Save(ctx, baseurl.AWS, dto.BaseURLAllowlistSaveReq{Patterns: []string{"*"}}, 8); err == nil {
			t.Fatal("accepted bad policy")
		}
		rows, err := s.Get(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got := rows.Categories[0].Patterns; got == nil || !slices.Equal(got, tc.want) {
			t.Fatalf("persisted %+v; want %+v", got, tc.want)
		}
		if !slices.Equal(rows.Categories[1].Patterns, v.Categories[1].Patterns) {
			t.Fatal("changed other category")
		}
	}
}
