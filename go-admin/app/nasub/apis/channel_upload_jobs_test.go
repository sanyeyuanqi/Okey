package apis

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/channels"
)

func TestUploadTaskAPIReadsOwnReceiptsWhenUploadsArePaused(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "")
	r, db := uploadAPIRouter(t, 9)
	r.Group("/api/v1/nasub", nasubmw.Audit()).POST("/channels", Channels{}.InsertChannel)
	if err := db.AutoMigrate(&models.ChannelUploadJob{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	supplyID := 11
	channel := models.Channel{Name: "original-upload-name", SupplyId: &supplyID, OwnerUserId: 200}
	channel.Id = 7
	if err := db.Create(&channel).Error; err != nil {
		t.Fatal(err)
	}
	done := models.ChannelUploadJob{OwnerID: 9, RequestID: "mine", Status: "succeeded", SubmittedAt: now,
		CategoryCode: "openai_gpt", KeyCount: 3, Label: "example",
		Result: json.RawMessage(`{"ids":[7],"label":"example","supply_id":11,"matches":[],"replayed":false,"deduped":2}`)}
	failed := models.ChannelUploadJob{OwnerID: 9, RequestID: "earlier", Status: "failed", SubmittedAt: now.Add(-time.Minute),
		ErrorCode: 503, ErrorText: "尚未开始区域检测。当前密钥未匹配该供应商已登记的 Bedrock 连接，IAM 绑定也暂不可用。请管理员检查连接配置后重试"}
	other := models.ChannelUploadJob{OwnerID: 200, RequestID: "other", Status: "pending", SubmittedAt: now}
	if err := db.Create(&[]models.ChannelUploadJob{done, failed, other}).Error; err != nil {
		t.Fatal(err)
	}
	read := func(query string, wantCode int) json.RawMessage {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/nasub/channels?"+query, nil))
		var env struct {
			Code int
			Data json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Code != wantCode {
			t.Fatalf("%s: %s", query, w.Body.String())
		}
		return env.Data
	}
	var job channels.UploadJobView
	if err := json.Unmarshal(read("upload_task=mine", 200), &job); err != nil || job.RequestID != done.RequestID ||
		!job.SubmittedAt.Equal(now) || job.Status != done.Status || job.CategoryCode != done.CategoryCode ||
		job.Label != done.Label || job.KeyCount != done.KeyCount || job.Result == nil || job.Result.SupplyID != 11 ||
		len(job.Result.IDs) != 1 || job.Result.IDs[0] != 7 || job.Result.Deduped != 2 ||
		len(job.ChannelNames) != 1 || job.ChannelNames[0] != channel.Name {
		t.Fatalf("receipt: %+v, %v", job, err)
	}
	var jobs []channels.UploadJobView
	if err := json.Unmarshal(read("upload_tasks=1", 200), &jobs); err != nil || len(jobs) != 2 ||
		jobs[0].RequestID != "mine" || jobs[1].RequestID != "earlier" || jobs[1].Status != "failed" ||
		jobs[1].ErrorCode != failed.ErrorCode || jobs[1].Error != failed.ErrorText || jobs[1].Result != nil ||
		jobs[0].PrecheckFailed || !jobs[1].PrecheckFailed ||
		len(jobs[0].ChannelNames) != 1 || jobs[0].ChannelNames[0] != channel.Name || jobs[1].ChannelNames == nil || len(jobs[1].ChannelNames) != 0 {
		t.Fatalf("task history: %+v, %v", jobs, err)
	}
	read("upload_task=other", 404) // even a full-data admin only sees their own uploads
	read("upload_task=missing", 404)
	for _, q := range []string{"upload_task=", "upload_tasks=0", "upload_task=mine&upload_task=other", "upload_task=mine&upload_tasks=1", "upload_tasks=1&async=1"} {
		read(q, 400)
	}
	var count int64
	if err := db.Model(&models.AuditLog{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("read-only polling generated %d audit records, %v", count, err)
	}
	read("async=1", 503)
	if err := db.Model(&models.AuditLog{}).Where("action = ? AND success = ?", "channel.create", false).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("rejected submission generated %d audit records, %v", count, err)
	}
}

func TestUploadTaskAPIModeValidationAndSyncCompatibility(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "true")
	r, db := uploadAPIRouter(t)
	pool := models.Pool{Name: "receiver", BaseUrl: "https://receiver.example", IntakeConfigured: true,
		AcceptNew: true, AcceptedCategories: []string{"openai_gpt"}}
	if err := db.Create(&pool).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query string
		body  string
		code  int
		want  string
	}{
		{"", `{"template_id":123}`, 400, "单模板"},
		{"?async=0", `{"template_id":123}`, 400, "单模板"},
		{"?async=1", `{"template_id":123}`, 400, "请求标识"},
		{"?async=1", `{"key":"` + strings.Repeat("x", 1<<20) + `"}`, 413, "大小限制"},
		{"?async=2", "{}", 400, "async"},
		{"?async=0&async=1", "{}", 400, "async"},
	} {
		req := httptest.NewRequest(http.MethodPost, "/channels"+tc.query, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		var env struct {
			Code int
			Msg  string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil || env.Code != tc.code || !strings.Contains(env.Msg, tc.want) {
			t.Fatalf("%s: %s", tc.query, w.Body.String())
		}
	}
}

func TestBackgroundUploadFailureRecordsSafeAudit(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "true")
	db := adminSubAPIDB(t)
	req := channels.CreateRequest{TemplateID: 7, Type: 1, Key: "dummy-sensitive-value", Mode: "dummy-sensitive-value"}
	cl := channels.Caller{UserID: 9, Username: "test"}
	ctx := audit.WithRequestInfo(context.Background(), audit.RequestInfo{
		ActorID: 9, Role: "admin", IP: "192.0.2.10", Method: http.MethodPost, Route: "/api/v1/nasub/channels",
	})
	if _, err := runUploadJob(audit.AcceptedJobContext(ctx, http.StatusOK), db, cl, req); err == nil {
		t.Fatal("expected invalid template")
	}
	rows, count, err := audit.Page(db, audit.PageQuery{WritesOnly: true, Route: "/nasub/channels", Method: "POST", Status: "200"})
	if err != nil || count != 1 || len(rows) != 1 || rows[0].Success || rows[0].ActorName != cl.Username ||
		rows[0].Action != "channel.create" || strings.Contains(string(rows[0].Detail), req.Key) {
		t.Fatalf("unexpected audit rows: %+v, %v", rows, err)
	}
	var fields audit.Detail
	if err := json.Unmarshal(rows[0].Detail, &fields); err != nil || fields["role"] != "admin" ||
		fields["ip"] != "192.0.2.10" || fields["business_status"] != float64(http.StatusBadRequest) {
		t.Fatalf("background failure metadata: %v, %v", fields, err)
	}
}

func TestBackgroundUploadResultAudit(t *testing.T) {
	db := adminSubAPIDB(t)
	cl := channels.Caller{UserID: 9, Username: "test"}
	ctx := audit.WithRequestInfo(context.Background(), audit.RequestInfo{
		ActorID: 9, Role: "admin", IP: "192.0.2.10", Method: http.MethodPost, Route: "/api/v1/nasub/channels",
	})
	jobCtx := audit.AcceptedJobContext(ctx, http.StatusOK)
	req := channels.CreateRequest{Type: 1, Key: "dummy-sensitive-value", Mode: "batch"}
	made := channels.CreateResult{SupplyID: 15, Channels: []channels.Created{{ID: 10005}}, Label: req.Key,
		Matches: []channels.MatchOutcome{{OK: true}, {Msg: req.Key}}}
	recordChannelCreation(jobCtx, db, cl, req, made)
	made.Replayed = true
	recordChannelCreation(jobCtx, db, cl, req, made)
	recordChannelCreation(jobCtx, db, cl, req, channels.CreateResult{})
	var rows []models.AuditLog
	if err := db.Order("id").Find(&rows).Error; err != nil || len(rows) != 3 {
		t.Fatalf("result audit rows: %d, %v", len(rows), err)
	}
	for i, row := range rows {
		var d audit.Detail
		if err := json.Unmarshal(row.Detail, &d); err != nil || strings.Contains(string(row.Detail), req.Key) ||
			d["role"] != "admin" || d["ip"] != "192.0.2.10" || d["http_method"] != http.MethodPost ||
			d["http_route"] != "/api/v1/nasub/channels" || d["http_status"] != float64(200) {
			t.Fatalf("unexpected metadata at row %d", i)
		}
		switch i {
		case 0:
			if !row.Success || row.TargetId != "10005" || d["count"] != float64(1) || d["failed"] != float64(1) {
				t.Errorf("partial success: %v", d)
			}
		case 1:
			if !row.Success || d["count"] != float64(0) || d["replayed"] != true || d["returned"] != float64(1) {
				t.Errorf("replay: %v", d)
			}
		case 2:
			if row.Success || d["count"] != float64(0) {
				t.Errorf("empty result must not claim a creation: %v", d)
			}
		}
	}
}
