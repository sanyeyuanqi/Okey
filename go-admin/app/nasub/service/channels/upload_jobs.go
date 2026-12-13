package channels

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

type UploadReceipt struct {
	IDs      []int          `json:"ids"`
	Label    string         `json:"label"`
	SupplyID int            `json:"supply_id"`
	Matches  []MatchOutcome `json:"matches"`
	Replayed bool           `json:"replayed"`
	Deduped  int            `json:"deduped"`
}

func NewUploadReceipt(made CreateResult) UploadReceipt {
	ids := make([]int, len(made.Channels))
	for i, ch := range made.Channels {
		ids[i] = ch.ID
	}
	return UploadReceipt{IDs: ids, Label: made.Label, SupplyID: made.SupplyID, Matches: slices.Clone(made.Matches), Replayed: made.Replayed, Deduped: made.Deduped}
}

type UploadJobView struct {
	JobID          int64          `json:"-"`
	RequestID      string         `json:"request_id"`
	Status         string         `json:"status"`
	SubmittedAt    time.Time      `json:"submitted_at"`
	CategoryCode   string         `json:"category_code"`
	Label          string         `json:"label"`
	ChannelNames   []string       `json:"channel_names"`
	KeyCount       int            `json:"key_count"`
	Result         *UploadReceipt `json:"result,omitempty"`
	Error          string         `json:"error,omitempty"`
	ErrorCode      int            `json:"error_code,omitempty"`
	PrecheckFailed bool           `json:"precheck_failed,omitempty"`
	Retryable      bool           `json:"retryable"`
}

// Failed jobs store the failure stage in the same JSON column that holds
// the receipt of a completed job. Older failed rows have no such metadata.
type uploadJobFailure struct {
	PrecheckFailed bool `json:"precheck_failed"`
}

type UploadJobRunner func(context.Context, *gorm.DB, Caller, CreateRequest) (CreateResult, error)

const (
	jobPending           = "pending"
	jobRunning           = "running"
	jobSucceeded         = "succeeded"
	jobFailed            = "failed"
	uploadJobRetention   = 24 * time.Hour
	maxQueueWait         = 2 * time.Minute
	uploadJobLease       = 90 * time.Second
	maxUploadJobRuntime  = 30 * time.Minute
	expiredUploadMessage = "上传任务已中断，请使用原请求标识和密钥重试，以核对已上传的渠道"
)

// Only the process that accepted a job holds its credentials, up to the
// runner returning. Queued and executing jobs share the admission limit.
var uploadAdmissions = make(chan struct{}, 32)
var uploadExecutors = make(chan struct{}, 4)

// The same request may currently hold a cross-replica upload lock (409),
// or the upstream may ask us to retry. Keep its original idempotency key.
var retryableUploadStatuses = []int{http.StatusRequestTimeout, http.StatusConflict, http.StatusTooManyRequests}

func uploadJobRetryable(code int) bool {
	return code >= 500 || slices.Contains(retryableUploadStatuses, code)
}

func uploadJobFailureDetails(err error) (int, string) {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return http.StatusServiceUnavailable, expiredUploadMessage
	}
	var ce *connection.Error
	if errors.As(err, &ce) {
		return ce.Status, ce.Msg
	}
	return http.StatusInternalServerError, "上传未完成，请使用原请求标识重试"
}

// AuditUploadFailure uses the receipt's code but never its provider message.
func AuditUploadFailure(ctx context.Context, db *gorm.DB, caller Caller, channelType int, err error) {
	code, _ := uploadJobFailureDetails(err)
	recordUploadFailure(ctx, db, caller, channelType, code)
}

func recordUploadFailure(ctx context.Context, db *gorm.DB, caller Caller, channelType, code int) {
	detail := audit.Detail{"type": channelType, "business_status": code}
	if id := UploadAuditJobID(ctx); id > 0 {
		detail["job_id"] = id
	}
	if err := audit.Write(ctx, db, audit.Record{
		ActorID: int(caller.UserID), ActorName: caller.Username,
		Action: "channel.create", Target: "channel", Success: false,
		Detail: detail,
	}); err != nil {
		log.Printf("audit: upload failure event could not be saved for job %d: %v", UploadAuditJobID(ctx), err)
	}
}

func uploadJobView(row models.ChannelUploadJob, now time.Time) (UploadJobView, error) {
	view := UploadJobView{JobID: row.ID, RequestID: row.RequestID, Status: row.Status, SubmittedAt: row.SubmittedAt,
		CategoryCode: row.CategoryCode, Label: row.Label, ChannelNames: []string{}, KeyCount: row.KeyCount, Error: row.ErrorText, ErrorCode: row.ErrorCode}
	if (row.Status == jobPending || row.Status == jobRunning) && row.LeaseUntil <= now.Unix() {
		view.Status, view.Error, view.ErrorCode = jobFailed, expiredUploadMessage, http.StatusServiceUnavailable
	}
	view.Retryable = view.Status == jobFailed && uploadJobRetryable(view.ErrorCode)
	if row.Status == jobFailed {
		if len(row.Result) == 0 {
			view.PrecheckFailed = legacyUploadPrecheckFailed(row.ErrorText)
		} else {
			var failure uploadJobFailure
			if err := json.Unmarshal(row.Result, &failure); err != nil {
				return UploadJobView{}, err
			}
			view.PrecheckFailed = failure.PrecheckFailed && !legacyAggregateReachedUpload(row.ErrorText)
		}
	}
	if row.Status == jobSucceeded && len(row.Result) > 0 {
		var result UploadReceipt
		if err := json.Unmarshal(row.Result, &result); err != nil {
			return UploadJobView{}, err
		}
		view.Result = &result
		view.PrecheckFailed = slices.ContainsFunc(result.Matches, func(match MatchOutcome) bool {
			return !match.OK && match.PrecheckFailed
		})
	}
	return view, nil
}

func findUploadJob(ctx context.Context, db *gorm.DB, owner int64, requestID string) (models.ChannelUploadJob, error) {
	var row models.ChannelUploadJob
	err := db.WithContext(ctx).Where("owner_id = ? AND request_id = ? AND submitted_at >= ?", owner, requestID, time.Now().UTC().Add(-uploadJobRetention)).Take(&row).Error
	return row, err
}

// A job's receipt identifies the channels it actually created (or replayed).
// Historical jobs can share labels, and refills add channels to the same supply.
func loadUploadJobNames(ctx context.Context, db *gorm.DB, views []UploadJobView) error {
	var supplyIDs []int
	jobsByChannel := make(map[int][]int)
	for i, view := range views {
		result := view.Result
		if view.Status != jobSucceeded || result == nil || result.SupplyID <= 0 || len(result.IDs) == 0 {
			continue
		}
		supplyIDs = append(supplyIDs, result.SupplyID)
		for _, id := range result.IDs {
			jobsByChannel[id] = append(jobsByChannel[id], i)
		}
	}
	if len(supplyIDs) == 0 {
		return nil
	}
	var rows []struct {
		ID, SupplyID int
		Name, Label  string
	}
	// At most one indexed supply ID per visible job, even for large uploads.
	// Soft-deleted channels still belong to the historical upload receipt.
	if err := db.WithContext(ctx).Unscoped().Model(&models.Channel{}).Select("id, supply_id, name, label").
		Where("supply_id IN ?", supplyIDs).Order("id").Scan(&rows).Error; err != nil {
		return err
	}
	for _, ch := range rows {
		for _, i := range jobsByChannel[ch.ID] {
			view := &views[i]
			if ch.SupplyID != view.Result.SupplyID || ch.Name == "" {
				continue
			}
			name := newapi.MaskKeys(ch.Name)
			// Historical names could include the submitted label. Preserve the
			// receipt's original redaction if the label contained a pasted secret.
			if strings.Contains(view.Label, "••••") || strings.Contains(view.Result.Label, "••••") {
				if label := strings.TrimPrefix(ch.Label, uploadSourcePrefix); label != "" {
					name = strings.ReplaceAll(name, label, "••••")
				}
			}
			view.ChannelNames = append(view.ChannelNames, name)
		}
	}
	return nil
}

func readUploadJobView(ctx context.Context, db *gorm.DB, row models.ChannelUploadJob, now time.Time) (UploadJobView, error) {
	view, err := uploadJobView(row, now)
	if err != nil {
		return UploadJobView{}, err
	}
	views := []UploadJobView{view}
	if err := loadUploadJobNames(ctx, db, views); err != nil {
		return UploadJobView{}, err
	}
	return views[0], nil
}

func GetUploadJob(ctx context.Context, db *gorm.DB, owner int64, requestID string) (UploadJobView, error) {
	row, err := findUploadJob(ctx, db, owner, requestID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return UploadJobView{}, errf(404, "上传任务不存在或已过期")
	}
	if err != nil {
		return UploadJobView{}, err
	}
	return readUploadJobView(ctx, db, row, time.Now())
}

func ListUploadJobs(ctx context.Context, db *gorm.DB, owner int64) ([]UploadJobView, error) {
	now := time.Now().UTC()
	var rows []models.ChannelUploadJob
	err := db.WithContext(ctx).Where("owner_id = ? AND submitted_at >= ?", owner, now.Add(-uploadJobRetention)).
		Order("submitted_at DESC, id DESC").Limit(20).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]UploadJobView, 0, len(rows))
	for _, row := range rows {
		view, err := uploadJobView(row, now)
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, loadUploadJobNames(ctx, db, out)
}

func StartUploadJob(ctx context.Context, db *gorm.DB, caller Caller, req CreateRequest, run UploadJobRunner) (UploadJobView, error) {
	if caller.UserID <= 0 {
		return UploadJobView{}, errf(401, "请先登录")
	}
	if strings.TrimSpace(req.RequestId) == "" || len(req.RequestId) > 64 {
		return UploadJobView{}, errf(400, "异步上传需要有效的请求标识（最多 64 字节）")
	}
	req.Key = strings.Clone(CleanKey(req.Key))
	if req.Key == "" || len(req.Key) > maxKeyBytes {
		return UploadJobView{}, errf(400, "密钥不能为空且不超过 64KB")
	}
	if req.RetryOfSupply == 0 {
		if _, err := validLabel(req.Label); err != nil {
			return UploadJobView{}, err
		}
		if req.CategoryCode != "" && req.CategoryCode != models.ModelCategoryForChannelType(req.Type) {
			return UploadJobView{}, errf(400, "所选密钥格式与渠道类型不匹配")
		}
	}
	box := billingBox()
	if box == nil {
		return UploadJobView{}, errf(503, "暂时无法校验上传请求，请稍后重试")
	}
	encoded, err := json.Marshal(req)
	if err != nil || len(encoded) > 512<<10 {
		return UploadJobView{}, errf(400, "上传表单内容过大或格式有误")
	}
	fingerprint := box.BillingFingerprint("upload-job-v1\x00" + string(encoded))
	legacyFingerprint := ""
	if req.isBedrockCategoryBatch() {
		// A retry after an interrupted older job must still reconcile its
		// original aggregate placement, even before a supply was committed.
		legacyFingerprint = fingerprint
		fingerprint = box.BillingFingerprint("upload-job-bedrock-batch-v2\x00" + string(encoded))
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	// The expiry index makes housekeeping independent of queue length; all
	// reads already enforce retention if no new uploads arrive for a while.
	if err := db.WithContext(ctx).Where("submitted_at < ?", now.Add(-uploadJobRetention)).Delete(&models.ChannelUploadJob{}).Error; err != nil {
		return UploadJobView{}, err
	}
	row, err := findUploadJob(ctx, db, caller.UserID, req.RequestId)
	exists := err == nil
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return UploadJobView{}, err
	}
	if exists {
		req.legacyBedrockJob = legacyFingerprint != "" && row.Fingerprint == legacyFingerprint
		if row.Fingerprint != fingerprint && !req.legacyBedrockJob {
			return UploadJobView{}, errf(409, "该请求标识已用于其他上传内容，请重新提交")
		}
		view, err := readUploadJobView(ctx, db, row, now)
		if err != nil || !view.Retryable {
			return view, err
		}
	}
	if err := validateUploadPlatform(ctx, db, req); err != nil {
		return UploadJobView{}, err
	}
	if label := strings.TrimSpace(req.Label); label != "" && req.CategoryCode != "" && req.RetryOfSupply == 0 {
		owner, err := resolveOwner(ctx, db, caller.UserID, caller.AllData && !caller.Supplier, req.UserID)
		if err != nil {
			return UploadJobView{}, err
		}
		if err := checkNewUploadLabel(ctx, db, owner.UserID, label, req.RequestId); err != nil {
			return UploadJobView{}, err
		}
	}
	select {
	case uploadAdmissions <- struct{}{}:
	default:
		return UploadJobView{}, errf(429, "上传队列已满，请稍后使用同一请求标识重试")
	}
	handedOff := false
	defer func() {
		if !handedOff {
			<-uploadAdmissions
		}
	}()
	token := uuid.NewString()
	until := now.Add(maxQueueWait).Unix()
	if !exists {
		category := models.ModelCategoryForChannelType(req.Type)
		label := uploadJobRedactor(req)(strings.TrimSpace(req.Label))
		if utf8.RuneCountInString(label) > 160 {
			label = string([]rune(label)[:160])
		}
		row = models.ChannelUploadJob{OwnerID: caller.UserID, RequestID: req.RequestId, Fingerprint: fingerprint,
			Status: jobPending, RunToken: token, LeaseUntil: until, SubmittedAt: now, CategoryCode: category,
			Label: label, KeyCount: submissionKeyCount(req.Mode, req.Key, splitUploadKeys(req.Mode, req.Key))}
		if req.CategoryCode != "" && req.Mode == "batch" && !req.isBedrockCategoryBatch() {
			row.KeyCount = strings.Count(req.Key, "\n") + 1
		}
	}
	// Persist admission and the job together. A process exit before the
	// runner starts must not leave an accepted upload without an audit row.
	claimed := false
	err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if exists {
			update := tx.Model(&models.ChannelUploadJob{}).
				Where("id = ? AND run_token = ? AND ((status = ? AND (error_code >= 500 OR error_code IN ?)) OR (status IN ? AND lease_until <= ?))",
					row.ID, row.RunToken, jobFailed, retryableUploadStatuses, []string{jobPending, jobRunning}, now.Unix()).
				Updates(map[string]any{"status": jobPending, "run_token": token, "lease_until": until, "error_code": 0, "error_text": "", "result": nil, "submitted_at": now})
			if update.Error != nil || update.RowsAffected == 0 {
				return update.Error
			}
			row.Status, row.RunToken, row.LeaseUntil, row.SubmittedAt = jobPending, token, until, now
			row.Result, row.ErrorCode, row.ErrorText = nil, 0, ""
		} else if err := tx.Create(&row).Error; err != nil {
			return err
		}
		claimed = true
		return audit.Write(ctx, tx, audit.Record{
			ActorID: int(caller.UserID), ActorName: caller.Username,
			Action: "channel.upload_submit", Target: "upload_job", TargetID: strconv.FormatInt(row.ID, 10), Success: true,
			Detail: audit.Detail{"job_id": row.ID, "key_count": row.KeyCount, "type": req.Type, "retry": exists},
		})
	})
	if err != nil {
		if !exists && !claimed {
			winner, readErr := findUploadJob(ctx, db, caller.UserID, req.RequestId)
			if readErr != nil {
				return UploadJobView{}, err
			}
			if winner.Fingerprint != fingerprint && (legacyFingerprint == "" || winner.Fingerprint != legacyFingerprint) {
				return UploadJobView{}, errf(409, "该请求标识已用于其他上传内容，请重新提交")
			}
			return readUploadJobView(ctx, db, winner, now)
		}
		return UploadJobView{}, err
	}
	if !claimed {
		return GetUploadJob(ctx, db, caller.UserID, req.RequestId)
	}
	handedOff = true
	go executeUploadJob(audit.AcceptedJobContext(ctx, http.StatusOK), db, caller, req, row, run)
	return uploadJobView(row, now)
}

type uploadJobContextKey struct{}
type uploadAuditJobKey struct{}

// UploadAuditJobID links the outcome to the accepted job without exposing its
// client request ID, lease token, fingerprint or credentials.
func UploadAuditJobID(ctx context.Context) int64 {
	id, _ := ctx.Value(uploadAuditJobKey{}).(int64)
	return id
}

func executeUploadJob(jobCtx context.Context, db *gorm.DB, caller Caller, req CreateRequest, row models.ChannelUploadJob, run UploadJobRunner) {
	defer func() { <-uploadAdmissions }()
	jobCtx = context.WithValue(jobCtx, uploadAuditJobKey{}, row.ID)
	currentState := jobPending
	runnerReturned := false
	scope := func(ctx context.Context) *gorm.DB {
		return db.WithContext(ctx).Model(&models.ChannelUploadJob{}).Where("id = ? AND run_token = ?", row.ID, row.RunToken)
	}
	finish := func(state string, result []byte, code int, message string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if utf8.RuneCountInString(message) > 2048 {
			message = string([]rune(message)[:2048]) + "…"
		}
		update := scope(ctx).Where("status = ?", currentState).
			Updates(map[string]any{"status": state, "result": json.RawMessage(result),
				"error_code": code, "error_text": message, "lease_until": 0})
		if update.Error != nil {
			log.Printf("upload job %d: could not persist final status", row.ID)
		}
		// The API runner audits its normal returns. Only compensate for
		// interruptions that bypass it, never for a superseded attempt.
		if !runnerReturned && state == jobFailed && (update.Error != nil || update.RowsAffected > 0) {
			recordUploadFailure(jobCtx, db, caller, req.Type, code)
		}
	}
	defer func() {
		if recover() != nil {
			finish(jobFailed, nil, 500, "上传中断，请使用相同请求标识重试")
		}
	}()
	queueCtx, stopQueue := context.WithDeadline(context.Background(), time.Unix(row.LeaseUntil, 0))
	defer stopQueue()
	select {
	case uploadExecutors <- struct{}{}:
		defer func() { <-uploadExecutors }()
	case <-queueCtx.Done():
		finish(jobFailed, nil, 503, "上传排队超时，请使用相同请求标识重试")
		return
	}
	// The runner receives a job deadline independent of the submitting HTTP
	// request. A heartbeat allows any replica to detect a lost executor.
	ctx, cancel := context.WithTimeout(context.WithValue(jobCtx, uploadJobContextKey{}, row.SubmittedAt), maxUploadJobRuntime)
	defer cancel()
	start := scope(ctx).Where("status = ? AND lease_until > ?", jobPending, time.Now().Unix()).Updates(map[string]any{
		"status": jobRunning, "lease_until": time.Now().Add(uploadJobLease).Unix()})
	if start.Error != nil || start.RowsAffected == 0 {
		finish(jobFailed, nil, http.StatusServiceUnavailable, expiredUploadMessage)
		return
	}
	currentState = jobRunning
	go func() {
		tick := time.NewTicker(uploadJobLease / 3)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				q := scope(ctx).Where("status = ?", jobRunning).UpdateColumn("lease_until", time.Now().Add(uploadJobLease).Unix())
				if q.Error == nil && q.RowsAffected == 0 {
					cancel()
					return
				}
			}
		}
	}()
	made, err := run(ctx, db, caller, req)
	runnerReturned = true
	clean := uploadJobRedactor(req)
	if err != nil {
		code, message := uploadJobFailureDetails(err)
		failure, _ := json.Marshal(uploadJobFailure{PrecheckFailed: isUploadPrecheckError(err)})
		finish(jobFailed, failure, code, clean(message))
		return
	}
	receipt := NewUploadReceipt(made)
	receipt.Label = clean(receipt.Label)
	for i := range receipt.Matches {
		m := &receipt.Matches[i]
		m.Msg, m.TemplateName, m.Models = clean(m.Msg), clean(m.TemplateName), clean(m.Models)
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		finish(jobFailed, nil, 500, "上传回执暂时无法读取，请重试")
		return
	}
	finish(jobSucceeded, raw, 0, "")
}
