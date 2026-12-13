package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
)

func uploadJobEnv(t *testing.T) *submissionEnv {
	t.Helper()
	env := seedSubmission(t, false, models.Template{Name: "receiver", ChannelType: 1, Models: "model-a"})
	if err := env.db.AutoMigrate(&models.ChannelUploadJob{}); err != nil {
		t.Fatal(err)
	}
	if err := env.db.Create(&models.TypeModels{ChannelType: 1, Models: "model-a"}).Error; err != nil {
		t.Fatal(err)
	}
	return env
}

func waitUploadStatus(t *testing.T, db *gorm.DB, actor int64, id, status string) UploadJobView {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		view, err := GetUploadJob(context.Background(), db, actor, id)
		if err != nil {
			t.Fatal(err)
		}
		if view.Status == status {
			return view
		}
		if view.Status == jobFailed && status != jobFailed {
			t.Fatalf("job unexpectedly failed: %+v", view)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("job %s did not reach %s", id, status)
	return UploadJobView{}
}

func TestUploadJobOwnStatusAndIdempotentExecution(t *testing.T) {
	env := uploadJobEnv(t)
	type privateKey struct{}
	info := audit.RequestInfo{ActorID: 7, IP: "192.0.2.18", Role: "admin", Method: http.MethodPost, Route: "/api/v1/nasub/channels"}
	request := audit.WithRequestInfo(context.WithValue(audit.TrackWrites(context.Background()), privateKey{}, "request-only"), info)
	ctx, cancel := context.WithTimeout(request, time.Minute)
	caller := Caller{UserID: 7, Username: "admin"}
	req := CreateRequest{RequestId: "async-01", Type: 1, CategoryCode: "openai_gpt", Key: "opaque-value-A\nopaque-value-B", Mode: "batch"}
	allowRun := make(chan struct{})
	var runs atomic.Int32
	runner := func(ctx context.Context, db *gorm.DB, caller Caller, req CreateRequest) (CreateResult, error) {
		attempt := runs.Add(1)
		select {
		case <-allowRun:
		case <-ctx.Done():
			return CreateResult{}, ctx.Err()
		}
		got, ok := audit.RequestInfoFrom(ctx)
		if attempt == 1 {
			want := info
			want.HTTPStatus = http.StatusOK
			deadline, limited := ctx.Deadline()
			if !ok || got != want || ctx.Value(privateKey{}) != nil || audit.TrackedWrites(ctx) != nil ||
				!limited || time.Until(deadline) < maxUploadJobRuntime-time.Minute {
				return CreateResult{}, fmt.Errorf("runner inherited unrelated request state or lost its audit metadata")
			}
		} else if ok {
			return CreateResult{}, fmt.Errorf("a retry inherited the previous attempt's metadata")
		}
		return Create(ctx, db, caller.UserID, caller.AllData && !caller.Supplier, req)
	}
	job, err := StartUploadJob(ctx, env.db, caller, req, runner)
	cancel()
	if original, ok := audit.RequestInfoFrom(ctx); !ok || original != info {
		t.Fatal("upload changed the submitting request metadata")
	}
	if err != nil || job.Status != jobPending || job.KeyCount != 2 {
		t.Fatalf("submit: %+v %v", job, err)
	}
	active := waitUploadStatus(t, env.db, 7, req.RequestId, jobRunning)
	if active.Result != nil || active.RequestID != req.RequestId || active.ChannelNames == nil || len(active.ChannelNames) != 0 {
		t.Fatalf("active: %+v", active)
	}
	// The runner is still blocked. An immediate shutdown must not lose the submission.
	events, n, err := audit.Page(env.db, audit.PageQuery{WritesOnly: true})
	if err != nil || n != 1 || len(events) != 1 || events[0].Action != "channel.upload_submit" ||
		events[0].TargetId != fmt.Sprint(job.JobID) || job.JobID <= 0 ||
		!strings.Contains(string(events[0].Detail), `"key_count":2`) || strings.Contains(string(events[0].Detail), "opaque-value") {
		t.Fatalf("invalid admission audit, count=%d, err=%v", n, err)
	}
	ctx = context.Background()
	if _, err := GetUploadJob(ctx, env.db, 8, req.RequestId); !isStatus(err, 404) {
		t.Fatalf("foreign status: %v", err)
	}
	if list, err := ListUploadJobs(ctx, env.db, 8); err != nil || len(list) != 0 {
		t.Fatalf("foreign list: %+v %v", list, err)
	}
	if got, err := StartUploadJob(ctx, env.db, caller, req, runner); err != nil || got.Status != jobRunning {
		t.Fatalf("deduplicate: %+v %v", got, err)
	}
	conflict := req
	conflict.Key = "different-value"
	if _, err := StartUploadJob(ctx, env.db, caller, conflict, runner); !isStatus(err, 409) {
		t.Fatalf("changed submission: %v", err)
	}
	close(allowRun)
	out := waitUploadStatus(t, env.db, 7, req.RequestId, jobSucceeded)
	if out.Result == nil || len(out.Result.IDs) != 1 || out.Result.SupplyID <= 0 || env.pushes() != 1 {
		t.Fatalf("receipt: %+v", out)
	}
	wantNames := []string{env.home.pushed[0].Channel.Name}
	if !slices.Equal(out.ChannelNames, wantNames) {
		t.Fatalf("finished upload names = %v, want %v", out.ChannelNames, wantNames)
	}
	if list, err := ListUploadJobs(ctx, env.db, 7); err != nil || len(list) != 1 || list[0].Result.SupplyID != out.Result.SupplyID ||
		!slices.Equal(list[0].ChannelNames, wantNames) {
		t.Fatalf("own list: %+v %v", list, err)
	}
	if got, err := StartUploadJob(ctx, env.db, caller, req, runner); err != nil || got.Status != jobSucceeded ||
		runs.Load() != 1 || !slices.Equal(got.ChannelNames, wantNames) {
		t.Fatalf("replay: %+v %v", got, err)
	}

	// A replica stopped after creating the supply but before saving the job
	// receipt. A retry with the original input must reconcile, not push twice.
	if err := env.db.Model(&models.ChannelUploadJob{}).Where("request_id = ?", req.RequestId).Updates(map[string]any{
		"status": jobRunning, "lease_until": time.Now().Add(-time.Minute).Unix(), "result": nil}).Error; err != nil {
		t.Fatal(err)
	}
	if got, err := GetUploadJob(ctx, env.db, 7, req.RequestId); err != nil || got.Status != jobFailed || got.ErrorCode != 503 || !got.Retryable {
		t.Fatalf("expired lease: %+v %v", got, err)
	}
	if _, err := StartUploadJob(ctx, env.db, caller, req, runner); err != nil {
		t.Fatal(err)
	}
	out = waitUploadStatus(t, env.db, 7, req.RequestId, jobSucceeded)
	if out.Result == nil || !out.Result.Replayed || env.pushes() != 1 || runs.Load() != 2 || !slices.Equal(out.ChannelNames, wantNames) {
		t.Fatalf("recovered: %+v", out)
	}
}

func TestUploadJobNamesRespectHistoricalReceiptMembership(t *testing.T) {
	env := uploadJobEnv(t)
	ctx := context.Background()
	one, two := 41, 42
	rows := []models.Channel{
		{SupplyId: &one, Name: "old-original", Label: "shared", OwnerUserId: 8},
		{SupplyId: &one, Name: "old-second", Label: "shared", OwnerUserId: 8},
		{SupplyId: &one, Name: "old-refill", Label: "shared", OwnerUserId: 8},
		{SupplyId: &two, Name: "other-owners-channel", Label: "shared", OwnerUserId: 9},
		{SupplyId: &one, Name: "Okey-pasted-credential-fingerprint", Label: "Okey-pasted-credential", OwnerUserId: 8},
	}
	if err := env.db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	// Uploading for a supplier makes the job caller and channel owner different.
	addJob := func(owner int64, id string, supply int, ids ...int) {
		t.Helper()
		raw, err := json.Marshal(UploadReceipt{SupplyID: supply, IDs: ids, Matches: []MatchOutcome{{OK: true}, {OK: false}}})
		if err != nil {
			t.Fatal(err)
		}
		row := models.ChannelUploadJob{OwnerID: owner, RequestID: id, SubmittedAt: time.Now().UTC(),
			Status: jobSucceeded, Label: "shared", Result: raw}
		if id == "redacted" {
			row.Label = "••••"
		}
		if err := env.db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	addJob(7, "first", one, rows[1].Id, rows[0].Id, rows[3].Id)
	addJob(7, "refill", one, rows[2].Id)
	addJob(8, "foreign", two, rows[3].Id)
	addJob(7, "redacted", one, rows[4].Id)
	if err := env.db.Delete(&rows[0]).Error; err != nil {
		t.Fatal(err)
	}
	jobs, err := ListUploadJobs(ctx, env.db, 7)
	if err != nil || len(jobs) != 3 {
		t.Fatalf("own job history: %+v %v", jobs, err)
	}
	wantNames := map[string][]string{"first": {"old-original", "old-second"}, "refill": {"old-refill"}, "redacted": {"Okey-••••-fingerprint"}}
	for _, job := range jobs {
		if !slices.Equal(job.ChannelNames, wantNames[job.RequestID]) {
			t.Errorf("job %s names = %v, want %v", job.RequestID, job.ChannelNames, wantNames[job.RequestID])
		}
	}
	if _, err := GetUploadJob(ctx, env.db, 7, "foreign"); !isStatus(err, 404) {
		t.Fatalf("foreign job lookup = %v", err)
	}
}

func TestUploadJobFailuresDoNotRetainCredentials(t *testing.T) {
	env := uploadJobEnv(t)
	caller := Caller{UserID: 7}
	ctx := context.Background()
	req := CreateRequest{RequestId: "redaction", Type: 1, Mode: "single", Key: "azure-resource|opaque-sensitive-value|2024-01", Proxy: "socks5://relay:private-pass@example.test:123"}
	reject := func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error) {
		return CreateResult{}, errf(502, "站点拒绝 opaque-sensitive-value / private-pass")
	}
	if _, err := StartUploadJob(ctx, env.db, caller, req, reject); err != nil {
		t.Fatal(err)
	}
	out := waitUploadStatus(t, env.db, 7, req.RequestId, jobFailed)
	if out.ErrorCode != 502 || out.PrecheckFailed || out.Result != nil || !strings.Contains(out.Error, "站点拒绝") {
		t.Fatalf("failure: %+v", out)
	}
	clean := func() {
		var row models.ChannelUploadJob
		if err := env.db.First(&row).Error; err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(row)
		for _, secret := range []string{"opaque-sensitive-value", "private-pass", "relay:"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("credential persisted in job metadata")
			}
		}
	}
	clean()
	partial := func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error) {
		return CreateResult{Channels: []Created{{ID: 1}}, Matches: []MatchOutcome{{OK: true}, {Msg: "opaque-sensitive-value / private-pass"}}}, nil
	}
	if _, err := StartUploadJob(ctx, env.db, caller, req, partial); err != nil {
		t.Fatal(err)
	}
	out = waitUploadStatus(t, env.db, 7, req.RequestId, jobSucceeded)
	if out.Result == nil || len(out.Result.Matches) != 2 || out.Result.Matches[0].OK != true || out.PrecheckFailed {
		t.Fatalf("partial receipt: %+v", out)
	}
	clean()
}

func TestUploadJobPrecheckStatusSurvivesReloadAndResetsOnRetry(t *testing.T) {
	env := uploadJobEnv(t)
	ctx := context.Background()
	caller := Caller{UserID: 7}
	req := CreateRequest{RequestId: "precheck-retry", Type: 1, Mode: "single", Key: "example-key"}
	reject := func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error) {
		return CreateResult{}, markUploadPrecheckError(errf(503, "temporarily unavailable"))
	}
	if _, err := StartUploadJob(ctx, env.db, caller, req, reject); err != nil {
		t.Fatal(err)
	}
	out := waitUploadStatus(t, env.db, caller.UserID, req.RequestId, jobFailed)
	if !out.PrecheckFailed || !out.Retryable || out.Result != nil {
		t.Fatalf("failed precheck: %+v", out)
	}
	if list, err := ListUploadJobs(ctx, env.db, caller.UserID); err != nil || len(list) != 1 || !list[0].PrecheckFailed {
		t.Fatalf("reloaded jobs: %+v %v", list, err)
	}
	accept := func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error) {
		return CreateResult{Matches: []MatchOutcome{{OK: true}}}, nil
	}
	pending, err := StartUploadJob(ctx, env.db, caller, req, accept)
	if err != nil || pending.Status != jobPending || pending.PrecheckFailed {
		t.Fatalf("retry: %+v %v", pending, err)
	}
	if out = waitUploadStatus(t, env.db, caller.UserID, req.RequestId, jobSucceeded); out.PrecheckFailed {
		t.Fatalf("successful retry: %+v", out)
	}
}

func TestUploadJobPartialReceiptShowsPrecheckFailure(t *testing.T) {
	env := uploadJobEnv(t)
	caller := Caller{UserID: 7}
	req := CreateRequest{RequestId: "precheck-partial", Type: 1, Mode: "batch", Key: "example-A\nexample-B"}
	partial := func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error) {
		return CreateResult{Matches: []MatchOutcome{{OK: true}, {KeyIndex: 2, PrecheckFailed: true}}}, nil
	}
	if _, err := StartUploadJob(context.Background(), env.db, caller, req, partial); err != nil {
		t.Fatal(err)
	}
	out := waitUploadStatus(t, env.db, caller.UserID, req.RequestId, jobSucceeded)
	if !out.PrecheckFailed || out.Result == nil || !out.Result.Matches[1].PrecheckFailed {
		t.Fatalf("partial receipt: %+v", out)
	}
}

func TestRetainedMixedUploadFailureShowsUploadStage(t *testing.T) {
	row := models.ChannelUploadJob{Status: jobFailed, Result: json.RawMessage(`{"precheck_failed":true}`),
		ErrorText: "全部命中推送失败：模板一：AWS eu 分组没有验证通过的已配置映射模型；模板二：new-api 暂时不可用"}
	view, err := uploadJobView(row, time.Now())
	if err != nil || view.PrecheckFailed || view.Status != jobFailed {
		t.Fatalf("retained mixed failure: %+v, %v", view, err)
	}
	row.ErrorText = "全部命中推送失败：模板二：AWS 分组 us 已停用或已移除签名区域 us-west-2，请按当前配置重试"
	view, err = uploadJobView(row, time.Now())
	if err != nil || !view.PrecheckFailed {
		t.Fatalf("retained regional precheck: %+v, %v", view, err)
	}
}

func TestUploadJobCapacityAndRetention(t *testing.T) {
	env := uploadJobEnv(t)
	ctx := context.Background()
	caller := Caller{UserID: 7}
	req := CreateRequest{RequestId: "new-request", Type: 1, Key: "opaque"}
	// Model an already-full admission queue, without holding 32 test secrets.
	for range cap(uploadAdmissions) {
		uploadAdmissions <- struct{}{}
	}
	_, err := StartUploadJob(ctx, env.db, caller, req, nil)
	for range cap(uploadAdmissions) {
		<-uploadAdmissions
	}
	if !isStatus(err, 429) {
		t.Fatalf("full queue: %v", err)
	}
	if _, err := GetUploadJob(ctx, env.db, 7, req.RequestId); !isStatus(err, 404) {
		t.Fatalf("rejected job persisted: %v", err)
	}
	old := models.ChannelUploadJob{OwnerID: 7, RequestID: "expired", SubmittedAt: time.Now().UTC().Add(-25 * time.Hour), Status: jobSucceeded}
	if err := env.db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := GetUploadJob(ctx, env.db, 7, old.RequestID); !isStatus(err, 404) {
		t.Fatalf("expired status: %v", err)
	}
	if entries, err := ListUploadJobs(ctx, env.db, 7); err != nil || len(entries) != 0 {
		t.Fatalf("expired list: %+v %v", entries, err)
	}
	if _, err := StartUploadJob(ctx, env.db, caller, req, func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error) { panic("sensitive panic") }); err != nil {
		t.Fatal(err)
	}
	out := waitUploadStatus(t, env.db, 7, req.RequestId, jobFailed)
	if strings.Contains(out.Error, "sensitive") || out.ErrorCode != 500 {
		t.Fatalf("panic: %+v", out)
	}
	var count int64
	if err := env.db.Model(&models.ChannelUploadJob{}).Where("id = ?", old.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("expired metadata: count %d, %v", count, err)
	}
}

func TestUploadAdmissionRollsBackWithAuditFailure(t *testing.T) {
	env := uploadJobEnv(t)
	if err := env.db.Exec("CREATE TRIGGER block_admission_audit BEFORE INSERT ON nasub_audit_log BEGIN SELECT RAISE(ABORT, 'test write error'); END").Error; err != nil {
		t.Fatal(err)
	}
	req := CreateRequest{Type: 1, RequestId: "admission-rollback", Key: "test-value"}
	_, err := StartUploadJob(context.Background(), env.db, Caller{UserID: 7, Username: "tester"}, req, nil)
	if err == nil || !strings.Contains(err.Error(), "test write error") {
		t.Fatalf("expected blocked audit: %v", err)
	}
	var count int64
	if err := env.db.Model(&models.ChannelUploadJob{}).Where("request_id = ?", req.RequestId).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("job persisted without an audit: %d, %v", count, err)
	}
}

func TestInterruptedUploadAudit(t *testing.T) {
	caller := Caller{UserID: 7, Username: "operator"}
	info := audit.RequestInfo{ActorID: 7, Role: "admin", IP: "192.0.2.18", Method: http.MethodPost, Route: "/api/v1/nasub/channels"}
	ctx := audit.AcceptedJobContext(audit.WithRequestInfo(context.Background(), info), http.StatusOK)
	for _, tc := range []struct {
		name string
		code int
	}{
		{"panic", http.StatusInternalServerError},
		{"expired", http.StatusServiceUnavailable},
		{"superseded", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := uploadJobEnv(t)
			now := time.Now()
			row := models.ChannelUploadJob{OwnerID: 7, RequestID: tc.name, Status: jobPending, RunToken: "current",
				SubmittedAt: now, LeaseUntil: now.Add(time.Minute).Unix()}
			if tc.name == "expired" {
				row.LeaseUntil = now.Add(-time.Minute).Unix()
			}
			if err := env.db.Create(&row).Error; err != nil {
				t.Fatal(err)
			}
			if tc.name == "superseded" {
				row.RunToken = "previous"
			}
			req := CreateRequest{RequestId: tc.name, Type: 1, Key: "must-not-enter-audit"}
			uploadAdmissions <- struct{}{}
			executeUploadJob(ctx, env.db, caller, req, row, func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error) {
				if tc.name != "panic" {
					t.Fatal("runner started without a lease")
				}
				panic(req.Key)
			})
			var rows []models.AuditLog
			if err := env.db.Find(&rows).Error; err != nil {
				t.Fatal(err)
			}
			if tc.code == 0 {
				if len(rows) != 0 {
					t.Fatal("stale executor wrote an audit event")
				}
				return
			}
			if len(rows) != 1 || rows[0].Success || rows[0].ActorName != caller.Username ||
				rows[0].Action != "channel.create" || strings.Contains(string(rows[0].Detail), req.Key) {
				t.Fatal("missing, duplicated or unsafe interruption audit")
			}
			var fields audit.Detail
			if err := json.Unmarshal(rows[0].Detail, &fields); err != nil || fields["http_status"] != float64(200) ||
				fields["business_status"] != float64(tc.code) || fields["ip"] != info.IP || fields["role"] != info.Role ||
				fields["http_method"] != info.Method || fields["http_route"] != info.Route {
				t.Fatalf("interruption metadata: %v, %v", fields, err)
			}
		})
	}
}

func TestQueuedUploadJobsRespectExecutionLimit(t *testing.T) {
	env := uploadJobEnv(t)
	ctx := context.Background()
	caller := Caller{UserID: 7}
	entered := make(chan struct{}, cap(uploadExecutors)+1)
	release := make(chan struct{})
	var active, peak atomic.Int32
	runner := func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for previous := peak.Load(); n > previous && !peak.CompareAndSwap(previous, n); previous = peak.Load() {
		}
		entered <- struct{}{}
		<-release
		return CreateResult{}, nil
	}
	ids := make([]string, cap(uploadExecutors)+1)
	for i := range ids {
		ids[i] = fmt.Sprintf("queued-%d", i)
		if _, err := StartUploadJob(ctx, env.db, caller, CreateRequest{Type: 1, Key: "opaque", RequestId: ids[i]}, runner); err != nil {
			close(release)
			t.Fatal(err)
		}
	}
	for range cap(uploadExecutors) {
		select {
		case <-entered:
		case <-time.After(4 * time.Second):
			close(release)
			t.Fatal("workers did not start")
		}
	}
	jobs, err := ListUploadJobs(ctx, env.db, caller.UserID)
	close(release)
	if err != nil {
		t.Fatal(err)
	}
	pending := 0
	for _, job := range jobs {
		if job.Status == jobPending {
			pending++
		}
	}
	for _, id := range ids {
		waitUploadStatus(t, env.db, caller.UserID, id, jobSucceeded)
	}
	if pending != 1 || peak.Load() != int32(cap(uploadExecutors)) {
		t.Fatalf("pending %d simultaneous %d", pending, peak.Load())
	}
}
