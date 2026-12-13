package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

// Bedrock's client uses the default transport. Serve its signed requests
// in memory, including unexpected hosts; no Bedrock request leaves the test.
type localBedrockHandler struct{ http.Handler }

const bedrockAssistantReply = `{"output":{"message":{"role":"assistant","content":[{"text":"OK"}]}},"stopReason":"end_turn","usage":{"inputTokens":3,"outputTokens":1,"totalTokens":4}}`

func (h localBedrockHandler) RoundTrip(req *http.Request) (*http.Response, error) {
	recorder := httptest.NewRecorder()
	h.ServeHTTP(recorder, req)
	return recorder.Result(), nil
}

func TestCreateVerifiedBedrockChannelSendsOnlyAcceptedModels(t *testing.T) {
	t.Run("IAM automatic", func(t *testing.T) { checkVerifiedBedrockUpload(t, "", false) })
	t.Run("IAM legacy input region", func(t *testing.T) { checkVerifiedBedrockUpload(t, "|eu-west-1", false) })
	t.Run("owner inventory", func(t *testing.T) { checkVerifiedBedrockUpload(t, "", true) })
}

func TestBedrockAggregateRejectsBeforeUploadWhenNoModelPassesForEveryKey(t *testing.T) {
	db, receiver, group := seedAws(t)
	useTestBillingBox(t)
	const firstID = "AKIAEXAMPLE000000000"
	const secondID = "AKIAEXAMPLE000000001"
	const first = firstID + "|first-fixture-secret"
	const second = secondID + "|second-fixture-secret"
	const model = "claude-3-7-sonnet"
	registerBedrockTestConnections(t, first, second)
	for _, row := range []any{
		&models.TypeModels{ChannelType: typeAWS, Models: model},
		&models.AWSRegionBucket{Code: "us", Enabled: true, Regions: []string{"us-east-1"}},
		&models.AWSModelRedirect{Code: "us", Mappings: map[string]string{model: "profile"}},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	var firstChecked, secondChecked atomic.Bool
	http.DefaultTransport = localBedrockHandler{http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/model/profile/converse" {
			t.Errorf("unexpected Bedrock path %s", req.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		switch signature := req.Header.Get("Authorization"); {
		case strings.Contains(signature, "Credential="+firstID+"/"):
			firstChecked.Store(true)
			fmt.Fprint(w, bedrockAssistantReply)
		case strings.Contains(signature, "Credential="+secondID+"/"):
			secondChecked.Store(true)
			http.Error(w, `{"message":"model unavailable"}`, http.StatusForbidden)
		default:
			t.Error("unexpected credential in model check")
			w.WriteHeader(http.StatusForbidden)
		}
	})}

	_, err := Create(context.Background(), db, 7, false, CreateRequest{Type: typeAWS, CategoryCode: "aws_bedrock",
		GroupID: group.Id, KeyMode: "bedrock", Mode: "multi_to_single", Key: first + "\n" + second, Models: model})
	if !firstChecked.Load() || !secondChecked.Load() {
		t.Fatal("expected a Bedrock model check for both registered keys")
	}
	if !isUploadPrecheckError(err) || !isStatus(err, 502) || !strings.Contains(err.Error(), "AWS 上传前筛选") {
		t.Fatalf("expected a pre-upload filtering error, got %v", err)
	}
	if len(receiver.pushed) != 0 {
		t.Fatal("New API received a channel creation request for an unverified batch")
	}
	for _, row := range []any{&models.Supply{}, &models.Channel{}} {
		var count int64
		if err := db.Model(row).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("expected zero %T rows after rejection, count %d, error %v", row, count, err)
		}
	}
}

func registerBedrockTestConnections(t *testing.T, keys ...string) {
	t.Helper()
	data, err := json.Marshal(map[string][]string{"7": keys})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "connections.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NASUB_BEDROCK_CONNECTIONS_FILE", path)
}

type bedrockBatchSite struct {
	submissionAPI
	beforeCreate func()
}

func (s *bedrockBatchSite) CreateChannel(ctx context.Context, req newapi.CreateRequest) ([]int, error) {
	s.beforeCreate()
	return s.submissionAPI.CreateChannel(ctx, req)
}

func TestBedrockBatchUploadsVerifiedModelsForEachRegisteredKey(t *testing.T) {
	db, _, group := seedAws(t)
	useTestBillingBox(t)
	const region = "us-east-1"
	const roster = "model-a,model-b"
	fixtures := []struct{ id, model string }{
		{"AKIAEXAMPLE000000000", "model-a"},
		{"AKIAEXAMPLE000000001", ""},
		{"AKIAEXAMPLE000000002", "model-b"},
	}
	keys := make([]string, len(fixtures))
	for i, fixture := range fixtures {
		keys[i] = fixture.id + "|fixture-only-secret"
	}
	registerBedrockTestConnections(t, keys...)
	mapping := map[string]string{"model-a": "profile-a", "model-b": "profile-b"}
	if err := db.Model(&models.Template{}).Where("channel_type = ?", typeAWS).Update("models", roster).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&models.TypeModels{ChannelType: typeAWS, Models: roster},
		&models.AWSRegionBucket{Code: "us", Enabled: true, Regions: []string{region}},
		&models.AWSModelRedirect{Code: "us", Mappings: mapping},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	type probe struct{ id, target string }
	var completed sync.Map
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	http.DefaultTransport = localBedrockHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, fixture := range fixtures {
			if !strings.Contains(r.Header.Get("Authorization"), "Credential="+fixture.id+"/") {
				continue
			}
			for model, target := range mapping {
				if r.URL.Host != "bedrock-runtime."+region+".amazonaws.com" || r.URL.Path != "/model/"+target+"/converse" {
					continue
				}
				w.Header().Set("Content-Type", "application/json")
				if fixture.model == model {
					fmt.Fprint(w, bedrockAssistantReply)
				} else {
					http.Error(w, `{"message":"model unavailable"}`, http.StatusForbidden)
				}
				completed.Store(probe{fixture.id, target}, true)
				return
			}
		}
		t.Error("unexpected Bedrock credential, region, or model")
		w.WriteHeader(http.StatusBadRequest)
	})}
	site := &bedrockBatchSite{beforeCreate: func() {
		for i, fixture := range fixtures {
			for _, target := range mapping {
				if _, ok := completed.Load(probe{fixture.id, target}); !ok {
					t.Errorf("channel creation preceded the probe for line %d and %s", i+1, target)
				}
			}
		}
	}}
	pools := runtime.SwapPools(connection.Fixed(&connection.Pool{ID: 901, AcceptNew: true, API: site}))
	t.Cleanup(func() { runtime.SwapPools(pools) })
	req := CreateRequest{Type: typeAWS, CategoryCode: "aws_bedrock",
		GroupID: group.Id, KeyMode: "bedrock", Mode: "batch", Key: strings.Join(keys, "\n"), Models: roster}
	t.Run("failed upload after partial screening", func(t *testing.T) {
		site.failCreate = true
		defer func() { site.failCreate, site.pushed = false, nil }()
		_, err := Create(context.Background(), db, 7, false, req)
		if !isStatus(err, 502) || isUploadPrecheckError(err) || len(site.pushed) != 2 ||
			!strings.Contains(err.Error(), "没有验证通过") {
			t.Fatalf("expected an upload failure after screening, pushes %d, err %v", len(site.pushed), err)
		}
	})
	result, err := Create(context.Background(), db, 7, false, req)
	if err != nil || len(result.Channels) != 2 || len(site.pushed) != 2 || len(result.Matches) != len(fixtures) {
		t.Fatalf("batch create: %v, channels %d, remote creates %d, receipts %d", err, len(result.Channels), len(site.pushed), len(result.Matches))
	}
	seen := make(map[int]bool)
	for _, match := range result.Matches {
		if match.KeyIndex < 1 || match.KeyIndex > len(fixtures) || seen[match.KeyIndex] {
			t.Fatalf("unexpected receipt line %d", match.KeyIndex)
		}
		seen[match.KeyIndex] = true
		index := match.KeyIndex - 1
		model := fixtures[index].model
		if model == "" {
			if !match.PrecheckFailed || match.OK || match.ChannelID != 0 || match.NewAPIID != 0 || match.Models != "" || match.Msg == "" {
				t.Errorf("line %d should have a failure receipt and no channel", match.KeyIndex)
			}
			continue
		}
		if match.PrecheckFailed || !match.OK || match.Models != model || match.AWSRegion != region || match.NewAPIID < 1 || match.NewAPIID > len(site.pushed) {
			t.Fatalf("line %d has an incorrect success receipt: %+v", match.KeyIndex, match)
		}
		req := site.pushed[match.NewAPIID-1]
		wantMapping := fmt.Sprintf(`{"%s":"%s"}`, model, mapping[model])
		if req.Mode != "single" || req.Channel.Key != keys[index]+"|"+region || req.Channel.Models != model || req.Channel.ModelMapping != wantMapping {
			t.Errorf("line %d must create a single-key channel with only its verified model and mapping", match.KeyIndex)
		}
	}
}

// A preceding remote POST succeeded, but the placement was not saved locally.
// The operator edits the regions while this retry reads that remote channel.
type bedrockRecoveryDuringRegionChange struct {
	submissionAPI
	onRead func()
}

func (a *bedrockRecoveryDuringRegionChange) FindChannelByName(ctx context.Context, name, remark string) (int, bool, error) {
	if remark != "" && len(a.rows) == 0 {
		a.rows = []newapi.ListedChannel{{Remark: remark, Channel: newapi.Channel{ID: 31, Type: typeAWS, Name: name}}}
	}
	return a.submissionAPI.FindChannelByName(ctx, name, remark)
}

func (a *bedrockRecoveryDuringRegionChange) Channel(ctx context.Context, id int) (newapi.Channel, error) {
	row, err := a.submissionAPI.Channel(ctx, id)
	if err == nil {
		a.onRead()
	}
	return row, err
}

func TestBedrockRechecksRegionBeforeRemoteWrite(t *testing.T) {
	for _, scenario := range []string{"disabled during probe", "removed during recovery"} {
		t.Run(scenario, func(t *testing.T) {
			db, receiver, group := seedAws(t)
			useTestBillingBox(t)
			const key = "AKIAEXAMPLE000000000|fixture-only-secret"
			const model = "claude-3-7-sonnet"
			const region = "us-east-1"
			registerBedrockTestConnections(t, key)
			for _, row := range []any{
				&models.TypeModels{ChannelType: typeAWS, Models: model},
				&models.AWSRegionBucket{Code: "us", Enabled: true, Regions: []string{region}},
				&models.AWSModelRedirect{Code: "us", Mappings: map[string]string{model: "profile"}},
			} {
				if err := db.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			recovering := scenario == "removed during recovery"
			var changed atomic.Bool
			change := func() {
				row := models.AWSRegionBucket{Enabled: recovering, Regions: []string{"us-west-2"}}
				if !recovering {
					row.Regions = []string{region}
				}
				if err := db.Model(&models.AWSRegionBucket{}).Where("code = ?", "us").Select("Enabled", "Regions").Updates(&row).Error; err != nil {
					t.Error(err)
				}
				changed.Store(true)
			}
			transport := http.DefaultTransport
			t.Cleanup(func() { http.DefaultTransport = transport })
			http.DefaultTransport = localBedrockHandler{http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if !recovering {
					change()
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, bedrockAssistantReply)
			})}
			req := CreateRequest{Type: typeAWS, CategoryCode: "aws_bedrock", GroupID: group.Id, Models: model, Key: key}
			recoverySite := &bedrockRecoveryDuringRegionChange{onRead: change}
			if recovering {
				req.RequestId = "recovered-while-region-changes"
				previous := runtime.SwapPools(connection.Fixed(&connection.Pool{ID: 901, AcceptNew: true, API: recoverySite}))
				defer runtime.SwapPools(previous)
			}
			_, err := Create(context.Background(), db, 7, false, req)
			if !changed.Load() || !isUploadPrecheckError(err) || !strings.Contains(err.Error(), region) || !strings.Contains(err.Error(), "已停用或已移除") {
				t.Fatalf("expected rejection under the latest region settings: %v", err)
			}
			if len(receiver.pushed) != 0 || len(recoverySite.pushed) != 0 || len(recoverySite.setKeys) != 0 {
				t.Fatal("region was withdrawn but the remote placement was written")
			}
			var count int64
			if err := db.Model(&models.Channel{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatal("withdrawing the region must prevent local creation or adoption")
			}
		})
	}
}

func TestBedrockRetryUsesCurrentBucketsAndPreservesExistingPlacement(t *testing.T) {
	const model = "public-model"
	const key = "AKIAEXAMPLE000000000|fixture-only-secret"
	registerBedrockTestConnections(t, key)
	env := seedSubmission(t, false, models.Template{Name: "aws", ChannelType: typeAWS, Models: model})
	if err := env.db.AutoMigrate(&models.AWSRegionBucket{}, &models.AWSModelRedirect{}, &models.ChannelUploadJob{}); err != nil {
		t.Fatal(err)
	}
	us := models.AWSRegionBucket{Code: "us", Enabled: true, Regions: []string{"us-west-2"}}
	eu := models.AWSRegionBucket{Code: "eu", Regions: []string{"eu-west-1", "eu-south-1", "eu-south-2"}}
	for _, row := range []any{&us, &eu, &models.TypeModels{ChannelType: typeAWS, Models: model},
		&models.AWSModelRedirect{Code: "us", Mappings: map[string]string{model: "us.fixture"}},
		&models.AWSModelRedirect{Code: "eu", Mappings: map[string]string{model: "eu.fixture"}}} {
		if err := env.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	var regions []string
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	http.DefaultTransport = localBedrockHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		region := strings.TrimSuffix(strings.TrimPrefix(r.URL.Hostname(), "bedrock-runtime."), ".amazonaws.com")
		regions = append(regions, region)
		w.Header().Set("Content-Type", "application/json")
		if region == "us-west-2" || region == "eu-south-1" {
			fmt.Fprint(w, `{"output":{"message":{"role":"assistant","content":[]}},"stopReason":"max_tokens","usage":{"inputTokens":3,"outputTokens":1,"totalTokens":4}}`)
			return
		}
		http.Error(w, `{"message":"unavailable"}`, http.StatusForbidden)
	})}
	run := func(id, expected string) UploadJobView {
		t.Helper()
		req := CreateRequest{RequestId: id, Label: id, Type: typeAWS, CategoryCode: "aws_bedrock", Models: model, Key: key}
		_, err := StartUploadJob(context.Background(), env.db, Caller{UserID: 7}, req, func(ctx context.Context, db *gorm.DB, c Caller, req CreateRequest) (CreateResult, error) {
			return Create(ctx, db, c.UserID, false, req)
		})
		if err != nil {
			t.Fatal(err)
		}
		return waitUploadStatus(t, env.db, 7, id, expected)
	}
	firstJob := run("first-job", jobSucceeded)
	us.Enabled = false
	if err := env.db.Save(&us).Error; err != nil {
		t.Fatal(err)
	}
	if failed := run("second-job", jobFailed); !failed.Retryable || len(regions) != 1 || env.pushes() != 1 {
		t.Fatal("all-off configuration should allow retry without contacting Bedrock or New API")
	}
	eu.Enabled = true
	if err := env.db.Save(&eu).Error; err != nil {
		t.Fatal(err)
	}
	run("second-job", jobSucceeded)
	if !slices.Equal(regions, []string{"us-west-2", "eu-west-1", "eu-south-1"}) || env.pushes() != 2 ||
		env.home.pushed[1].Channel.Key != key+"|eu-south-1" || env.home.pushed[1].Channel.ModelMapping != `{"public-model":"eu.fixture"}` {
		t.Fatal("retry did not publish using the first working region in the newly enabled group")
	}
	us.Enabled = true
	if err := env.db.Save(&us).Error; err != nil {
		t.Fatal(err)
	}
	regions = nil
	refill, err := Create(context.Background(), env.db, 7, false, CreateRequest{RetryOfSupply: firstJob.Result.SupplyID, Key: key})
	if err != nil || refill.SupplyID != firstJob.Result.SupplyID || len(refill.Channels) != 1 || env.pushes() != 3 ||
		!slices.Equal(regions, []string{"eu-west-1", "eu-south-1"}) || env.home.pushed[2].Channel.Key != key+"|eu-south-1" {
		t.Fatalf("refill should probe only the newly available group: regions %v, pushes %d, err %v", regions, env.pushes(), err)
	}
	var existing models.Channel
	if err := env.db.First(&existing, firstJob.Result.IDs[0]).Error; err != nil || ParseSpec(existing.Spec).AWSRegion != "us-west-2" {
		t.Fatal("region edit or retry changed the original channel")
	}
}

func checkVerifiedBedrockUpload(t *testing.T, regionSuffix string, registered bool) {
	t.Helper()
	useTestBillingBox(t)
	db, receiver, group := seedAws(t)
	const keyID = "AKIAEXAMPLE000000000"
	const key = keyID + "|fixture-only-secret"
	t.Setenv("NASUB_BEDROCK_CONNECTIONS_FILE", "")
	if registered {
		registerBedrockTestConnections(t, key)
	}
	const userARN = "arn:aws:iam::123456789012:user/fixture-user"
	const roleARN = "arn:aws:iam::123456789012:role/fixture-verifier"
	t.Setenv("NASUB_AWS_SUPPLIER_IAM_BINDINGS", `{"7":{"roleArn":"`+roleARN+`","externalId":"fixture-7","userArn":"`+userARN+`"}}`)
	t.Setenv("AWS_ACCESS_KEY_ID", "fixture-server")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "fixture-server-secret")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "empty-config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "empty-credentials"))

	var ownershipVerified atomic.Bool
	identity := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if registered {
			t.Error("an independently inventoried connection should not request IAM credentials")
		}
		w.Header().Set("Content-Type", "text/xml")
		switch r.FormValue("Action") {
		case "AssumeRole":
			if r.FormValue("RoleArn") == roleARN && r.FormValue("ExternalId") == "fixture-7" {
				fmt.Fprint(w, "<AssumeRoleResponse><AssumeRoleResult><Credentials><AccessKeyId>fixture-verifier</AccessKeyId><SecretAccessKey>fixture-secret</SecretAccessKey><SessionToken>fixture-session</SessionToken><Expiration>2099-01-01T00:00:00Z</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>")
				return
			}
		case "GetUser":
			if r.FormValue("UserName") == "fixture-user" {
				fmt.Fprintf(w, "<GetUserResponse><GetUserResult><User><Arn>%s</Arn></User></GetUserResult></GetUserResponse>", userARN)
				return
			}
		case "ListAccessKeys":
			if r.FormValue("UserName") == "fixture-user" {
				ownershipVerified.Store(true)
				fmt.Fprintf(w, "<ListAccessKeysResponse><ListAccessKeysResult><AccessKeyMetadata><member><UserName>fixture-user</UserName><AccessKeyId>%s</AccessKeyId><Status>Active</Status></member></AccessKeyMetadata></ListAccessKeysResult></ListAccessKeysResponse>", keyID)
				return
			}
		}
		http.Error(w, "unexpected identity request", http.StatusBadRequest)
	}))
	defer identity.Close()
	t.Setenv("AWS_ENDPOINT_URL", identity.URL)
	t.Setenv("AWS_ENDPOINT_URL_IAM", identity.URL)
	t.Setenv("AWS_ENDPOINT_URL_STS", identity.URL)
	t.Setenv("AWS_IGNORE_CONFIGURED_ENDPOINT_URLS", "false")
	previous := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = previous })
	var failedFirst atomic.Bool
	var checkedEmptyModel atomic.Bool
	http.DefaultTransport = localBedrockHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !registered && !ownershipVerified.Load() {
			t.Error("Bedrock called before supplier ownership was verified")
		}
		region := strings.Split(r.URL.Hostname(), ".")
		if len(region) != 4 || region[0] != "bedrock-runtime" || !strings.HasSuffix(r.URL.Hostname(), ".amazonaws.com") ||
			!strings.Contains(r.Header.Get("Authorization"), "/"+region[1]+"/bedrock/aws4_request") ||
			!strings.Contains(r.Header.Get("Authorization"), "Credential="+keyID+"/") {
			t.Error("unexpected Bedrock endpoint or signing scope")
			http.Error(w, "invalid fixture request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if region[1] == "us-east-1" {
			failedFirst.Store(true)
		} else if region[1] != "us-west-2" || !failedFirst.Load() {
			t.Error("attempted a disabled region or ignored region priority")
		}
		successTarget := slices.Contains([]string{"/model/west-accepted/converse", "/model/west-alias/converse", "/model/default-upstream/converse"}, r.URL.Path)
		if !successTarget && r.URL.Path != "/model/west-rejected/converse" && r.URL.Path != "/model/empty-profile/converse" {
			t.Error("unconfigured model reached Bedrock")
		}
		if region[1] == "us-east-1" || r.URL.Path == "/model/empty-profile/converse" {
			if region[1] == "us-west-2" {
				checkedEmptyModel.Store(true)
			}
			fmt.Fprint(w, `{"stopReason":"end_turn"}`)
			return
		}
		if region[1] == "us-west-2" && successTarget {
			fmt.Fprint(w, bedrockAssistantReply)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"message":"model unavailable"}`)
	})}

	const selected = "accepted,alias,common,rejected,empty,unmapped"
	const roster = selected + ",unselected"
	if err := db.Model(&models.Template{}).Where("channel_type = ?", typeAWS).Update("models", roster).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&models.TypeModels{ChannelType: typeAWS, Models: roster},
		&models.AWSRegionBucket{Code: "us", Enabled: true, Regions: []string{"us-east-1", "us-west-2"}},
		&models.CategoryModelMappings{CategoryCode: "aws_bedrock", Mappings: `{"accepted":"shadowed","alias":"regional-alias","common":"default-upstream","unselected":"never-probe"}`},
		&models.AWSModelRedirect{Code: "us", Mappings: map[string]string{"accepted": "west-accepted", "regional-alias": "west-alias", "rejected": "west-rejected", "empty": "empty-profile"}},
		&models.AWSRegionBucket{Code: "eu", Enabled: false, Regions: []string{"eu-west-1"}},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	result, err := Create(context.Background(), db, 7, false, CreateRequest{Type: typeAWS, CategoryCode: "aws_bedrock",
		GroupID: group.Id, KeyMode: "bedrock", Mode: "single", Models: selected, Key: key + regionSuffix})
	if err != nil || len(result.Channels) != 1 || len(receiver.pushed) != 1 {
		t.Fatalf("create: %v, channels %d, upstream posts %d", err, len(result.Channels), len(receiver.pushed))
	}
	const mapping = `{"accepted":"west-accepted","alias":"west-alias","common":"default-upstream"}`
	const verified = "accepted,alias,common"
	if !checkedEmptyModel.Load() {
		t.Fatal("expected a Converse check for the model with an empty response in the selected region")
	}
	ch := receiver.pushed[0]
	if ch.Key != key+"|us-west-2" || ch.Models != verified || ch.ModelMapping != mapping || result.Matches[0].Models != verified {
		t.Fatal("New API received the wrong signing region, models or mapping")
	}
	var stored models.Channel
	if err := db.First(&stored, result.Channels[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	spec := ParseSpec(stored.Spec)
	if spec.AWSBucket != "us" || spec.AWSRegion != "us-west-2" || spec.Models != verified || stored.ModelsUpload != verified ||
		spec.ModelMapping != mapping || !slices.Equal(spec.AWSVerifiedModels, ModelList(verified)) {
		t.Fatal("persisted channel does not describe the verified New API upload")
	}
	if spec.Key != "" || len(stored.KeySealed) > 0 || strings.Contains(string(stored.Spec), "fixture-only-secret") {
		t.Fatal("credential persisted in the local channel")
	}
	var placement models.ChannelPlacement
	if err := db.Where("channel_id = ?", stored.Id).First(&placement).Error; err != nil {
		t.Fatal(err)
	}
	var versions []models.BillingKeyVersion
	if json.Unmarshal(placement.BillingKeyHistory, &versions) != nil || len(versions) != 1 ||
		!slices.Equal(versions[0].Slots, []string{billingBox().BillingFingerprint(key)}) {
		t.Fatal("the local credential identity should use the AK/SK pair without the signing region")
	}
}
