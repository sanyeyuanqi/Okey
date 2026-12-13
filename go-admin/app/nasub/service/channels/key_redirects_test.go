package channels

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

type keyRedirectTestSite struct {
	newapi.PoolAPI
	calls int
	extra newapi.Extra
	key   string
	err   error
}

func (s *keyRedirectTestSite) SetKey(_ context.Context, _ int, key, _, _ string, extra newapi.Extra) error {
	s.calls++
	s.key, s.extra = key, extra
	return s.err
}

func TestSyncKeyRedirectsAppliesCurrentCategoryToExistingModels(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: 1, Models: "alpha,beta",
		Extra: &models.TemplateExtra{ModelMapping: `{"alpha":"old","beta":"previous"}`, HeaderOverride: `{"X-Test":"keep"}`}})
	ctx := context.Background()
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "alpha,beta"}).Error; err != nil {
		t.Fatal(err)
	}
	created, err := Create(ctx, env.db, 7, false, CreateRequest{Type: 1, CategoryCode: "openai_gpt", Models: "alpha,beta",
		Mode: "single", Key: "fixture-not-a-secret"})
	if err != nil || len(created.Channels) != 1 {
		t.Fatalf("create channel: %+v %v", created, err)
	}
	id := created.Channels[0].ID
	api := &keyRedirectTestSite{PoolAPI: env.home}
	runtime.SwapPools(connection.Fixed(&connection.Pool{ID: 901, API: api}))
	admin := Caller{UserID: 7, AllData: true}
	svc := Service{}
	if _, err := svc.SyncKeyRedirects(ctx, admin, id); err == nil || api.calls != 0 {
		t.Fatalf("reset without a configured mapping: calls=%d err=%v", api.calls, err)
	}
	if sp := env.readSpec(t, id); sp.Extra.ModelMapping != `{"alpha":"old","beta":"previous"}` {
		t.Fatalf("missing defaults changed mapping %q", sp.Extra.ModelMapping)
	}
	mappings := models.CategoryModelMappings{CategoryCode: "openai_gpt", Mappings: `{"alpha":"new", "unrelated":"excluded"}`}
	if err := env.db.Create(&mappings).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncKeyRedirects(ctx, Caller{UserID: 8, AllData: true, Supplier: true}, id); err == nil || api.calls != 0 {
		t.Fatalf("supplier reset: calls=%d err=%v", api.calls, err)
	}
	if err := env.db.Model(&models.Channel{}).Where("id = ?", id).Update("priority_boost", true).Error; err != nil {
		t.Fatal(err)
	}
	if pending, err := svc.SyncKeyRedirects(ctx, admin, id); err != nil || len(pending) != 0 {
		t.Fatalf("reset redirects: pending=%v err=%v", pending, err)
	}
	const want = `{"alpha":"new"}`
	if api.calls != 1 || api.key != "" || api.extra.ModelMapping != want || api.extra.HeaderOverride != `{"X-Test":"keep"}` {
		t.Fatalf("bad remote patch: calls=%d sentKey=%v mapping=%q headers=%q",
			api.calls, api.key != "", api.extra.ModelMapping, api.extra.HeaderOverride)
	}
	if sp := env.readSpec(t, id); sp.Extra.ModelMapping != want || sp.Models != "alpha,beta" || sp.Extra.HeaderOverride != `{"X-Test":"keep"}` {
		t.Fatalf("unexpected stored mapping/models: %q %q", sp.Extra.ModelMapping, sp.Models)
	}
	if _, err := svc.SetKey(ctx, admin, id, "replacement-key", nil, nil, RelayPolicy{}, 7, "admin"); err != nil {
		t.Fatalf("replace key on boosted channel: %v", err)
	}
	var channel models.Channel
	if err := env.db.First(&channel, id).Error; err != nil || !channel.PriorityBoost || ParseSpec(channel.Spec).Extra.ModelMapping != want {
		t.Fatalf("editing detached boost or the new redirect: boost=%v %v", channel.PriorityBoost, err)
	}
}

func TestSyncKeyRedirectsPersistsPartialFanOutForRetry(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: 1, Models: "alpha",
		Extra: &models.TemplateExtra{ModelMapping: `{"alpha":"previous"}`}})
	ctx := context.Background()
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "alpha"}).Error; err != nil {
		t.Fatal(err)
	}
	created, err := Create(ctx, env.db, 7, false, CreateRequest{Type: 1, CategoryCode: "openai_gpt", Models: "alpha",
		Mode: "single", Key: "fixture-key"})
	if err != nil || len(created.Channels) != 1 {
		t.Fatalf("create channel: %+v %v", created, err)
	}
	id := created.Channels[0].ID
	var second models.ChannelPlacement
	if err := env.db.Where("channel_id = ?", id).First(&second).Error; err != nil {
		t.Fatal(err)
	}
	second.PoolId = 902
	if err := env.db.Create(&second).Error; err != nil {
		t.Fatal(err)
	}
	home := &keyRedirectTestSite{PoolAPI: env.home}
	far := &keyRedirectTestSite{PoolAPI: env.far, err: errors.New("upstream unavailable")}
	runtime.SwapPools(connection.Fixed(&connection.Pool{ID: 901, API: home}, &connection.Pool{ID: 902, API: far}))
	mappings := models.CategoryModelMappings{CategoryCode: "openai_gpt", Mappings: `{"alpha":"new"}`}
	if err := env.db.Create(&mappings).Error; err != nil {
		t.Fatal(err)
	}
	svc := Service{}
	admin := Caller{UserID: 7, AllData: true}
	pending, err := svc.SyncKeyRedirects(ctx, admin, id)
	if err != nil || home.calls != 1 || far.calls != 1 || len(pending) != 1 || pending[0] != 902 {
		t.Fatalf("partial redirect reset: pending=%v calls=%d/%d err=%v", pending, home.calls, far.calls, err)
	}
	if got := env.readSpec(t, id).Extra.ModelMapping; got != `{"alpha":"new"}` {
		t.Fatalf("retry would use previous mapping %q", got)
	}
	var placements []models.ChannelPlacement
	if err := env.db.Where("channel_id = ?", id).Order("pool_id").Find(&placements).Error; err != nil ||
		len(placements) != 2 || placements[0].ConfigDirty || !placements[1].ConfigDirty || placements[1].NextAttemptAt <= 0 {
		t.Fatalf("incorrect config retry flags: %+v %v", placements, err)
	}

	// A regular edit still returns the upstream error and leaves the local
	// spec unchanged if a site refuses the update.
	newExtra := []byte(`{"model_mapping":"{\"alpha\":\"other\"}"}`)
	if _, err := svc.SetKey(ctx, admin, id, "", nil, newExtra, RelayPolicy{}, 7, "admin"); err == nil {
		t.Fatal("regular edit accepted partial upstream failure")
	}
	if got := env.readSpec(t, id).Extra.ModelMapping; got != `{"alpha":"new"}` {
		t.Fatalf("regular edit changed mapping on partial failure %q", got)
	}

	// If every attempted write fails, the existing mapping remains in place.
	home.err = far.err
	if err := env.db.Model(&mappings).Update("mappings", `{"alpha":"another"}`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncKeyRedirects(ctx, admin, id); err == nil {
		t.Fatal("all sites refused, expected an error")
	}
	if got := env.readSpec(t, id).Extra.ModelMapping; got != `{"alpha":"new"}` {
		t.Fatalf("all-site failure changed mapping %q", got)
	}
}

func TestCurrentKeyRedirectsRejectsUnconfiguredMappings(t *testing.T) {
	env := seedSubmission(t, false)
	db := env.db
	row := models.CategoryModelMappings{CategoryCode: "openai_gpt", Mappings: `{"other":"target"}`}
	if err := db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	spec := Spec{ChannelInput: newapi.ChannelInput{Type: 1, Models: "alpha", Extra: newapi.Extra{ModelMapping: `{"alpha":"old"}`}}}
	_, err := currentKeyRedirects(context.Background(), db, spec)
	var response *connection.Error
	if !errors.As(err, &response) || response.Status != http.StatusConflict {
		t.Fatalf("expected no applicable mapping conflict: %v", err)
	}
}
