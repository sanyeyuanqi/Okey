package middleware

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"

	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/audit"
)

// A route can provide a domain name for the fallback event. The decision to
// write one depends on the actual inserts, not on a list of covered routes.
type auditRoute struct {
	action  string // 审计动作名；未映射路由降级为 http.<method>
	target  string // 目标类型（channel/pool/…）；空记 route
	idParam string // 从哪个路径参数取目标 id；空不取
}

var auditRoutes = map[string]auditRoute{
	"POST /api/v1/login":                                {action: "user.login", target: "account"},
	"POST /api/v1/logout":                               {action: "user.logout", target: "account"},
	"POST /api/v1/sys-user":                             {action: "account.create", target: "account"},
	"PUT /api/v1/sys-user":                              {action: "account.update", target: "account"},
	"DELETE /api/v1/sys-user":                           {action: "account.delete", target: "account"},
	"POST /api/v1/user/avatar":                          {action: "account.avatar", target: "account"},
	"PUT /api/v1/user/pwd/reset":                        {action: "account.reset_password", target: "account"},
	"PUT /api/v1/user/status":                           {action: "account.status", target: "account"},
	"PUT /api/v1/user/pwd/set":                          {action: "account.password", target: "account"},
	"POST /api/v1/role":                                 {action: "role.create", target: "role"},
	"PUT /api/v1/role/:id":                              {action: "role.update", target: "role"},
	"DELETE /api/v1/role":                               {action: "role.delete", target: "role"},
	"PUT /api/v1/role-status":                           {action: "role.status", target: "role"},
	"PUT /api/v1/roledatascope":                         {action: "role.scope", target: "role"},
	"POST /api/v1/public/uploadFile":                    {action: "file.upload", target: "file"},
	"POST /api/channel":                                 {action: "channel.create", target: "channel"},
	"DELETE /api/channel/:id":                           {action: "channel.delete", target: "channel", idParam: "id"},
	"POST /api/channel/:id/status":                      {action: "channel.status", target: "channel", idParam: "id"},
	"GET /api/channel/test/:id":                         {action: "channel.test", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/supplier-groups":                {action: "supplier_group.create", target: "supplier_group"},
	"PUT /api/v1/nasub/supplier-groups/:id":             {action: "supplier_group.rename", target: "supplier_group", idParam: "id"},
	"PUT /api/v1/nasub/supplier-groups/members/:userId": {action: "supplier_group.assign", target: "user", idParam: "userId"},
	"POST /api/v1/nasub/model-quotes":                   {action: "model_quote.create", target: "model_quote"},
	"PUT /api/v1/nasub/model-quotes/:id/end-date":       {action: "model_quote.end_date", target: "model_quote", idParam: "id"},
	"POST /api/v1/nasub/admin/sub-accounts":             {action: "user.admin_create_sub_account", target: "user"},
	"PUT /api/v1/nasub/admin/sub-accounts/:id":          {action: "user.admin_update_sub_account", target: "user", idParam: "id"},
	// key = "METHOD " + gin 路由模板（c.FullPath()）
	// 渠道与密钥管理。鉴权或校验失败时仍使用与成功操作一致的业务名称。
	"POST /api/v1/nasub/channels":                               {action: "channel.create", target: "channel"},
	"POST /api/v1/nasub/channels/resync":                        {action: "channel.resync", target: "channel"},
	"POST /api/v1/nasub/channels/:id/adopt-remote":              {action: "channel.adopt_remote", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/channels/:id/reassert":                  {action: "channel.reassert", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/channels/:id/test":                      {action: "channel.test", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/channels/:id/test-direct":               {action: "channel.test_direct", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/channels/:id/status":                    {action: "channel.status", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/channels/batch-tag":                     {action: "channel.batch_tag", target: "channel"},
	"POST /api/v1/nasub/channels/:id/boost":                     {action: "channel.boost", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/channels/:id/recalculate-priority":      {action: "channel.recalculate_priority", target: "channel", idParam: "id"},
	"PUT /api/v1/nasub/channels/:id/key":                        {action: "channel.edit", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/key-management/amount-sync":             {action: "amount_sync.start", target: "amount_sync"},
	"POST /api/v1/nasub/key-management/:id/settlement-note":     {action: "channel.settlement_note", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/key-management/:id/redirects":           {action: "channel.edit", target: "channel", idParam: "id"},
	"DELETE /api/v1/nasub/key-management/:id":                   {action: "channel.delete", target: "channel", idParam: "id"},
	"POST /api/v1/nasub/supplies/:id/status":                    {action: "supply.status", target: "supply", idParam: "id"},
	"PUT /api/v1/nasub/supplies/:id/remark":                     {action: "supply.remark", target: "supply", idParam: "id"},
	"POST /api/v1/nasub/channels/:id/placements/:pool_id/retry": {action: "channel.placement_retry", target: "channel", idParam: "id"},
	// pools（后台）
	"POST /api/v1/nasub/pools":       {action: "pool.create", target: "pool"},
	"PUT /api/v1/nasub/pools/:id":    {action: "pool.update", target: "pool", idParam: "id"},
	"DELETE /api/v1/nasub/pools/:id": {action: "pool.delete", target: "pool", idParam: "id"},
	// 供应商身份、结算与工作台子账户
	"POST /api/v1/nasub/portal/subs":           {action: "user.create_sub_supplier", target: "user"},
	"PUT /api/v1/nasub/portal/subs/:id":        {action: "user.update_sub_supplier", target: "user", idParam: "id"},
	"POST /api/v1/nasub/users":                 {action: "user.create_supplier", target: "user"},
	"PUT /api/v1/nasub/users/:id":              {action: "user.update_supplier", target: "user", idParam: "id"},
	"POST /api/v1/nasub/users/:id/supplier":    {action: "user.supplier", target: "user", idParam: "id"},
	"DELETE /api/v1/nasub/users/:id/supplier":  {action: "user.unsupplier", target: "user", idParam: "id"},
	"POST /api/v1/nasub/users/:id/settlements": {action: "settlement.create", target: "settlement"},
	// type-models（后台）
	"PUT /api/v1/nasub/category-model-mappings/:category_code":  {action: "category_model_mapping.save", target: "category_model_mapping", idParam: "category_code"},
	"PATCH /api/v1/nasub/model-categories/:code":                {action: "model_category.update", target: "model_category", idParam: "code"},
	"PUT /api/v1/nasub/base-url-allowlist/:category_code":       {action: "base_url_allowlist.save", target: "base_url_allowlist", idParam: "category_code"},
	"PUT /api/v1/nasub/aws-regions":                             {action: "aws_regions.save", target: "aws_regions"},
	"PUT /api/v1/nasub/aws-model-redirects":                     {action: "aws_model_redirects.save", target: "aws_model_redirects"},
	"PUT /api/v1/nasub/type-models/:channel_type":               {action: "type_models.save", target: "type_model", idParam: "channel_type"},
	"POST /api/v1/nasub/model-platforms":                        {action: "model_platform.save", target: "model_platform"},
	"PUT /api/v1/nasub/model-platforms/:id":                     {action: "model_platform.save", target: "model_platform", idParam: "id"},
	"PUT /api/v1/nasub/model-platforms/:id/status":              {action: "model_platform.status", target: "model_platform", idParam: "id"},
	"POST /api/v1/nasub/model-platforms/:id/categories":         {action: "model_platform.category.create", target: "model_platform", idParam: "id"},
	"DELETE /api/v1/nasub/model-platforms/:id/categories/:code": {action: "model_platform.category.remove", target: "model_platform", idParam: "id"},
	"DELETE /api/v1/nasub/model-platforms/:id":                  {action: "model_platform.delete", target: "model_platform", idParam: "id"},
	// proxy-pool（后台）：入库/删除服务层已记（proxy_pool.save/delete）
	"POST /api/v1/nasub/proxy-pool":       {action: "proxy_pool.save", target: "proxy"},
	"DELETE /api/v1/nasub/proxy-pool/:id": {action: "proxy_pool.delete", target: "proxy", idParam: "id"},
}

// UploadTaskRead identifies a read-only query served on the submit route
// under its existing upload permission. Polling does not create channels.
const UploadTaskRead = "nasub.readUploadTask"

// The job ID is also returned when a resubmission only reuses a receipt.
const UploadTaskAccepted = "nasub.uploadTaskAccepted"

// auditContext 只传值，服务层和后台任务都不会持有 gin.Context。
func auditContext(c *gin.Context, actorID int) context.Context {
	return audit.WithRequestInfo(c.Request.Context(), audit.RequestInfo{
		ActorID: actorID, ActorName: user.GetUserName(c), Role: user.GetRoleName(c), IP: c.ClientIP(),
		Method: c.Request.Method, Route: c.FullPath(),
	})
}

// Audit wraps the registered routes before authentication so failed writes
// are visible too. A nested instance after JWT authentication only supplies
// the authenticated identity for service events and asynchronous uploads.
func Audit() gin.HandlerFunc {
	return func(c *gin.Context) {
		pattern, method := c.FullPath(), c.Request.Method
		if pattern == "" || !isWrite(method, pattern) {
			c.Next()
			return
		}
		parent := c.Request.Context()
		outer := audit.TrackedWrites(parent) == nil
		if outer {
			c.Request = c.Request.WithContext(audit.TrackWrites(parent))
		}
		if _, ok := c.Get(jwt.JwtPayloadKey); ok {
			c.Request = c.Request.WithContext(auditContext(c, user.GetUserId(c)))
		}
		if !outer {
			c.Next()
			return
		}
		writes := audit.TrackedWrites(c.Request.Context())
		start := time.Now()
		// Run even if an inner handler propagates a panic. Neither swallow the
		// panic nor copy its text (which can contain credentials) into the log.
		returned := false
		defer func() {
			if !c.GetBool(UploadTaskRead) {
				finishWrite(c, writes, pattern, method, start, returned)
			}
		}()
		c.Next()
		returned = true
	}
}

func finishWrite(c *gin.Context, writes *audit.RequestWrites, pattern, method string, start time.Time, returned bool) {
	orm := runtime.Orm()
	if orm == nil {
		log.Printf("audit: database unavailable for %s %s", method, pattern)
		return
	}
	ctx := c.Request.Context()
	status, business := c.Writer.Status(), c.GetInt("status")
	if !returned {
		business = http.StatusInternalServerError
		if !c.Writer.Written() {
			status = 0 // no HTTP response was sent
		}
	}
	recorded, err := writes.Complete(ctx, orm, status, business)
	if err != nil {
		log.Printf("audit: response metadata failed for %s %s: %v", method, pattern, err)
	}
	if recorded {
		return
	}
	info := requestActor(c)
	detail := audit.Detail{
		"http_method": method, "http_route": pattern, "ip": c.ClientIP(), "role": info.Role,
		"latency_ms": time.Since(start).Milliseconds(),
	}
	if status != 0 {
		detail["http_status"] = status
	}
	if business != 0 {
		detail["business_status"] = business
	}
	if strings.HasPrefix(pattern, "/api/v1/nasub/") && c.Request.URL.RawQuery != "" {
		detail["query"] = querySnippet(c)
	}
	spec, mapped := auditRoutes[method+" "+pattern]
	if !mapped {
		spec = auditRoute{action: "http." + strings.ToLower(method), target: "route"}
	}
	// Both response.OK and response.Error abort the Gin chain.
	success := audit.ResponseSucceeded(status, business)
	target := targetID(c, spec.idParam)
	// Fresh jobs are recorded in the same transaction as admission.
	// A returned receipt without an insert is a replay, never another creation.
	if id := c.GetInt64(UploadTaskAccepted); id > 0 && success {
		spec = auditRoute{action: "channel.upload_replay", target: "upload_job"}
		target = strconv.FormatInt(id, 10)
		detail["job_id"] = id
	}
	if pattern == "/api/v1/login" && (info.ActorID == 0 || c.IsAborted()) {
		success = false
	}
	if err := audit.Write(ctx, orm, audit.Record{
		ActorID: info.ActorID, ActorName: info.ActorName, Action: spec.action,
		Target: spec.target, TargetID: target, Success: success, Detail: detail,
	}); err != nil {
		log.Printf("audit: write failed for %s %s: %v", method, pattern, err)
	}
}

func isWrite(method, pattern string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	case http.MethodGet:
		return pattern == "/api/channel/test/:id"
	}
	return false
}

// Never read usernames or credentials out of the body or parse an unverified
// token. The login handler and program API publish verified identities.
func requestActor(c *gin.Context) audit.RequestInfo {
	if info, ok := audit.RequestInfoFrom(c.Request.Context()); ok && info.ActorID > 0 {
		return info
	}
	if _, ok := c.Get(jwt.JwtPayloadKey); ok && user.GetUserId(c) > 0 {
		return audit.RequestInfo{ActorID: user.GetUserId(c), ActorName: user.GetUserName(c), Role: user.GetRoleName(c)}
	}
	if id := c.GetInt("audit.loginID"); id > 0 {
		return audit.RequestInfo{ActorID: id, ActorName: c.GetString("audit.loginName"), Role: c.GetString("audit.loginRole")}
	}
	return audit.RequestInfo{ActorName: "anonymous", Role: "anonymous"}
}

// targetID 取目标 id：映射表声明的路径参数，缺省退化到 ":id"。
func targetID(c *gin.Context, param string) string {
	if param == "" {
		param = "id"
	}
	return c.Param(param)
}

// querySnippet 摘取查询串（截到 512 字节）：写请求的 query 一般只有
// 少量定位参数，整段留痕足够；再长也进不了详情列。
func querySnippet(c *gin.Context) string {
	q := c.Request.URL.RawQuery
	if len(q) > 512 {
		q = q[:512]
	}
	return q
}
