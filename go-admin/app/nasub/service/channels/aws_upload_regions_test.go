package channels

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/dto"
	"go-admin/app/nasub/service/newapi"
)

func TestBedrockSelectRegionOrderAndCache(t *testing.T) {
	ctx := context.Background()
	bucket := awsBucketRoute{AWSRegionBucket: dto.AWSRegionBucket{
		Code: "us", Regions: []string{"us-east-1", "us-west-2", "ca-central-1"},
	}, mapping: map[string]string{"a": "profile-a", "b": "profile-b", "unselected": "unused"}}
	var checks []regionModel
	plan := bedrockUpload{
		check: func(_ context.Context, region, model string) (bool, bool) {
			checks = append(checks, regionModel{region, model})
			return region == "us-west-2" && model == "profile-a", false
		},
	}
	for i := 0; i < 2; i++ {
		if region, models, timedOut := plan.verifiedRoute(ctx, bucket, []string{"a", "b"}); timedOut || region != "us-west-2" || !slices.Equal(models, []string{"a"}) {
			t.Fatalf("first available region/models = %q %v", region, models)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	bucket.mapping["c"] = "profile-c"
	if got, _, timedOut := plan.verifiedRoute(canceled, bucket, []string{"c"}); got != "" || !timedOut {
		t.Fatal("canceled request selected a region")
	}
	want := []regionModel{
		{"us-east-1", "profile-a"}, {"us-east-1", "profile-b"},
		{"us-west-2", "profile-a"}, {"us-west-2", "profile-b"},
	}
	if !reflect.DeepEqual(checks, want) {
		t.Fatalf("region/model checks %v, want %v", checks, want)
	}
}

func TestCreateBedrockRejectsUnboundAndDisabledRegions(t *testing.T) {
	t.Setenv("NASUB_AWS_SUPPLIER_IAM_BINDINGS", "{}")
	db, api, group := seedAws(t)
	for _, tc := range []struct{ key, message string }{
		{"AKIAEXAMPLE000000000|fixture-secret", "绑定"},
		{"AKIAEXAMPLE000000000|fixture-secret|eu-west-1", "未启用"},
	} {
		_, err := Create(context.Background(), db, 7, false, CreateRequest{
			Label: "test-aws-regions", Type: typeAWS, GroupID: group.Id,
			Models: "claude-3-7-sonnet", Mode: "single", Key: tc.key, KeyMode: "bedrock",
		})
		if !isUploadPrecheckError(err) || !strings.Contains(err.Error(), tc.message) || strings.Contains(err.Error(), "fixture-secret") {
			t.Fatalf("expected a redacted region or ownership error containing %q", tc.message)
		}
	}
	var count int64
	if err := db.Model(&models.Channel{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if len(api.pushed) != 0 || count != 0 {
		t.Fatalf("rejected uploads pushed %d and created %d channels", len(api.pushed), count)
	}
}

func TestBedrockCategoryIgnoresLegacyRegionSuffixes(t *testing.T) {
	const raw = "first|secret-a|eu-west-1\nsecond|secret-b\nthird|secret-c|us-east-1"
	keys, err := parseBedrockUploadKeys(raw, true)
	if err != nil || keys.region != "" || keys.kind != "ak_sk" ||
		keys.forRegion("us-west-2") != "first|secret-a|us-west-2\nsecond|secret-b|us-west-2\nthird|secret-c|us-west-2" {
		t.Fatal("category upload did not normalize mixed signing-region suffixes in the original key order")
	}
	if _, err := parseBedrockKeys(raw); err == nil {
		t.Fatal("legacy aggregate unexpectedly accepted differing signing regions")
	}
}

func TestBedrockCategoryRequiresOwnershipInUploadsAndJobs(t *testing.T) {
	t.Setenv("NASUB_AWS_SUPPLIER_IAM_BINDINGS", "{}")
	t.Setenv("NASUB_BEDROCK_CONNECTIONS_FILE", "")
	useTestBillingBox(t)
	db, api, group := seedAws(t)
	if err := db.AutoMigrate(&models.ChannelUploadJob{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	const model = "claude-3-7-sonnet"
	const pair = "AKIAEXAMPLE000000000|fixture-secret"
	if err := db.Create(&models.TypeModels{ChannelType: typeAWS, Models: model}).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, mode, keyMode, key, want string }{
		{"scoped key", "single", "bedrock", pair + "|us-east-1", "绑定"},
		{"mixed regions", "batch", "", pair + "|eu-west-1\nAKIAEXAMPLE000000001|other-fixture|us-west-1", "绑定"},
		{"unregistered bearer", "single", "bedrock", "ABSKfixture", "尚未配置"},
		{"unregistered regional bearer", "single", "bedrock", "ABSKfixture|us-east-1", "尚未配置"},
		{"bearer without key content", "single", "bedrock", "ABSK|us-east-1", "完整的 ABSK 密钥"},
		{"bearer with disabled region", "single", "bedrock", "ABSKfixture|eu-west-1", "未启用"},
		{"batch with differing bearer regions", "batch", "bedrock", "ABSKfixture|us-east-1\nABSKother|us-west-2", "区域需要一致"},
		{"batch with mixed key formats", "batch", "bedrock", pair + "\nABSKfixture|us-east-1", "第 2 行密钥格式与本批次不一致"},
		{"proxy override", "single", "claude_proxy", "sk-ant-fixture,https://bedrock-mantle.us-east-1.api.aws", "不支持 Claude 代理模式"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := CreateRequest{CategoryCode: "aws_bedrock", Type: typeAWS, GroupID: group.Id,
				Models: model, Mode: tc.mode, KeyMode: tc.keyMode, Key: tc.key}
			_, err := Create(context.Background(), db, 7, false, req)
			if !isUploadPrecheckError(err) || !isStatus(err, 400) || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "fixture") {
				t.Fatalf("expected a redacted %q error, got %v", tc.want, err)
			}
		})
	}
	const id = "bedrock-region-job"
	req := CreateRequest{RequestId: id, Type: typeAWS, CategoryCode: "aws_bedrock", GroupID: group.Id,
		Models: model, Mode: "batch", Key: pair + "|us-east-1\nAKIAEXAMPLE000000001|other-fixture|eu-west-1"}
	caller := Caller{UserID: 7}
	_, err := StartUploadJob(context.Background(), db, caller, req, func(ctx context.Context, db *gorm.DB, c Caller, req CreateRequest) (CreateResult, error) {
		return Create(ctx, db, c.UserID, false, req)
	})
	if err != nil {
		t.Fatal(err)
	}
	job := waitUploadStatus(t, db, caller.UserID, id, jobFailed)
	if job.ErrorCode != 400 || !strings.Contains(job.Error, "绑定") || strings.Contains(job.Error, "fixture") || len(api.pushed) != 0 {
		t.Fatal("category batch job did not reject the unbound keys before contacting New API")
	}
}

func TestBedrockCategoryRoutesRegisteredAPIKeysAfterModelCheck(t *testing.T) {
	t.Setenv("NASUB_AWS_SUPPLIER_IAM_BINDINGS", "{}")
	useTestBillingBox(t)
	db, api, group := seedAws(t)
	const model = "claude-3-7-sonnet"
	const region = "us-west-2"
	const upstream = "west-profile"
	const first = "ABSKfixture-a"
	const second = "ABSKfixture-b"
	registerBedrockTestConnections(t, first, second)
	const roster = model + ",first-only"
	if err := db.Model(&models.Template{}).Where("channel_type = ?", typeAWS).Update("models", roster).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&models.TypeModels{ChannelType: typeAWS, Models: roster},
		&models.AWSRegionBucket{Code: "us", Enabled: true, Regions: []string{"us-east-1", region}},
		&models.AWSModelRedirect{Code: "us", Mappings: map[string]string{model: upstream}},
		&models.CategoryModelMappings{CategoryCode: "aws_bedrock", Mappings: `{"first-only":"first-only-target"}`},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, mode, key, storedMode, wantModels, wireKey string }{
		{"explicit", "single", first + "|" + region, "single", roster, first + "|" + region},
		{"automatic", "single", first, "single", roster, first + "|" + region},
		{"aggregate", "multi_to_single", first + "|" + region + "\n" + second + "|" + region, "multi_to_single", model, first + "|" + region + "\n" + second + "|" + region},
	} {
		t.Run(tc.name, func(t *testing.T) {
			previous := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = previous })
			http.DefaultTransport = localBedrockHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				auth := r.Header.Get("Authorization")
				if auth != "Bearer "+first && auth != "Bearer "+second {
					t.Error("expected SDK bearer authentication with the registered connection")
				}
				if r.URL.Hostname() != "bedrock-runtime."+region+".amazonaws.com" {
					if tc.name != "automatic" || r.URL.Hostname() != "bedrock-runtime.us-east-1.amazonaws.com" {
						t.Error("attempted a region outside the configured scope")
					}
				} else if r.URL.Path == "/model/"+upstream+"/converse" || r.URL.Path == "/model/first-only-target/converse" && auth == "Bearer "+first {
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, bedrockAssistantReply)
					return
				}
				http.Error(w, "unavailable", http.StatusForbidden)
			})}
			before := len(api.pushed)
			result, err := Create(context.Background(), db, 7, false, CreateRequest{
				Type: typeAWS, CategoryCode: "aws_bedrock", GroupID: group.Id,
				Mode: tc.mode, KeyMode: "bedrock", Models: roster, Key: tc.key,
			})
			if err != nil || len(result.Channels) != 1 || len(result.Matches) != 1 || len(api.pushed) != before+1 {
				t.Fatalf("expected one accepted channel and receipt: %v", err)
			}
			ch, receipt := api.pushed[before], result.Matches[0]
			if ch.Key != tc.wireKey || ch.Models != tc.wantModels || ch.Extra.Public().AWSKeyType != "api_key" || upstreamTestModel(model, ch.ModelMapping) != upstream ||
				!receipt.OK || receipt.AWSBucket != "us" || receipt.AWSRegion != region || receipt.Models != tc.wantModels ||
				(tc.wantModels == model && strings.Contains(ch.ModelMapping, "first-only")) {
				t.Fatal("New API did not get the regional API key format and redirect")
			}
			var stored models.Channel
			if err := db.First(&stored, result.Channels[0].ID).Error; err != nil {
				t.Fatal(err)
			}
			spec := ParseSpec(stored.Spec)
			if spec.Mode != tc.storedMode || spec.AWSRegion != region || !slices.Equal(spec.AWSVerifiedModels, ModelList(tc.wantModels)) ||
				spec.Key != "" || len(stored.KeySealed) > 0 || strings.Contains(string(stored.Spec), "ABSKfixture") {
				t.Fatal("saved channel does not reflect the upload mode, region, or credential policy")
			}
		})
	}
}

func TestBedrockJobRefillChecksOriginalKeyListBeforeVerification(t *testing.T) {
	t.Setenv("NASUB_AWS_SUPPLIER_IAM_BINDINGS", "{}")
	useTestBillingBox(t)
	db, _, group := seedAws(t)
	api := &submissionAPI{}
	previous := runtime.SwapPools(connection.Fixed(&connection.Pool{ID: 901, AcceptNew: true, API: api}))
	defer runtime.SwapPools(previous)
	const key = "first|secret-a|us-east-1\nsecond|secret-b|us-east-1"
	const proxy = "sk-ant-fixture,https://bedrock-mantle.us-east-1.api.aws"
	ctx := context.Background()
	jobCtx := context.WithValue(ctx, uploadJobContextKey{}, time.Now())
	for _, original := range []struct{ keyMode, key string }{{"bedrock", key}, {"claude_proxy", proxy}} {
		t.Run(original.keyMode, func(t *testing.T) {
			initial, err := Create(ctx, db, 7, false, CreateRequest{Type: typeAWS, GroupID: group.Id,
				Mode: "multi_to_single", Models: "claude-3-7-sonnet", KeyMode: original.keyMode, Key: original.key})
			if err != nil || len(initial.Channels) != 1 {
				t.Fatalf("initial legacy upload: %v", err)
			}
			if err := db.Model(&models.Channel{}).Where("id = ?", initial.Channels[0].ID).Update("want_status", 2).Error; err != nil {
				t.Fatal(err)
			}
			// Current jobs refill from the original batch without sending category_code.
			retry := CreateRequest{RetryOfSupply: initial.SupplyID, Key: original.key}
			pushed := len(api.pushed)
			if original.keyMode == "claude_proxy" {
				if _, err := Create(jobCtx, db, 7, false, retry); err != nil || len(api.pushed) != pushed+1 {
					t.Fatalf("recorded legacy proxy refill: %v", err)
				}
				return
			}
			retry.KeyMode = "claude_proxy"
			retry.Key = strings.ReplaceAll(key, "|us-east-1", "")
			if _, err := Create(jobCtx, db, 7, false, retry); !isStatus(err, 400) || !strings.Contains(err.Error(), "密钥列表与原批次不一致") {
				t.Fatalf("refill must compare the original, unaltered key list: %v", err)
			}
			retry.Key = key
			if _, err := Create(jobCtx, db, 7, false, retry); !isStatus(err, 400) || !strings.Contains(err.Error(), "绑定") || len(api.pushed) != pushed {
				t.Fatalf("legacy Bedrock refill must verify ownership regardless of the submitted mode or region: %v", err)
			}
		})
	}
}

func TestBedrockMappingPrecedenceByRegion(t *testing.T) {
	plan := bedrockUpload{keys: bedrockKeys{kind: "ak_sk"}}
	base := newapi.ChannelInput{Models: "both,regional,template,unmapped", Extra: newapi.Extra{ModelMapping: `{"both":"old-profile","template":"template-profile","unpublished":"old"}`}}
	route := awsBucketRoute{mapping: map[string]string{"both": "us-profile", "regional": "us-profile", "unpublished": "other"}}
	out, err := plan.channel(base, route)
	if err != nil {
		t.Fatal(err)
	}
	for model, want := range map[string]string{"both": "us-profile", "regional": "us-profile", "template": "template-profile", "unmapped": "unmapped", "unpublished": "unpublished"} {
		if got := upstreamTestModel(model, out.ModelMapping); got != want {
			t.Errorf("upstream(%s) = %q, want %q", model, got, want)
		}
	}
}

func TestBedrockAutoRouteRequiresConfiguredSelectedModel(t *testing.T) {
	plan := bedrockUpload{check: func(context.Context, string, string) (bool, bool) {
		t.Fatal("unexpected check outside the selected regional mapping")
		return false, false
	}}
	bucket := awsBucketRoute{dto.AWSRegionBucket{Code: "eu", Regions: []string{"eu-west-1"}}, map[string]string{"unselected": "eu-profile"}}
	hit := matchedHit{ch: newapi.ChannelInput{Models: "selected", Extra: newapi.Extra{ModelMapping: `{"selected":"template-default"}`}}}
	result, receipt, err := plan.route(context.Background(), hit, MatchOutcome{Models: "selected"}, bucket)
	if err != nil || !receipt.PrecheckFailed || receipt.Models != "" || receipt.AWSBucket != "eu" || !strings.Contains(receipt.Msg, "未给所选模型配置重定向") || result.ch.Models != "" {
		t.Fatalf("unexpected no-candidate outcome: %+v, err %v", receipt, err)
	}
}

func TestExpandAWSMatchesOrderPartialSuccessAndRefill(t *testing.T) {
	const public = "public-model"
	const key = "fixture-id|fixture-secret"
	var mu sync.Mutex
	checks := make(map[regionModel]int)
	plan := &bedrockUpload{
		keys: bedrockKeys{kind: "ak_sk", lines: []string{key}},
		groups: []awsBucketRoute{
			{dto.AWSRegionBucket{Code: "us", Regions: []string{"us-east-1"}}, map[string]string{public: "us-profile"}},
			{dto.AWSRegionBucket{Code: "eu", Regions: []string{"eu-west-1"}}, map[string]string{public: "eu-profile"}},
			{dto.AWSRegionBucket{Code: "global", Regions: []string{"ap-northeast-1"}}, map[string]string{public: "global-profile"}},
		},
		check: func(_ context.Context, region, model string) (bool, bool) {
			mu.Lock()
			checks[regionModel{region, model}]++
			mu.Unlock()
			return model != "eu-profile", false
		},
	}
	matches := []MatchOutcome{
		{TemplateID: 10, Msg: "first pool down"},
		{TemplateID: 20, Models: public},
		{TemplateID: 30, Msg: "third template could not be shaped"},
		{TemplateID: 40, Models: public},
		{TemplateID: 50, Models: public},
	}
	templateHit := func(id int64) matchedHit {
		return matchedHit{tpl: Template{ID: id}, ch: newapi.ChannelInput{Models: public}}
	}
	hits := []matchedHit{templateHit(20), templateHit(40), templateHit(50)}
	completed := map[int64]map[string]bool{40: {"us": true, "eu": true}, 50: {"": true}}
	routed, pos, outcomes, err := expandAWSMatches(context.Background(), plan, hits, []int{1, 3, 4}, matches, completed)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pos, []int{1, 3, 5}) || len(outcomes) != 6 || len(routed) != 3 {
		t.Fatalf("expanded positions %v, %d outcomes, %d channels", pos, len(outcomes), len(routed))
	}
	if outcomes[0] != matches[0] || outcomes[4] != matches[2] {
		t.Fatal("prior template failures lost or reordered")
	}
	failed := outcomes[2]
	if !failed.PrecheckFailed || failed.TemplateID != 20 || failed.AWSBucket != "eu" || failed.AWSRegion != "" || failed.Msg == "" {
		t.Fatalf("failed bucket outcome: %+v", failed)
	}
	wantRoutes := []struct {
		id                       int64
		bucket, region, upstream string
	}{
		{20, "us", "us-east-1", "us-profile"}, {20, "global", "ap-northeast-1", "global-profile"}, {40, "global", "ap-northeast-1", "global-profile"},
	}
	for i, want := range wantRoutes {
		hit, receipt := routed[i], outcomes[pos[i]]
		if hit.tpl.ID != want.id || hit.bucket != want.bucket || hit.region != want.region ||
			hit.key != key+"|"+want.region || upstreamTestModel(public, hit.ch.ModelMapping) != want.upstream ||
			receipt.TemplateID != want.id || receipt.AWSBucket != want.bucket || receipt.AWSRegion != want.region {
			t.Errorf("channel or receipt mismatch for template %d, bucket %s", want.id, want.bucket)
		}
	}
	if !reflect.DeepEqual(checks, map[regionModel]int{{"us-east-1", "us-profile"}: 1, {"eu-west-1", "eu-profile"}: 1, {"ap-northeast-1", "global-profile"}: 1}) {
		t.Fatalf("unexpected checks: %v", checks)
	}
	plan.check = func(context.Context, string, string) (bool, bool) {
		t.Error("completed bucket probed")
		return false, false
	}
	plan.confirmed.Clear()
	completed[40]["global"] = true
	routed, pos, outcomes, err = expandAWSMatches(context.Background(), plan, hits[1:], []int{0, 1}, matches[3:], completed)
	if err != nil || len(routed) != 0 || len(pos) != 0 || len(outcomes) != 0 {
		t.Fatalf("fully completed templates should produce no new work, got %d channels and %d outcomes (%v)", len(routed), len(outcomes), err)
	}
}

func TestBedrockVerifiedModelsPerGroup(t *testing.T) {
	keys := []string{"fixture-first|secret1", "fixture-second|secret2"}
	plan := &bedrockUpload{
		keys: bedrockKeys{kind: "ak_sk", lines: keys},
		groups: []awsBucketRoute{
			{dto.AWSRegionBucket{Code: "us", Regions: []string{"us-east-1"}}, map[string]string{"a": "profile-a", "b": "profile-b"}},
			{dto.AWSRegionBucket{Code: "eu", Regions: []string{"eu-west-1"}}, map[string]string{"a": "profile-a", "b": "profile-b"}},
			{dto.AWSRegionBucket{Code: "global", Regions: []string{"ap-northeast-1"}}, map[string]string{"a": "profile-a", "b": "profile-b"}},
		},
		check: func(_ context.Context, region, model string) (bool, bool) {
			return region == "eu-west-1" && model == "profile-b" || region == "us-east-1" && model == "profile-a" || region == "ap-northeast-1", false
		},
	}
	hits, _, receipts, err := expandAWSMatches(context.Background(), plan,
		[]matchedHit{{tpl: Template{ID: 1}, ch: newapi.ChannelInput{Models: "a,unmapped,b"}}},
		[]int{0}, []MatchOutcome{{TemplateID: 1}}, nil)
	if err != nil || len(hits) != 3 || len(receipts) != 3 {
		t.Fatalf("expected three regional channels, got %d: %v", len(hits), err)
	}
	for i, want := range []string{"a", "b", "a,b"} {
		hit := hits[i]
		if hit.ch.Models != want || strings.Join(hit.verifiedModels, ",") != want || receipts[i].Models != want ||
			hit.key != plan.keys.forRegion(receipts[i].AWSRegion) {
			t.Errorf("region %s sent %q, verified %v, receipt %q", hit.region, hit.ch.Models, hit.verifiedModels, receipts[i].Models)
		}
		for _, model := range ModelList(hit.ch.Models) {
			if upstreamTestModel(model, hit.ch.ModelMapping) != "profile-"+model {
				t.Errorf("missing verified upstream redirect for %q in %s", model, hit.region)
			}
		}
	}
}

func TestCreateBedrockLegacyBearerUsesTemplateRouting(t *testing.T) {
	db, api, group := seedAws(t)
	t.Setenv("NASUB_AWS_SUPPLIER_IAM_BINDINGS", "{}")
	const key = "ABSKlegacy-bearer-fixture"
	if err := db.Create(&models.CategoryModelMappings{CategoryCode: "aws_bedrock", Mappings: "invalid historical JSON"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.AWSModelRedirect{Code: "us", Mappings: map[string]string{"claude-3-7-sonnet": "bucket-override"}}).Error; err != nil {
		t.Fatal(err)
	}
	result, err := Create(context.Background(), db, 7, false, CreateRequest{
		Label: "legacy-bearer", Type: typeAWS, GroupID: group.Id, Models: "claude-3-7-sonnet", Mode: "single", Key: key, KeyMode: "bedrock",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(api.pushed) != 1 || len(result.Matches) != 1 || len(result.Channels) != 1 {
		t.Fatal("expected one legacy template channel")
	}
	ch, receipt := api.pushed[0], result.Matches[0]
	if ch.Key != key || ch.BaseURL != "https://template.example" || ch.ModelMapping != "" || !receipt.OK || receipt.AWSBucket != "" || receipt.AWSRegion != "" {
		t.Fatal("legacy bearer channel did not use template routing")
	}
}

func TestBedrockRegionBudgetAndPartialTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var first, second time.Time
	plan := bedrockUpload{check: func(regional context.Context, region, model string) (bool, bool) {
		if region == "us-east-1" {
			first, _ = regional.Deadline()
			return false, true
		}
		second, _ = regional.Deadline()
		return model == "test/a", model != "test/a"
	}}
	bucket := awsBucketRoute{dto.AWSRegionBucket{Code: "us", Regions: []string{"us-east-1", "us-west-1"}}, map[string]string{"a": "test/a", "b": "test/b"}}
	hit := matchedHit{ch: newapi.ChannelInput{Models: "a,b"}}
	got, receipt, err := plan.route(ctx, hit, MatchOutcome{}, bucket)
	if err != nil || receipt.PrecheckFailed || !first.Before(second) || got.region != "us-west-1" || receipt.Models != "a" || !strings.Contains(receipt.Msg, "超时") {
		t.Fatalf("unexpected regional budget or partial result: %s, %s, %+v, %v", first, second, receipt, err)
	}
	hit.ch.Models = "b"
	_, receipt, err = plan.route(ctx, hit, MatchOutcome{}, bucket)
	if err != nil || !receipt.PrecheckFailed || receipt.AWSRegion != "" || receipt.Models != "" || !strings.Contains(receipt.Msg, "超时") {
		t.Fatalf("expected timed-out receipt, got %+v, %v", receipt, err)
	}
}

type recoveredBedrockAPI struct {
	submissionAPI
	updated newapi.ChannelInput
}

func (s *recoveredBedrockAPI) SetKey(ctx context.Context, id int, key, name, models string, extra newapi.Extra) error {
	s.updated = newapi.ChannelInput{Key: key, Name: name, Models: models, Extra: extra}
	return s.submissionAPI.SetKey(ctx, id, key, name, models, extra)
}

func TestBedrockRecoverySyncsConfirmedRouteToOwnedChannel(t *testing.T) {
	for _, name := range []string{"okey7-aws_bedrock-10000", "old-batch-abcdef"} {
		t.Run(name, func(t *testing.T) {
			tag := "original-tag"
			api := &recoveredBedrockAPI{}
			api.rows = []newapi.ListedChannel{{Remark: "owner-marker", Channel: newapi.Channel{ID: 314, Type: typeAWS, Name: "site-" + name, Tag: &tag}}}
			search := name
			if strings.HasPrefix(name, "old-") {
				search = "abcdef"
			}
			ch := newapi.ChannelInput{Key: "fixture|sample|eu-west-1", Models: "a", Extra: newapi.Extra{Tag: "template-tag", ModelMapping: `{"a":"eu.a"}`}}
			allow := func() error { return nil }
			actual, err := syncVerifiedBedrockPlacement(context.Background(), api, api, 314, name, search, "owner-marker", ch, allow)
			if err != nil || actual != tag || api.updated.Name != "site-"+name || api.updated.Tag != tag || api.updated.Key != ch.Key || api.updated.Models != "a" || api.updated.ModelMapping != ch.ModelMapping {
				t.Fatal("recovered channel did not retain its remote identity and use the verified route")
			}
			if _, err := syncVerifiedBedrockPlacement(context.Background(), api, api, 314, name, search, "wrong-owner", ch, allow); err == nil || len(api.setKeys) != 1 {
				t.Fatal("unowned remote channel was updated")
			}
			api.failKey = true
			if _, err := syncVerifiedBedrockPlacement(context.Background(), api, api, 314, name, search, "owner-marker", ch, allow); err == nil {
				t.Fatal("failed upstream update reported the newly verified models as synchronized")
			}
		})
	}
}
