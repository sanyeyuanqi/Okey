package service

import (
	"context"
	"reflect"
	"testing"

	"github.com/glebarez/sqlite"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

func TestAWSModelRedirectsSaveAndReadAllBuckets(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&models.AWSModelRedirect{}); err != nil {
		t.Fatal(err)
	}
	s := AWSModelRedirects{Service: coreservice.Service{Orm: db}}
	ctx := context.Background()
	initial, err := s.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	empty := map[string]string{}
	want := dto.AWSModelRedirectSettings{Buckets: []dto.AWSBucketRedirect{
		{Code: "us", Mappings: empty}, {Code: "eu", Mappings: empty}, {Code: "global", Mappings: empty},
	}}
	if !reflect.DeepEqual(initial, want) {
		t.Fatalf("defaults = %+v", initial)
	}
	want.Buckets[0].Mappings = map[string]string{"public": "us-profile", "Public": "arn:aws:bedrock:us-east-1:123456789012:application-inference-profile/test"}
	want.Buckets[1].Mappings = map[string]string{"public": "eu-profile"}
	reordered := dto.AWSModelRedirectSettings{Buckets: []dto.AWSBucketRedirect{want.Buckets[2], want.Buckets[0], want.Buckets[1]}}
	persisted, err := s.Save(ctx, reordered, 17)
	if err != nil || !reflect.DeepEqual(persisted, want) {
		t.Fatalf("save = %+v: %v", persisted, err)
	}
	for name, invalid := range map[string][]dto.AWSBucketRedirect{
		"null mappings":    {want.Buckets[0], want.Buckets[1], {Code: "global"}},
		"missing bucket":   {want.Buckets[0], want.Buckets[1]},
		"duplicate bucket": {want.Buckets[0], want.Buckets[1], want.Buckets[1]},
		"unknown bucket":   {want.Buckets[0], want.Buckets[1], {Code: "other", Mappings: empty}},
		"invalid target":   {want.Buckets[0], want.Buckets[1], {Code: "global", Mappings: map[string]string{"a": "a b"}}},
		"invalid alias":    {want.Buckets[0], want.Buckets[1], {Code: "global", Mappings: map[string]string{"a,b": "valid"}}},
	} {
		if _, err := s.Save(ctx, dto.AWSModelRedirectSettings{Buckets: invalid}, 21); !isValidation(err) {
			t.Errorf("%s accepted: %v", name, err)
		}
	}
	got, err := s.Get(ctx)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("persisted redirects = %+v: %v", got, err)
	}
	if _, err := s.Save(ctx, initial, 21); err != nil {
		t.Fatal(err)
	}
	got, err = s.Get(ctx)
	if err != nil || !reflect.DeepEqual(got, initial) {
		t.Fatalf("clearing redirects failed: %+v / %v", got, err)
	}
}
