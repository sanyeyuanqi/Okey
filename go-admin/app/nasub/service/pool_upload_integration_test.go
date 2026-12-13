package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/dto"
	"go-admin/app/nasub/service/newapi"
)

// Exercise the same settings save, upload service and HTTP client used by the
// application. No pre-existing template or external service is required.
func TestSavedSiteReceivesUploadOverHTTP(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "true")
	ctx := context.Background()
	var posts atomic.Int32
	var pushedName atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost || r.URL.Path != "/api/channel/" {
			http.NotFound(w, r)
			return
		}
		posts.Add(1)
		var req newapi.CreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		ch := req.Channel
		pushedName.Store(ch.Name)
		if req.Mode != "single" || ch.Key != "fixture-key" || ch.Type != 1 || ch.Models != "fixture-model" || ch.Priority != 12 || ch.Weight != 3 {
			t.Error("upstream did not receive the submitted key, model and site settings")
		}
		var setting struct {
			Proxy string `json:"proxy"`
		}
		if json.Unmarshal([]byte(ch.Setting), &setting) != nil || setting.Proxy != "socks5://relay.example:1080" {
			t.Error("upstream channel did not receive the selected proxy")
		}
		var mapping map[string]string
		if json.Unmarshal([]byte(ch.ModelMapping), &mapping) != nil || len(mapping) != 1 || mapping["fixture-model"] != "deployment-a" {
			t.Error("upstream channel did not receive exactly the selected model's redirect")
		}
		if ch.Tag != "" {
			t.Errorf("local batch label leaked into the upstream tag: %q", ch.Tag)
		}
		if ch.Group != "default,vip" {
			t.Error("upstream channel did not receive the site's configured groups")
		}
		fmt.Fprint(w, `{"success":true,"data":{"ids":[314]}}`)
	}))
	defer server.Close()

	db := proxyPoolDB(t)
	if err := db.AutoMigrate(&models.Pool{}, &models.PoolPushRuleHistory{}, &models.Template{}, &models.Supply{}, &models.ChannelGroup{},
		&models.PortalProfile{}, &models.TypeModels{}, &models.CategoryModels{}, &models.CategoryModelMappings{}, &models.ChannelUploadReservation{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE sys_user (user_id INTEGER PRIMARY KEY, create_by BIGINT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sys_user VALUES (7, 0), (9, 7)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.PortalProfile{UserId: 9}).Error; err != nil {
		t.Fatal(err)
	}
	site := models.Pool{Name: "http-fixture", BaseUrl: server.URL, AcceptNew: true}
	if err := db.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.TypeModels{ChannelType: 1, Models: "fixture-model,extra-model"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.CategoryModelMappings{CategoryCode: "openai_gpt", Mappings: `{"fixture-model":"deployment-a","extra-model":"deployment-b"}`}).Error; err != nil {
		t.Fatal(err)
	}
	previous := runtime.SwapPools(connection.Fixed(&connection.Pool{ID: int64(site.Id), Name: site.Name,
		AcceptNew: true, QuotaPerUnit: 500000, API: newapi.NewBearerClient(server.URL, "fixture-token", 1)}))
	defer runtime.SwapPools(previous)

	upload := channels.CreateRequest{UserID: 9, Type: 1, CategoryCode: "openai_gpt", Label: "intake-test", Key: "fixture-key",
		Mode: "single", Models: "fixture-model", Proxy: "socks5://relay.example:1080"}
	if _, err := channels.Create(ctx, db, 7, false, upload); err == nil || posts.Load() != 0 {
		t.Fatal("a site must not receive uploads before its rules are saved")
	}
	pools := Pools{Service: service.Service{Orm: db}}
	rules := dto.PoolsUpdateReq{Id: site.Id, PoolsControl: dto.PoolsControl{
		AcceptedCategories: json.RawMessage(`["openai_gpt"]`), PushPriority: json.RawMessage("12"), PushWeight: json.RawMessage("3"),
		CategoryRules: models.PoolCategoryRules{"openai_gpt": {UpstreamGroups: []string{"default", "vip"}, Discount: 1}},
	}}
	if _, err := pools.Update(ctx, &rules, 7, "test operator"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(channels.NewKeyUploadsEnv, "")
	if _, err := channels.Create(ctx, db, 7, false, upload); err == nil || posts.Load() != 0 {
		t.Fatal("saving receiver rules must respect the deployment pause")
	}
	t.Setenv(channels.NewKeyUploadsEnv, "true")
	made, err := channels.Create(ctx, db, 7, false, upload)
	if err != nil {
		t.Fatal(err)
	}
	if len(made.Channels) != 1 {
		t.Fatalf("unexpected channels: %+v", made.Channels)
	}
	var local models.Channel
	if err := db.First(&local, made.Channels[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	wantName := fmt.Sprintf("Okey-openai_gpt-%d", local.Id)
	if pushedName.Load() != wantName || local.Name != wantName {
		t.Errorf("remote name = %v, local name = %q, want %q", pushedName.Load(), local.Name, wantName)
	}
	var batch models.Supply
	if err := db.First(&batch, made.SupplyID).Error; err != nil {
		t.Fatal(err)
	}
	if batch.Label != "intake-test" || made.Label != batch.Label {
		t.Errorf("unexpected local batch label: stored %q, returned %q", batch.Label, made.Label)
	}
	var placement models.ChannelPlacement
	if err := db.Where("pool_id = ? AND state = ?", site.Id, models.PlacementCreated).Take(&placement).Error; err != nil {
		t.Fatalf("upstream creation must be recorded: %v", err)
	}
	if placement.ChannelId != local.Id || placement.NewapiChannelId == nil || *placement.NewapiChannelId != 314 {
		t.Fatal("local channel ID is not linked to the ID returned by the site")
	}
	if posts.Load() != 1 {
		t.Fatalf("sent %d create requests, want one", posts.Load())
	}
	off := false
	if _, err := pools.Update(ctx, &dto.PoolsUpdateReq{Id: site.Id, PoolsControl: dto.PoolsControl{AcceptNew: &off}}, 7, "test operator"); err != nil {
		t.Fatal(err)
	}
	if _, err := channels.Create(ctx, db, 7, false, upload); err == nil || posts.Load() != 1 {
		t.Fatal("a closed site received a new upload")
	}
	if err := db.Where("pool_id = ? AND state = ?", site.Id, models.PlacementCreated).Take(&placement).Error; err != nil {
		t.Fatalf("closing intake changed an existing placement: %v", err)
	}
}
