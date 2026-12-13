package channels

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

type rejectOneUploadKey struct {
	*submissionAPI
	reject string
}

func TestAggregateUploadSendsOneChannelWithSharedProxyAndRecordsItsID(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "site-1", ChannelType: 1, Models: "a,b"})
	ctx := context.Background()
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "a,b"}).Error; err != nil {
		t.Fatal(err)
	}
	req := CreateRequest{Type: 1, CategoryCode: models.ModelCategoryForChannelType(1), Mode: "batch", Models: "b",
		Key: "test-key-one\ntest-key-two", Proxy: "socks5://proxy.example:1080", RequestId: "1800000000000-multi-key-upload"}
	res, err := Create(ctx, env.db, 7, false, req)
	if err != nil || len(res.Channels) != 1 || len(env.home.pushed) != 1 || len(env.far.pushed) != 0 {
		t.Fatalf("one matched channel expected: %+v, %v", res, err)
	}
	pushed := env.home.pushed[0]
	var row models.Channel
	var place models.ChannelPlacement
	var supply models.Supply
	if err := env.db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.First(&place).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.First(&supply).Error; err != nil {
		t.Fatal(err)
	}
	spec := ParseSpec(row.Spec)
	if pushed.Mode != "multi_to_single" || pushed.MultiKeyMode != "random" || pushed.Channel.Key != req.Key || pushed.Channel.Models != "b" ||
		pushed.Channel.Setting != composeSetting(req.Proxy, 0, 0) || pushed.Channel.Setting != spec.Setting ||
		spec.Key != "" || spec.Mode != pushed.Mode || supply.KeyCount != 2 || place.NewapiChannelId == nil ||
		*place.NewapiChannelId != res.Matches[0].NewAPIID {
		t.Fatal("remote multi-key channel, local settings or remote ID differ from the submission")
	}
	if replay, err := Create(ctx, env.db, 7, false, req); err != nil || !replay.Replayed || env.pushes() != 1 {
		t.Fatalf("retry should reuse the existing channel: %v", err)
	}
	req.Key = "other-key-one\nother-key-two"
	if _, err := Create(ctx, env.db, 7, false, req); err == nil || env.pushes() != 1 {
		t.Fatal("same-length replacement keys incorrectly replayed")
	}
	if _, err := Create(ctx, env.db, 7, false, CreateRequest{Key: req.Key, RetryOfSupply: res.SupplyID}); err == nil || env.pushes() != 1 {
		t.Fatal("different key set accepted for aggregate refill")
	}
}

func TestCategoryUploadDoesNotSilentlyCreateTwoChannelsOnOneSite(t *testing.T) {
	env := seedSubmission(t, false,
		models.Template{Name: "first", ChannelType: 1, Models: "a"},
		models.Template{Name: "second", ChannelType: 1, Models: "b"})
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "a,b"}).Error; err != nil {
		t.Fatal(err)
	}
	req := CreateRequest{Type: 1, Mode: "multi_to_single", CategoryCode: models.ModelCategoryForChannelType(1), Key: "test-one\ntest-two"}
	_, err := Create(context.Background(), env.db, 7, false, req)
	if err == nil || !strings.Contains(err.Error(), "多个接收模板") || env.pushes() != 0 {
		t.Fatalf("overlapping receivers must be resolved before sending keys: %v", err)
	}
}

func TestOpenRouterUploadMatchesLegacyModelIDsAndFreezesPublicNames(t *testing.T) {
	env := seedSubmission(t, false, models.Template{
		Name: "legacy", ChannelType: typeOpenRouter, Models: "vendor/disabled,vendor/base,vendor/special,outside",
		Extra: &models.TemplateExtra{ModelMapping: `{"vendor/special":"template/special"}`},
	})
	group := models.ChannelGroup{Name: "legacy-group", ChannelType: typeOpenRouter, Models: "vendor/base,vendor/special,vendor/disabled", Enabled: true}
	if err := env.db.Create(&group).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Model(&models.Template{}).Where("name = ?", "legacy").Update("group_ids", group.Id).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&models.TypeModels{ChannelType: typeOpenRouter, Models: "vendor/base,vendor/special,vendor/disabled", Disabled: "vendor/disabled"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&models.CategoryModelMappings{CategoryCode: "openrouter_claude", Mappings: `{"base":"upstream/base","special":"upstream/special"}`}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rows, err := (Service{}).Types(ctx, Caller{})
	if err != nil || len(rows) != 1 || rows[0]["models"] != "base,special,outside" {
		t.Fatalf("upload type catalogue: %+v, %v", rows, err)
	}
	req := CreateRequest{Type: typeOpenRouter, Mode: "single", Key: "sk-or-fixture", GroupID: group.Id, Models: "special,disabled,base,outside"}
	result, err := Create(ctx, env.db, 7, false, req)
	if err != nil || len(result.Matches) != 1 || len(env.home.pushed) != 1 || result.Matches[0].Models != "base,special" {
		t.Fatalf("OpenRouter model match: %+v, %v", result, err)
	}
	ch := env.home.pushed[0].Channel
	if ch.Models != "base,special" || ch.ModelMapping != `{"base":"upstream/base","special":"template/special"}` {
		t.Fatalf("incorrect model routing: %s, %s", ch.Models, ch.ModelMapping)
	}
	var row models.Channel
	if err := env.db.First(&row).Error; err != nil {
		t.Fatal(err)
	}
	frozen := ParseSpec(row.Spec)
	if frozen.Models != ch.Models || frozen.ModelMapping != ch.ModelMapping || row.ModelsUpload != ch.Models {
		t.Fatalf("frozen channel differs from push: %+v", frozen.ChannelInput)
	}
	// Old requests still refer to full IDs. An explicit request override
	// remains authoritative after changing the public name.
	req.Models = "vendor/base"
	req.Extra = []byte(`{"model_mapping":"{\"vendor/base\":\"request/base\"}"}`)
	if _, err := Create(ctx, env.db, 7, false, req); err != nil || len(env.home.pushed) != 2 {
		t.Fatalf("legacy request: %v", err)
	}
	ch = env.home.pushed[1].Channel
	if ch.Models != "base" || ch.ModelMapping != `{"base":"request/base"}` {
		t.Fatalf("legacy request mapping: %s, %s", ch.Models, ch.ModelMapping)
	}
}

func (api *rejectOneUploadKey) CreateChannel(ctx context.Context, r newapi.CreateRequest) ([]int, error) {
	if r.Channel.Key == api.reject {
		return nil, errors.New("test placement unavailable")
	}
	return api.submissionAPI.CreateChannel(ctx, r)
}

func TestUngroupedBatchRoutesPerDistinctKeyAndRepairsOnlyMissingPlacements(t *testing.T) {
	env := seedSubmission(t, false,
		models.Template{Name: "A", ChannelType: 1, BaseUrl: "https://a.example", Models: "a,b", GroupName: "remote-A"},
		models.Template{Name: "B", ChannelType: 1, BaseUrl: "https://b.example", Models: "b,c", PoolId: 902, GroupName: "remote-B", Extra: &models.TemplateExtra{Tag: "site-tag"}},
		models.Template{Name: "other", ChannelType: 3, Models: "c"},
	)
	unconfigured := env.addSite(t, 903)
	if err := env.db.Migrator().DropTable(&models.ChannelGroup{}); err != nil {
		t.Fatal(err)
	}
	wrapped := &rejectOneUploadKey{submissionAPI: env.home, reject: "test-b"}
	env.sites[0].API = wrapped
	ctx := context.Background()
	req := CreateRequest{Type: 1, Mode: "batch", Key: "test-b\n test-a \n\ntest-b", RequestId: "batch-test-1"}
	first, err := Create(ctx, env.db, 7, false, req)
	if err != nil || first.Deduped != 1 || len(first.Matches) != 4 || len(first.Channels) != 3 || !strings.HasPrefix(first.Label, "auto-") {
		t.Fatalf("initial batch: %+v, %v", first, err)
	}
	for _, p := range env.home.pushed {
		if p.Mode != "single" || p.Channel.Key != "test-a" || p.Channel.Models != "a,b" || p.Channel.Group != "remote-A" || p.Channel.Tag != "" {
			t.Fatal("incorrect home route")
		}
	}
	if len(env.far.pushed) != 2 || len(unconfigured.pushed) != 0 {
		t.Fatal("unexpected number of configured/unconfigured deliveries")
	}
	for _, p := range env.far.pushed {
		if p.Mode != "single" || p.Channel.Tag != "site-tag" || p.Channel.Models != "b,c" || p.Channel.Group != "remote-B" {
			t.Fatal("fixed destination settings were lost")
		}
	}
	replay, err := Create(ctx, env.db, 7, false, req)
	if err != nil || !replay.Replayed || replay.SupplyID != first.SupplyID || env.pushes() != 3 {
		t.Fatalf("replay = %+v, %v", replay, err)
	}
	// A matching template added after submission must not receive credentials on refill.
	late := models.Template{Name: "late", ChannelType: 1, Models: "a,b", PoolId: 903, Enabled: true}
	if err := env.db.Create(&late).Error; err != nil {
		t.Fatal(err)
	}
	wrapped.reject = ""
	for _, bad := range []string{"test-b", "test-b\ntest-c"} {
		_, err := Create(ctx, env.db, 7, false, CreateRequest{RetryOfSupply: first.SupplyID, Key: bad})
		if err == nil || env.pushes() != 3 {
			t.Fatal("refill with incorrect keys must not push")
		}
	}
	// Repointing the original template to a different pool is also a new receiver.
	homeTemplate := env.db.Model(&models.Template{}).Where("name = ?", "A")
	if err := homeTemplate.Update("pool_id", 903).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := Create(ctx, env.db, 7, false, CreateRequest{RetryOfSupply: first.SupplyID, Key: "test-a\ntest-b"}); err == nil || len(unconfigured.pushed) != 0 {
		t.Fatal("a moved template must not get the original keys")
	}
	if err := homeTemplate.Update("pool_id", 901).Error; err != nil {
		t.Fatal(err)
	}
	repair, err := Create(ctx, env.db, 7, false, CreateRequest{RetryOfSupply: first.SupplyID, Key: "test-a\ntest-b"})
	if err != nil || len(repair.Channels) != 1 || len(repair.Matches) != 1 || repair.Matches[0].KeyIndex != 2 || repair.Label != first.Label {
		t.Fatalf("reordered refill: %+v, %v", repair, err)
	}
	placed := env.home.pushed[1].Channel
	if env.pushes() != 4 || len(unconfigured.pushed) != 0 || placed.Key != "test-b" || placed.Tag != "" {
		t.Fatal("repair placed the wrong key or changed the batch tag")
	}
	req.RequestId = "batch-test-2"
	next, err := Create(ctx, env.db, 7, false, req)
	if err != nil || next.Label == first.Label || len(next.Channels) != 6 || len(unconfigured.pushed) != 2 || next.Deduped != 1 {
		t.Fatalf("next batch: %+v, %v", next, err)
	}
	for _, p := range env.home.pushed[2:] {
		if p.Channel.Tag != "" {
			t.Fatal("a local batch label reached the upstream tag")
		}
	}
}

func TestConcurrentRequestReplaysOnlyAfterSuccessfulCommit(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "A", ChannelType: 1, Models: "a"})
	ctx := context.Background()
	req := CreateRequest{Type: 1, Mode: "single", Key: "test-key", RequestId: "same-input"}
	env.home.failCreate = true
	if _, err := Create(ctx, env.db, 7, false, req); err == nil {
		t.Fatal("first attempt should fail")
	}
	env.home.failCreate = false
	var wg sync.WaitGroup
	results := make([]CreateResult, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = Create(ctx, env.db, 7, false, req)
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0].SupplyID != results[1].SupplyID || results[0].Replayed == results[1].Replayed || env.pushes() != 2 || env.channelCount(t) != 1 {
		t.Fatalf("concurrent retry: %+v, %v", results, errs)
	}
}

// The upstream accepted the create but its response and immediate read-back
// were both lost. Only the later retry can observe the original remote row.
type lostUploadResponse struct {
	*submissionAPI
	unreadable bool
	cancel     context.CancelFunc
}

func (a *lostUploadResponse) CreateChannel(ctx context.Context, req newapi.CreateRequest) ([]int, error) {
	if _, err := a.submissionAPI.CreateChannel(ctx, req); err != nil {
		return nil, err
	}
	a.unreadable = true
	if a.cancel != nil {
		a.cancel()
	}
	return nil, errors.New("lost response")
}

func (a *lostUploadResponse) FindChannelByName(ctx context.Context, name, expectedRemark string) (int, bool, error) {
	if a.unreadable {
		return 0, false, errors.New("read-back unavailable")
	}
	return a.submissionAPI.FindChannelByName(ctx, name, expectedRemark)
}

func TestUnknownUpstreamOutcomeReconcilesBeforeRetry(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "A", ChannelType: 1, Models: "a"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	api := &lostUploadResponse{submissionAPI: env.home, cancel: cancel}
	env.sites[0].API = api
	req := CreateRequest{Type: 1, Mode: "single", Key: "sample", RequestId: "retry-after-disconnect"}
	if _, err := Create(ctx, env.db, 7, false, req); err == nil || isUploadPrecheckError(err) || ctx.Err() == nil {
		t.Fatal("the disconnected request must report the unknown result")
	}
	if _, err := Create(context.Background(), env.db, 7, false, req); err == nil || isUploadPrecheckError(err) || env.pushes() != 1 {
		t.Fatal("an inconclusive preflight must not create another channel")
	}
	api.unreadable = false
	res, err := Create(context.Background(), env.db, 7, false, req)
	if err != nil || len(res.Channels) != 1 || env.pushes() != 1 || res.Label == "" || env.home.pushed[0].Channel.Tag != "" {
		t.Fatalf("could not reconcile an untagged channel while preserving its local label: %+v, %v", res, err)
	}
	var pl models.ChannelPlacement
	if err := env.db.First(&pl, "channel_id = ?", res.Channels[0].ID).Error; err != nil || pl.Remark != env.home.pushed[0].Channel.Remark {
		t.Fatal("reconciliation did not preserve the remote ownership marker")
	}
}

type cancelAfterAccept struct {
	*submissionAPI
	cancel context.CancelFunc
}

func (a *cancelAfterAccept) CreateChannel(ctx context.Context, r newapi.CreateRequest) ([]int, error) {
	a.cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return a.submissionAPI.CreateChannel(ctx, r)
}

func TestAcceptedUploadCommitsAfterCallerDisconnect(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "A", ChannelType: 1, Models: "a"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	env.sites[0].API = &cancelAfterAccept{submissionAPI: env.home, cancel: cancel}
	req := CreateRequest{Type: 1, Mode: "single", Key: "sample", RequestId: "commit-after-disconnect"}
	var res CreateResult
	err := env.db.WithContext(ctx).Connection(func(conn *gorm.DB) error {
		var err error
		res, err = Create(ctx, conn.Session(&gorm.Session{NewDB: true}), 7, false, req)
		return err
	})
	if err != nil || ctx.Err() == nil || len(res.Channels) != 1 || env.channelCount(t) != 1 {
		t.Fatalf("accepted upload lost after disconnect: %+v, %v", res, err)
	}
}
