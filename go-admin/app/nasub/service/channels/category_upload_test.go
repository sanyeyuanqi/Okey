package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

func TestCategoryUploadSelectionRedirectsAndIdentity(t *testing.T) {
	env := seedSubmission(t, false, models.Template{
		Name: "site", ChannelType: 1, Models: "retired,b,a,other", GroupName: "default,svip",
		Extra: &models.TemplateExtra{Tag: "site-tag", ModelMapping: `{"a":"template/a","other":"template/other"}`},
	})
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "a,b,retired", Disabled: "retired"}).Error; err != nil {
		t.Fatal(err)
	}
	const code = "openai_gpt"
	if err := env.db.Create(&models.CategoryModelMappings{CategoryCode: code, Mappings: `{"a":"up/a","b":"up/b","extra":"up/extra"}`}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	req := CreateRequest{CategoryCode: code, Type: 1, Key: "first-key", Mode: "single", RequestId: "1781568000000-abc"}
	result, err := Create(ctx, env.db, 7, false, req)
	if err != nil {
		t.Fatal(err)
	}
	ch := env.home.pushed[0].Channel
	stamp := time.UnixMilli(1781568000000).Format("20060102-150405")
	if !regexp.MustCompile("^auto-"+stamp+"-[a-z0-9]{6}$").MatchString(result.Label) || ch.Name != fmt.Sprintf("Okey-openai_gpt-%d", result.Channels[0].ID) ||
		ch.Tag != "site-tag" || ch.Group != "default,svip" || ch.Models != "b,a" || ch.ModelMapping != `{"a":"up/a","b":"up/b"}` {
		t.Fatalf("unexpected upload label %q / models %q / redirects %q / remote group %q", result.Label, ch.Models, ch.ModelMapping, ch.Group)
	}
	if replay, err := Create(ctx, env.db, 7, false, req); err != nil || !replay.Replayed || replay.Label != result.Label || len(env.home.pushed) != 1 {
		t.Fatalf("auto-label replay: %+v %v", replay, err)
	}
	req.Label, req.Models, req.RequestId = "共享标签", "b", "1781568000000-def"
	const wantTag = "共享标签"
	first, err := Create(ctx, env.db, 7, false, req)
	if err != nil || first.Label != wantTag {
		t.Fatalf("first explicit label: %+v %v", first, err)
	}
	if replay, err := Create(ctx, env.db, 7, false, req); err != nil || !replay.Replayed || replay.SupplyID != first.SupplyID || replay.Label != wantTag || len(env.home.pushed) != 2 {
		t.Fatalf("explicit-label replay: %+v %v", replay, err)
	}
	req.RequestId, req.Key, req.Label = "1781568000000-ghi", "second-key", wantTag
	if _, err := Create(ctx, env.db, 7, false, req); !isStatus(err, 400) || !isUploadPrecheckError(err) || len(env.home.pushed) != 2 {
		t.Fatalf("duplicate explicit label: %v, pushes %d", err, len(env.home.pushed))
	}
	req.Label = "新批次"
	second, err := Create(ctx, env.db, 7, false, req)
	if err != nil || second.SupplyID == first.SupplyID || second.Label != "新批次" || len(env.home.pushed) != 3 {
		t.Fatalf("second explicit label: %+v %v", second, err)
	}
	one, two := env.home.pushed[1].Channel, env.home.pushed[2].Channel
	if one.Tag != "site-tag" || two.Tag != "site-tag" || one.Name != fmt.Sprintf("Okey-openai_gpt-%d", first.Channels[0].ID) || two.Name != fmt.Sprintf("Okey-openai_gpt-%d", second.Channels[0].ID) {
		t.Fatalf("unexpected remote tags and names: (%q, %q), (%q, %q)", one.Tag, one.Name, two.Tag, two.Name)
	}
	if one.Name == two.Name || one.Remark == two.Remark || two.Models != "b" || two.ModelMapping != `{"b":"up/b"}` || one.Group != ch.Group || two.Group != ch.Group {
		t.Fatal("new batches must preserve distinct placements, selected models and the configured routing group")
	}
	req.Key = "different-key"
	if _, err := Create(ctx, env.db, 7, false, req); err == nil {
		t.Fatal("different key reused the previous request identity")
	}
	if err := env.db.Model(&models.CategoryModelMappings{}).Where("category_code = ?", code).Update("mappings", "not-json").Error; err != nil {
		t.Fatal(err)
	}
	req.RequestId, req.Models = "1781568000000-jkl", "retired"
	if _, err := Create(ctx, env.db, 7, false, req); err == nil || !strings.Contains(err.Error(), "启用名单") || len(env.home.pushed) != 3 {
		t.Fatalf("stale selection must fail before mapping lookup or push: %v", err)
	}
}

func TestConcurrentCategoryUploadsRequireNewOwnerLabel(t *testing.T) {
	env := uploadJobEnv(t)
	ctx := t.Context()
	start, results := make(chan struct{}), make(chan error, 2)
	for i, label := range []string{" 并发 ", "Okey-并发"} {
		req := CreateRequest{Type: 1, CategoryCode: "openai_gpt", Label: label, Key: fmt.Sprintf("sample-%d", i), RequestId: fmt.Sprintf("batch-%d", i)}
		go func() {
			<-start
			_, err := Create(ctx, env.db, 7, false, req)
			results <- err
		}()
	}
	close(start)
	var successes, duplicates int
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			successes++
		case isStatus(err, 400) && isUploadPrecheckError(err) && strings.Contains(err.Error(), "标签"):
			duplicates++
		default:
			t.Fatalf("unexpected create result: %v", err)
		}
	}
	if successes != 1 || duplicates != 1 || env.pushes() != 1 {
		t.Fatalf("successes %d, duplicates %d, upstream writes %d", successes, duplicates, env.pushes())
	}
	// Older unprefixed labels and already-duplicated batches stay readable.
	for range 2 {
		if err := env.db.Create(&models.Supply{OwnerUserId: 7, Label: "旧批次"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	req := CreateRequest{Type: 1, CategoryCode: "openai_gpt", Label: "旧批次", Key: "sample-key", RequestId: "next-batch"}
	if _, err := StartUploadJob(ctx, env.db, Caller{UserID: 7}, req, nil); !isStatus(err, 400) || !strings.Contains(err.Error(), "请填写新标签") {
		t.Fatalf("existing label should be rejected before enqueue: %v", err)
	}
	var jobs int64
	if err := env.db.Model(&models.ChannelUploadJob{}).Count(&jobs).Error; err != nil || jobs != 0 {
		t.Fatalf("unexpected queued jobs %d, err %v", jobs, err)
	}
	if result, err := Create(ctx, env.db, 8, false, req); err != nil || result.Label != "旧批次" {
		t.Fatalf("other owner's label: %+v, %v", result, err)
	}
}

func TestOpaqueCategoryRequestRecoversOriginalTagAfterRemoteWrite(t *testing.T) {
	t.Run("original uploader", func(t *testing.T) { checkOpaqueCategoryRecovery(t, "") })
	t.Run("Okey uploader", func(t *testing.T) { checkOpaqueCategoryRecovery(t, "Okey-") })
}

func TestUploadRemembersSelectedPlatformForSharedFormat(t *testing.T) {
	env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: 1, Models: "a"})
	db := env.db
	if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.TypeModels{ChannelType: 1, Models: "a"}).Error; err != nil {
		t.Fatal(err)
	}
	platforms := []models.ModelPlatform{{Name: "Platform A"}, {Name: "Platform B"}}
	if err := db.Create(&platforms).Error; err != nil {
		t.Fatal(err)
	}
	for _, platform := range platforms {
		if err := db.Create(&models.ModelPlatformCategory{PlatformID: platform.ID, Code: "openai"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx := context.Background()
	req := CreateRequest{Type: 1, CategoryCode: "openai_gpt", Key: "sample-key", Mode: "single", RequestId: "shared-platform"}
	req.UploadPlatformID = platforms[1].ID
	result, err := Create(ctx, db, 7, false, req)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := firstUploadSpec(ctx, db, result.SupplyID)
	if err != nil || spec.UploadPlatformID != platforms[1].ID || spec.UploadCategory != req.CategoryCode {
		t.Fatalf("expected selected platform and format, got %d / %s, err %v", spec.UploadPlatformID, spec.UploadCategory, err)
	}
	if err := db.Model(&platforms[1]).Update("disabled", true).Error; err != nil {
		t.Fatal(err)
	}
	if replay, err := Create(ctx, db, 7, false, req); err != nil || !replay.Replayed {
		t.Fatalf("replay after platform disabled: %+v, %v", replay, err)
	}
	req.UploadPlatformID = platforms[0].ID
	if _, err := Create(ctx, db, 7, false, req); !isStatus(err, 409) {
		t.Fatalf("reused request with a different platform: %v", err)
	}
	req.RequestId = "fresh-request"
	for _, id := range []int{platforms[1].ID, -1, platforms[1].ID + 100} {
		req.UploadPlatformID = id
		if _, err := Create(ctx, db, 7, false, req); !isStatus(err, 400) {
			t.Fatalf("invalid or disabled platform %d: %v", id, err)
		}
	}
	if len(env.home.pushed) != 1 {
		t.Fatalf("unexpected number of upstream uploads: %d", len(env.home.pushed))
	}
}

func checkOpaqueCategoryRecovery(t *testing.T, prefix string) {
	t.Helper()
	env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: 1, Models: "a"})
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "a"}).Error; err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	req := CreateRequest{Type: 1, CategoryCode: "openai_gpt", Mode: "single", RequestId: "a3aa246b-fc67-4510-a3b9-8da4713f4764", Key: "example-key"}
	owner := Owner{UserID: 7, AdminID: 7}
	identity, err := requestBatchLabel(req, owner, "auto", splitUploadKeys("single", req.Key))
	if err != nil {
		t.Fatal(err)
	}
	templates, err := EnabledTemplates(ctx, env.db, req.Type)
	if err != nil || len(templates) != 1 {
		t.Fatalf("templates %+v %v", templates, err)
	}
	name, _ := placementIdentity(identity, owner, matchedHit{tpl: templates[0]}, 0)
	before := prefix + "auto-20260615-120000-a123bc"
	env.home.rows = append(env.home.rows, newapi.ListedChannel{Channel: newapi.Channel{ID: 105, Type: 1, Name: prefix + name, Tag: &before, Status: 1, Models: "a"}})
	result, err := Create(ctx, env.db, 7, false, req)
	if err != nil || result.Label != before || len(env.home.pushed) != 0 || len(result.Channels) != 1 {
		t.Fatalf("did not adopt original tag: %+v %v", result, err)
	}
	var ch models.Channel
	if err := env.db.First(&ch, result.Channels[0].ID).Error; err != nil || ch.Name != prefix+name || ch.Label != before || ParseSpec(ch.Spec).Tag != before {
		t.Fatalf("recovered channel name %q, label %q, err %v", ch.Name, ch.Label, err)
	}
}

func TestBedrockCategoryReplaysOriginalAggregateMode(t *testing.T) {
	const first = "ABSKfixture-first"
	const second = "ABSKfixture-second"
	registerBedrockTestConnections(t, first, second)
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	http.DefaultTransport = localBedrockHandler{http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/model/profile/converse" || r.URL.Hostname() != "bedrock-runtime.us-east-1.amazonaws.com" {
			t.Error("unexpected regional model check")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, bedrockAssistantReply)
	})}

	for _, scenario := range []string{"interrupted historical batch", "explicit aggregate"} {
		t.Run(scenario, func(t *testing.T) {
			env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: typeAWS, Models: "model"})
			db := env.db
			if err := db.AutoMigrate(&models.ChannelUploadJob{}, &models.AWSRegionBucket{}, &models.AWSModelRedirect{}); err != nil {
				t.Fatal(err)
			}
			for _, row := range []any{
				&models.TypeModels{ChannelType: typeAWS, Models: "model"},
				&models.AWSRegionBucket{Code: "us", Enabled: true, Regions: []string{"us-east-1"}},
				&models.AWSModelRedirect{Code: "us", Mappings: map[string]string{"model": "profile"}},
			} {
				if err := db.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			ctx := context.Background()
			req := CreateRequest{Type: typeAWS, CategoryCode: "aws_bedrock", Key: first + "\n" + second,
				Mode: "multi_to_single", RequestId: "bedrock-mode-replay"}
			historical := scenario == "interrupted historical batch"
			if historical {
				req.Mode = "batch"
				encoded, err := json.Marshal(req)
				if err != nil {
					t.Fatal(err)
				}
				job := models.ChannelUploadJob{OwnerID: 7, RequestID: req.RequestId, Status: jobRunning,
					RunToken: "old-run", SubmittedAt: time.Now().UTC(), LeaseUntil: time.Now().Add(-time.Minute).Unix(),
					KeyCount: 2, Fingerprint: billingBox().BillingFingerprint("upload-job-v1\x00" + string(encoded))}
				if err := db.Create(&job).Error; err != nil {
					t.Fatal(err)
				}
			}
			if _, err := StartUploadJob(ctx, db, Caller{UserID: 7}, req, func(ctx context.Context, db *gorm.DB, c Caller, r CreateRequest) (CreateResult, error) {
				return Create(ctx, db, c.UserID, false, r)
			}); err != nil {
				t.Fatal(err)
			}
			job := waitUploadStatus(t, db, 7, req.RequestId, jobSucceeded)
			if job.Result == nil || len(job.Result.IDs) != 1 || len(env.home.pushed) != 1 ||
				env.home.pushed[0].Mode != "multi_to_single" || env.home.pushed[0].MultiKeyMode != "random" {
				t.Fatal("expected one aggregate channel from the upload job")
			}
			result, err := Create(ctx, db, 7, false, req)
			if err != nil || !result.Replayed || result.SupplyID != job.Result.SupplyID {
				t.Fatalf("original request must replay its committed aggregate: %v", err)
			}
			if historical {
				req.Key = second + "\n" + first
			} else {
				req.Mode = "batch"
			}
			if _, err := Create(ctx, db, 7, false, req); !isStatus(err, 409) || len(env.home.pushed) != 1 {
				t.Fatalf("a changed submission must conflict with the committed aggregate: %v", err)
			}
		})
	}
}
