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

func TestAWSRegionsRoundTripAndAtomicValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "regions.db")
	openDB := func() *gorm.DB {
		t.Helper()
		db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return db
	}
	s := AWSRegions{Service: coreservice.Service{Orm: openDB()}}
	if err := s.Orm.AutoMigrate(&models.AWSRegionBucket{}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	before, err := s.Get(ctx)
	if err != nil || !reflect.DeepEqual(before.Buckets, defaultAWSRegionBuckets()) {
		t.Fatalf("unexpected initial settings: %+v / %v", before, err)
	}
	on, off := true, false
	config := func() dto.AWSRegionSettingsSaveReq {
		return dto.AWSRegionSettingsSaveReq{Buckets: []dto.AWSRegionBucketInput{
			{Code: "global", Enabled: &on, Regions: []string{" ap-south-1 ", "ap-south-2", "me-south-1"}},
			{Code: "us", Enabled: &off, Regions: []string{"ca-west-1", "mx-central-1"}},
			{Code: "eu", Enabled: &off, Regions: []string{"eu-central-1", "eu-south-1"}},
		}}
	}
	want := dto.AWSRegionSettings{Buckets: []dto.AWSRegionBucket{
		{Code: "us", Regions: []string{"ca-west-1", "mx-central-1"}}, {Code: "eu", Regions: []string{"eu-central-1", "eu-south-1"}},
		{Code: "global", Enabled: true, Regions: []string{"ap-south-1", "ap-south-2", "me-south-1"}},
	}}
	got, err := s.Save(ctx, config(), 7)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("save did not normalize order/whitespace: %+v / %v", got, err)
	}
	reopened := AWSRegions{Service: coreservice.Service{Orm: openDB()}}
	got, err = reopened.Get(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("persisted settings differ: %+v / %v", got, err)
	}
	edits := map[string]func(*dto.AWSRegionSettingsSaveReq){
		"missing bucket":   func(r *dto.AWSRegionSettingsSaveReq) { r.Buckets = r.Buckets[:2] },
		"duplicate bucket": func(r *dto.AWSRegionSettingsSaveReq) { r.Buckets[0].Code = "eu" },
		"unknown bucket":   func(r *dto.AWSRegionSettingsSaveReq) { r.Buckets[0].Code = "other" },
		"missing enabled":  func(r *dto.AWSRegionSettingsSaveReq) { r.Buckets[1].Enabled = nil },
		"missing list":     func(r *dto.AWSRegionSettingsSaveReq) { r.Buckets[1].Regions = nil },
		"empty enabled": func(r *dto.AWSRegionSettingsSaveReq) {
			r.Buckets[1].Enabled = &on
			r.Buckets[1].Regions = []string{}
		},
		"invalid code":       func(r *dto.AWSRegionSettingsSaveReq) { r.Buckets[1].Regions = []string{"invalid.example"} },
		"duplicate region":   func(r *dto.AWSRegionSettingsSaveReq) { r.Buckets[1].Regions = []string{"ca-west-1", "ca-west-1"} },
		"wrong region group": func(r *dto.AWSRegionSettingsSaveReq) { r.Buckets[1].Regions = []string{"eu-south-1"} },
	}
	for label, edit := range edits {
		r := config()
		r.Buckets[2].Regions = []string{"eu-west-3"}
		edit(&r)
		if _, err := s.Save(ctx, r, 8); !isValidation(err) {
			t.Fatalf("%s did not fail validation: %v", label, err)
		}
	}
	got, err = s.Get(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("failed edits affected persisted state: %+v / %v", got, err)
	}
	replacement := config()
	replacement.Buckets[0].Enabled = &off
	got, err = s.Save(ctx, replacement, 8)
	if err != nil || got.Buckets[2].Enabled {
		t.Fatalf("all-off update failed: %+v / %v", got, err)
	}
	after, err := s.Get(ctx)
	if err != nil || !reflect.DeepEqual(after, got) {
		t.Fatalf("all-off configuration did not persist: %+v / %v", after, err)
	}
}
