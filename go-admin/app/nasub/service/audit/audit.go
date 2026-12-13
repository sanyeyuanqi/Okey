// Package audit writes the module's domain events. The framework's
// sys_operate_log keeps the API view; this table keeps what the business and
// the suppliers need — every write, the data reads of a logged-in user, the
// worker's system actions, and every refusal the guards produce.
//
// A record never holds a password, key, PAT or DSN, and any text that came
// from new-api is masked before it gets here (newapi.MaskKeys). Writing is
// detached from the request (WithoutCancel, 5s): losing a response to a slow
// audit row would be worse than losing the row, which only says what already
// happened.
package audit

import (
	"context"
	"encoding/json"
	"maps"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// Detail is the fixed shape of the JSON column: the request's facts plus what
// the caller adds. Keys with a nil value are dropped.
type Detail map[string]any

// RequestInfo 只携带审计用的请求快照。同步响应由中间件在请求完成后补齐，
// 后台任务则保留提交时已知的 HTTP 状态。
type RequestInfo struct {
	ActorID    int
	ActorName  string
	IP         string
	Role       string
	Method     string
	Route      string
	HTTPStatus int // Known when a background task has already been accepted.
}

type requestInfoKey struct{}

func WithRequestInfo(ctx context.Context, info RequestInfo) context.Context {
	return context.WithValue(ctx, requestInfoKey{}, info)
}

// Record is one domain event. ActorName is "system" for the worker.
type Record struct {
	ActorID   int
	ActorName string
	Action    string
	Target    string // type or route pattern, "" for none
	TargetID  string
	Success   bool
	Detail    Detail
}

// Column widths of nasub_audit_log, in characters (MySQL 的 VARCHAR 按字符计，
// 不是字节)。超长一律截断而不是让插入失败：一次上号命中十几个模板时，
// 逗号拼接的渠道 id 曾撑破 target_id，整行审计就这样丢了——调用方都按
// best effort 忽略错误，没有人会发现。
const (
	maxActorName = 128
	maxAction    = 64
	maxTarget    = 32
	maxTargetID  = 64
)

// Write stores r, best effort: an error is returned to the caller's log, not
// to whoever made the event happen.
func Write(parent context.Context, orm *gorm.DB, r Record) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 5*time.Second)
	defer cancel()
	// 可能有系统事件沿用请求上下文，只给发起人自己的记录补充请求信息。
	info, ok := RequestInfoFrom(parent)
	fromRequest := ok && r.ActorID > 0 && info.ActorID == r.ActorID
	addRequest := func(fields Detail) {
		fields["http_method"], fields["http_route"] = info.Method, info.Route
		fields["ip"], fields["role"] = info.IP, info.Role
		if info.HTTPStatus > 0 {
			fields["http_status"] = info.HTTPStatus
		}
	}
	if fromRequest {
		fields := make(Detail, len(r.Detail)+5)
		maps.Copy(fields, r.Detail)
		addRequest(fields)
		r.Detail = fields
	}
	detail, err := json.Marshal(r.Detail)
	if err != nil {
		// A non-JSON business field (e.g. a non-finite measurement) must
		// not discard the authenticated actor's request snapshot.
		fields := Detail{"detail_omitted": true}
		if fromRequest {
			addRequest(fields)
		}
		detail, _ = json.Marshal(fields)
	}
	row := &models.AuditLog{
		ActorId: r.ActorID, ActorName: clip(r.ActorName, maxActorName), Action: clip(r.Action, maxAction),
		TargetType: clip(r.Target, maxTarget), TargetId: clip(r.TargetID, maxTargetID), Success: r.Success,
		Detail: redactDetail(detail),
	}
	if err := orm.WithContext(ctx).Create(row).Error; err != nil {
		return err
	}
	if fromRequest {
		if writes := TrackedWrites(parent); writes != nil {
			writes.add(row)
		}
	}
	return nil
}

// clip cuts a text to at most max characters; shorter text comes back as is.
func clip(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}
