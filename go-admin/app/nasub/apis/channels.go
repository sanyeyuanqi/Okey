package apis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"
	"gorm.io/gorm"

	"go-admin/app/nasub/middleware"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/dto"
	"go-admin/app/nasub/service/newapi"
)

type Channels struct {
	api.Api
}

// nasubCaller is who is asking, in the shape the channel domain takes: the
// user, their reach (datascope 1) and the supplier judgement (profile
// existence — design doc A2). The profile count is cached on the request:
// SupplierGuard has usually answered it already on the guarded routes.
// 供应商调用者再补两笔小查询取层级与家族——总代的渠道视野覆盖名下子供应商。
func nasubCaller(c *gin.Context) channels.Caller {
	id := int64(user.GetUserId(c))
	supplier := false
	if runtime.Orm() != nil {
		supplier, _ = middleware.IsSupplier(c, int(id))
	}
	cl := channels.Caller{UserID: id, Username: user.GetUserName(c), AllData: dataScopeOf(c) == "1", Supplier: supplier}
	if supplier && runtime.Orm() != nil {
		ctx := c.Request.Context()
		cl.Level = service.ProfileLevel(ctx, runtime.Orm(), id)
		cl.FamilyUserIDs = service.FamilyOf(ctx, runtime.Orm(), id)
	}
	return cl
}

// dataScopeOf answers the caller's reach as the token carries it
// (sys_role.data_scope, 1 = 全部数据). It lives in the JWT payload: the gin
// context holds no "datascope" key of its own — nothing here or in the core
// sets one — so a context read came back empty on every request and a
// full-data admin was scoped down to their own rows. A token without the
// claim reads as the narrowest scope; a role whose scope changed keeps the
// old one until its holders sign in again, as the core's own permission
// middleware does.
func dataScopeOf(c *gin.Context) string {
	ds, _ := user.ExtractClaims(c)[jwt.DataScopeKey].(string)
	return ds
}

// clientErr answers a connection.Error with its own status and text, and
// everything else as an internal error that quotes nothing.
func clientErr(e *api.Api, err error, msg string) {
	var ce *connection.Error
	if errors.As(err, &ce) {
		e.Error(ce.Status, err, ce.Msg)
		return
	}
	e.Error(500, err, msg)
}

// fanOutOK answers a change every pool should take: nothing when they all
// did, else the pools the push worker still brings in line (the old 202).
func fanOutOK(e *api.Api, pending []int64) {
	if len(pending) == 0 {
		e.OK(nil, "ok")
		return
	}
	e.OK(gin.H{"pending_pools": pending}, "部分站点尚未生效，稍后由推送服务补齐")
}

// GetChannelsList
//
//	@Summary      渠道列表（分页）
//	@Description  合并视图（快照+缓存行+实时消耗）；供应商只见自己的活动渠道；usage 为整个过滤集的消耗汇总（结算口径）
//	@Tags         nasub-channels
//	@Param        view         query  string  false  "flat：渠道列表视图，含本月消耗和可选标签"
//	@Param        key_formats  query  bool    false  "仅返回密钥格式筛选项"
//	@Param        category_code query string  false  "按密钥格式编码精确筛选渠道与汇总"
//	@Param        name         query  string  false  "关键字模糊匹配渠道名或批次名称，flat 视图可精确匹配渠道 ID"
//	@Param        label        query  string  false  "精确匹配批次标签"
//	@Param        key_management query bool false "后台密钥管理列表"
//	@Param        min_spend    query  number  false "筛选区间最低消费（USD）"
//	@Param        sort         query  string  false "spend_desc 按区间消费降序"
//	@Param        supply_id    query  int     false  "本系统批次 ID"
//	@Param        start_date   query  string  false  "返回区间消费的起始 UTC 日期（YYYY-MM-DD）"
//	@Param        end_date     query  string  false  "返回区间消费的结束 UTC 日期（含）"
//	@Param        pool_id      query  int     false  "投放所在站点"
//	@Param        template_id  query  int     false  "上号所用模板"
//	@Param        type         query  int     false  "渠道类型（经模板过滤）"
//	@Param        status       query  int     false  "1 启用 / 2 停用（含自动禁用） / 3 自动禁用"
//	@Param        owner        query  string  false  "self：仅管理员自上的号"
//	@Param        owner_name   query  string  false  "归属用户名模糊匹配（管理员）"
//	@Param        user_id      query  int     false  "按供应商过滤（管理员任意，总代含名下家族；供应商限本人或总代名下家族）"
//	@Param        pageIndex    query  int     false  "页码，从 1 起"
//	@Param        pageSize     query  int     false  "每页条数"
//	@Security    Bearer
//	@Success     200  {object} response.Response
//	@Router       /api/v1/nasub/channels [get]
func (e Channels) GetChannelsList(c *gin.Context) {
	s := channels.Service{}
	req := dto.ChannelsGetPageReq{}
	if err := e.MakeContext(c).MakeOrm().Bind(&req, binding.Query).Errors; err != nil {
		e.Errors = err
		return
	}
	if req.UserID < 0 {
		e.Error(400, nil, "无效的 user_id")
		return
	}
	catalog, err := service.LoadChannelCatalog(e.Orm.WithContext(c.Request.Context()))
	if err != nil {
		clientErr(&e.Api, err, "获取渠道分类失败")
		return
	}
	if req.KeyFormats {
		e.OK(gin.H{"formats": catalog.Formats}, "ok")
		return
	}
	flatView := req.View == "flat"
	page, err := s.ListPage(c.Request.Context(), nasubCaller(c), channels.ListQuery{
		FlatView: flatView, Label: req.Label, CategoryCode: req.CategoryCode,
		KeyManagement: req.KeyManagement, MinSpend: req.MinSpend, Sort: req.Sort, AdminTag: req.AdminTag,
		OwnerSelf: req.OwnerSelf == "self", UserID: req.UserID, OwnerName: req.OwnerName,
		Name: req.Name, PoolID: req.PoolID, TemplateID: req.TemplateID, Type: req.Type, Status: req.Status,
		SupplyID:  int(req.SupplyID),
		PageIndex: req.GetPageIndex(), PageSize: req.GetPageSize(),
		StartDate: req.StartDate, EndDate: req.EndDate,
	})
	if err != nil {
		clientErr(&e.Api, err, "获取渠道列表失败")
		return
	}
	for i := range page.List {
		catalog.Resolve(&page.List[i].Classification)
	}
	if flatView || req.StartDate != "" || req.EndDate != "" {
		if err := s.PopulateChannelSpend(c.Request.Context(), page.List, req.StartDate, req.EndDate); err != nil {
			clientErr(&e.Api, err, "获取渠道区间消费失败")
			return
		}
	}
	// PageOK 的信封定长 {list,count,pageIndex,pageSize}；消耗汇总与上传
	// 主表（批次）的子表汇总挂同级 usage/supplies 字段（useTable 只读
	// list/count，面板多读 usage/supplies）。
	e.OK(page, "ok")
}

// InsertChannel
//
//	@Summary      提交渠道（上号）
//	@Description  异步提交返回任务状态；当前登录用户在暂停上传期间仍可查询自己的任务。
//	@Failure      503 {object} response.Response "上传暂停"
//	@Tags         nasub-channels
//	@Accept       json
//	@Param        async        query int    false "1 表示后台提交，表单须含 request_id"
//	@Param        upload_task  query string false "按 request_id 查询单个任务，无需请求体"
//	@Param        upload_tasks query int    false "1 表示查询最近 20 条任务，无需请求体"
//	@Param        body         body  channels.CreateRequest false "上号表单，仅提交时必填"
//	@Security    Bearer
//	@Success     200  {object} response.Response
//	@Router       /api/v1/nasub/channels [post]
func (e Channels) InsertChannel(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	ctx := c.Request.Context()
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		e.Error(http.StatusBadRequest, nil, "上传请求参数无效")
		return
	}
	if query.Has("upload_task") || query.Has("upload_tasks") {
		e.readUploadTasks(c, query)
		return
	}
	async := query.Get("async")
	if query.Has("async") && (len(query["async"]) != 1 || (async != "1" && async != "0")) {
		e.Error(http.StatusBadRequest, nil, "async 参数应为 0 或 1")
		return
	}
	ready, err := channels.UploadsAvailable(ctx, e.Orm)
	if err != nil {
		e.Error(http.StatusInternalServerError, err, "读取上传接收实例失败，请稍后重试")
		return
	}
	if !ready {
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": http.StatusServiceUnavailable, "msg": channels.UploadPausedMessage})
		return
	}
	req := channels.CreateRequest{}
	if async == "1" {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) {
			e.Error(http.StatusRequestEntityTooLarge, nil, "上传表单超过大小限制")
			return
		}
		e.Error(400, err, "参数不合法")
		return
	}
	cl := nasubCaller(c)
	if async == "1" {
		job, err := channels.StartUploadJob(ctx, e.Orm, cl, req, runUploadJob)
		if err != nil {
			clientErr(&e.Api, err, "提交上传任务失败")
			return
		}
		c.Set(middleware.UploadTaskAccepted, job.JobID)
		e.OK(job, "ok")
		return
	}
	made, err := createChannelWithAudit(ctx, e.Orm, cl, req)
	if err != nil {
		e.Logger.Error("nasub channel create: ", err)
		clientErr(&e.Api, err, "提交渠道失败")
		return
	}
	e.OK(channels.NewUploadReceipt(made), "提交成功")
}

func createChannelWithAudit(ctx context.Context, db *gorm.DB, cl channels.Caller, req channels.CreateRequest) (channels.CreateResult, error) {
	made, err := channels.Create(ctx, db, cl.UserID, cl.AllData && !cl.Supplier, req)
	if err != nil {
		return made, err
	}
	recordChannelCreation(ctx, db, cl, req, made)
	return made, nil
}

func recordChannelCreation(ctx context.Context, db *gorm.DB, cl channels.Caller, req channels.CreateRequest, made channels.CreateResult) {
	idStrs := make([]string, len(made.Channels))
	for i, m := range made.Channels {
		idStrs[i] = strconv.Itoa(m.ID)
	}
	// The supplier reads their own audit log: it names no owner or template.
	// 幂等回放不是一次新建：count 记 0（本次建出的渠道数），原批次条数另记。
	created := len(made.Channels)
	if made.Replayed {
		created = 0
	}
	detail := audit.Detail{"count": created, "type": req.Type}
	if jobID := channels.UploadAuditJobID(ctx); jobID > 0 {
		detail["job_id"] = jobID
	}
	switch req.Mode {
	case "", "single", "batch", "multi_to_single":
		detail["mode"] = req.Mode
	}
	matched, failed := 0, 0
	for _, m := range made.Matches { // 主表行与逐命中结果进审计
		if m.OK {
			matched++
		} else {
			failed++
		}
	}
	detail["supply_id"], detail["matched"], detail["failed"] = made.SupplyID, matched, failed
	if made.Replayed {
		detail["replayed"], detail["returned"] = true, len(made.Channels)
	}
	if err := audit.Write(ctx, db, audit.Record{ActorID: int(cl.UserID), ActorName: cl.Username,
		Action: "channel.create", Target: "channel", TargetID: auditTargetID(idStrs), Success: created > 0 || made.Replayed,
		Detail: detail}); err != nil {
		log.Printf("audit: upload result could not be saved for job %d: %v", channels.UploadAuditJobID(ctx), err)
	}
}

// auditTargetID fits a batch's channel ids into the audit target_id column
// (64 chars): all of them when they fit, else the leading ones with 「+N」
// for the rest — the full count is in the record's detail. Ids start at 10000,
// so eleven of them already overflow the column, and the overflow used to
// cost the whole audit row (the insert failed and nobody looked).
func auditTargetID(ids []string) string {
	const width = 64
	all := strings.Join(ids, ",")
	if len(all) <= width {
		return all
	}
	for n := len(ids) - 1; n > 0; n-- {
		if head := strings.Join(ids[:n], ",") + fmt.Sprintf("+%d", len(ids)-n); len(head) <= width {
			return head
		}
	}
	return fmt.Sprintf("+%d", len(ids))
}

// SetSupplyStatus
//
//	@Summary      批次启停（主表状态级联子表）
//	@Description  意图先行：主表 status 与全部子表渠道 want_status/投放脏标志同事务落库，推送由 worker 收敛（失联渠道页对账）
//	@Tags         nasub-channels
//	@Accept       json
//	@Param        id    path  int  true  "批次（上传主表）id"
//	@Param        body  body  object  true  "{\"status\":1}"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/supplies/{id}/status [post]
func (e Channels) SetSupplyStatus(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	id, err := pathID(c)
	if err != nil || id <= 0 {
		e.Error(400, nil, "无效的批次 id")
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	cl := nasubCaller(c)
	n, err := channels.Service{}.SetSupplyStatus(c.Request.Context(), cl, id, req.Status, int(cl.UserID), cl.Username)
	if err != nil {
		clientErr(&e.Api, err, "批次启停失败")
		return
	}
	e.OK(gin.H{"channels": n}, "批次状态已下发，渠道由推送服务收敛")
}

// SetSupplyRemark
//
//	@Summary      保存批次备注
//	@Tags         nasub-channels
//	@Accept       json
//	@Param        id    path  int     true  "批次 ID"
//	@Param        body  body  object  true  "批次备注，空字符串清空"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/supplies/{id}/remark [put]
func (e Channels) SetSupplyRemark(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	id, err := pathID(c)
	if err != nil || id <= 0 {
		e.Error(http.StatusBadRequest, nil, "无效的批次 id")
		return
	}
	var req struct {
		Remark *string `json:"remark"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(&req); err != nil || req.Remark == nil {
		e.Error(http.StatusBadRequest, err, "请输入批次备注，清空请传空字符串")
		return
	}
	if err := (channels.Service{}).SetSupplyRemark(c.Request.Context(), e.Orm, nasubCaller(c), id, *req.Remark); err != nil {
		clientErr(&e.Api, err, "保存批次备注失败")
		return
	}
	e.OK(nil, "批次备注已保存")
}

// LostSync
//
//	@Summary      失联渠道（批次意图与子表/远端状态未收敛）
//	@Description  批次 status ≠ 渠道 want、远端快照 ≠ want、或存在未送达（脏标志）/在途/失败的投放——推送收敛的对账页
//	@Tags         nasub-channels
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/lost-sync [get]
func (e Channels) LostSync(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	list, truncated, err := channels.Service{}.LostChannels(c.Request.Context(), nasubCaller(c), 200)
	if err != nil {
		clientErr(&e.Api, err, "获取失联渠道失败")
		return
	}
	e.OK(gin.H{"list": list, "count": len(list), "truncated": truncated}, "ok")
}

// TestChannel
//
//	@Summary      测试渠道
//	@Tags         nasub-channels
//	@Param        id       path  int     true  "渠道本地 id"
//	@Param        pool_id  query int     false  "指定站点（默认 lead）"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/{id}/test [post]
func (e Channels) TestChannel(c *gin.Context) {
	s := channels.Service{}
	id, poolID, err := idAndPool(c)
	if err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	var opts newapi.TestOptions
	_ = c.ShouldBindJSON(&opts) // the parameters are optional
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	cl := nasubCaller(c)
	ok, msg, secs, err := s.Test(c.Request.Context(), cl, id, poolID, opts, int(cl.UserID), cl.Username)
	if err != nil {
		clientErr(&e.Api, err, "测试渠道失败")
		return
	}
	e.OK(gin.H{"success": ok, "message": msg, "time": secs}, "ok")
}

type channelDirectTestRequest struct {
	Model   string `json:"model"`
	Content string `json:"content" binding:"max=4096"`
	Mode    string `json:"mode" binding:"omitempty,oneof=channel"`
}

// TestChannelDirect
//
//	@Summary      直接测官方（经代理，验证密钥本身）
//	@Description  经渠道代理调用平台官方接口。channel 模式使用渠道的主密钥发起一次请求，无可用代理时返回暂时无法检测。
//	@Tags         nasub-channels
//	@Param        id    path  int     true  "渠道本地 id"
//	@Param        body  body  object  true  "{\"mode\":\"channel\",\"model\":\"\",\"content\":\"\"}"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/{id}/test-direct [post]
func (e Channels) TestChannelDirect(c *gin.Context) {
	e.MakeContext(c)
	id, err := pathID(c)
	if err != nil || id <= 0 {
		e.Error(400, nil, "渠道 ID 无效")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	var req channelDirectTestRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		e.Error(400, nil, "测试参数无效，发送内容最多 4096 个字符")
		return
	}
	if err := e.MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	cl := nasubCaller(c)
	s := channels.Service{}
	results, err := s.TestDirect(c.Request.Context(), cl, id, req.Model, req.Content, int(cl.UserID), cl.Username)
	if err != nil {
		e.Logger.Error("nasub channel test-direct: ", err)
		clientErr(&e.Api, err, "直接测官方失败")
		return
	}
	e.OK(gin.H{"results": results}, "ok")
}

// AdoptRemote
//
//	@Summary      采纳站点现状（失联渠道页「以站点为准」）
//	@Description  渠道 want_status 改为远端快照的实际状态，状态旗与外部归因一并撤下；快照不可读时 409
//	@Tags         nasub-channels
//	@Param        id    path  int  true  "渠道本地 id"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/{id}/adopt-remote [post]
func (e Channels) AdoptRemote(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	id, err := pathID(c)
	if err != nil || id <= 0 {
		e.Error(404, nil, "渠道不存在")
		return
	}
	cl := nasubCaller(c)
	svc := channels.Service{}
	if err := svc.AdoptRemote(c.Request.Context(), cl, id, int(cl.UserID), cl.Username); err != nil {
		clientErr(&e.Api, err, "采纳站点现状失败")
		return
	}
	e.OK(nil, "已采纳站点现状为渠道意图")
}

// ReassertStatus
//
//	@Summary      以本系统为准（失联渠道页）
//	@Description  渠道 want 不动，已建投放重新置脏并立即唤醒，worker 把站点拉回意图
//	@Tags         nasub-channels
//	@Param        id    path  int  true  "渠道本地 id"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/{id}/reassert [post]
func (e Channels) ReassertStatus(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	id, err := pathID(c)
	if err != nil || id <= 0 {
		e.Error(404, nil, "渠道不存在")
		return
	}
	cl := nasubCaller(c)
	svc := channels.Service{}
	if err := svc.ReassertStatus(c.Request.Context(), cl, id, int(cl.UserID), cl.Username); err != nil {
		clientErr(&e.Api, err, "重申渠道意图失败")
		return
	}
	e.OK(nil, "已重申渠道意图，站点由推送服务收敛")
}

// SetChannelStatus
//
//	@Summary      启用/禁用渠道
//	@Tags         nasub-channels
//	@Accept       json
//	@Param        id    path  int  true  "渠道本地 id"
//	@Param        body  body  object  true  "{\"status\":1|2}"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/{id}/status [post]
func (e Channels) SetChannelStatus(c *gin.Context) {
	s := channels.Service{}
	id, err := pathID(c)
	if err != nil {
		e.Error(404, err, "渠道不存在")
		return
	}
	var req struct {
		Status int `json:"status"`
	}
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	cl := nasubCaller(c)
	pending, err := s.SetStatus(c.Request.Context(), cl, id, req.Status, int(cl.UserID), cl.Username)
	if err != nil {
		clientErr(&e.Api, err, "设置渠道状态失败")
		return
	}
	fanOutOK(&e.Api, pending)
}

// SetChannelKey
//
//	@Summary      修改渠道密钥（远端全部投放 + 本地密封同步替换）
//	@Tags         nasub-channels
//	@Accept       json
//	@Param        id    path  int     true  "渠道本地 id"
//	@Param        body  body  object  true  "{\"key\":\"sk-...\",\"models\":\"gpt-4o,gpt-4o-mini\"}"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/{id}/key [put]
func (e Channels) SetChannelKey(c *gin.Context) {
	s := channels.Service{}
	id, err := pathID(c)
	if err != nil {
		e.Error(404, err, "渠道不存在")
		return
	}
	var req struct {
		Key            string          `json:"key"`
		Models         *string         `json:"models"`
		Extra          json.RawMessage `json:"extra"`
		Proxy          *string         `json:"proxy"`
		RpmLimit       *int            `json:"rpm_limit"`
		RpmRampMinutes *int            `json:"rpm_ramp_minutes"`
	}
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	cl := nasubCaller(c)
	pol := channels.RelayPolicy{Proxy: req.Proxy, RpmLimit: req.RpmLimit, RpmRampMinutes: req.RpmRampMinutes}
	pending, err := s.SetKey(c.Request.Context(), cl, id, req.Key, req.Models, req.Extra, pol, int(cl.UserID), cl.Username)
	if err != nil {
		clientErr(&e.Api, err, "修改渠道失败")
		return
	}
	// 未能送达的站点如实上报（旧实现静默 ok，密钥轮换对离线站点未生效时无人知晓）
	fanOutOK(&e.Api, pending)
}

// RetryPlacement
//
//	@Summary      重试失败的投放
//	@Failure      503 {object} response.Response "上传暂停"
//	@Tags         nasub-channels
//	@Param        id       path  int  true  "渠道本地 id"
//	@Param        pool_id  path  int  true  "站点 id"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/{id}/placements/{pool_id}/retry [post]
func (e Channels) RetryPlacement(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	ready, err := channels.UploadsAvailable(c.Request.Context(), runtime.Orm())
	if err != nil {
		e.Error(http.StatusInternalServerError, err, "读取上传接收实例失败，请稍后重试")
		return
	}
	if !ready {
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": http.StatusServiceUnavailable, "msg": channels.UploadPausedMessage})
		return
	}
	s := channels.Service{}
	id, poolID, err := idAndPool(c)
	if err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	cl := nasubCaller(c)
	if err := s.RetryPlacement(c.Request.Context(), cl, id, int64(poolID), int(cl.UserID), cl.Username); err != nil {
		clientErr(&e.Api, err, "重试投放失败")
		return
	}
	e.OK(nil, "ok")
}

// ChannelTypes
//
//	@Summary      渠道类型
//	@Param        purpose query string false "upload 查询可接收的类型；upload-platforms 查询模型配置中启用的平台与分类目录"
//	@Tags         nasub-channels
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channel-types [get]
func (e Channels) ChannelTypes(c *gin.Context) {
	s := channels.Service{}
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	// Existing channel views still use the historical type list for filtering and editing.
	purpose := c.Query("purpose")
	if purpose == "upload-platforms" {
		var platforms service.ModelPlatforms
		if err := e.MakeService(&platforms.Service).Errors; err != nil {
			e.Error(http.StatusInternalServerError, err, "获取上传平台目录失败")
			return
		}
		rows, err := platforms.UploadCatalogue(c.Request.Context())
		if err != nil {
			e.Error(http.StatusInternalServerError, err, "获取上传平台目录失败")
			return
		}
		e.OK(rows, "ok")
		return
	}
	if purpose == "upload" {
		ready, err := channels.UploadsAvailable(c.Request.Context(), runtime.Orm())
		if err != nil {
			e.Error(http.StatusInternalServerError, err, "读取上传接收实例失败，请稍后重试")
			return
		}
		if !ready {
			e.OK([]any{}, "ok")
			return
		}
	}
	var out []map[string]any
	var err error
	if purpose == "upload" {
		out, err = s.Types(c.Request.Context(), nasubCaller(c))
	} else {
		out, err = s.EditingTypes(c.Request.Context(), nasubCaller(c))
	}
	if err != nil {
		e.Error(500, err, "获取渠道类型失败")
		return
	}
	e.OK(out, "ok")
}

// PoolNames
//
//	@Summary      站点名称列表
//	@Tags         nasub-channels
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/pool-names [get]
func (e Channels) PoolNames(c *gin.Context) {
	s := channels.Service{}
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	e.OK(s.PoolNames(c.Request.Context()), "ok")
}

// Supplies
//
//	@Summary      上传主表（批次）列表（分页）
//	@Description  一次上号提交一行：配置 + 子表渠道汇总（渠道数与已用/已结/待结）；sync_errors 为子渠道同步问题汇总（推送未收敛/上架配置不完整/自动禁用，每渠道一条，封顶 20 条，sync_error_count 为总数）；点标识按 supply_id 取子表渠道明细
//	@Tags         nasub-channels
//	@Param        label      query  string  false  "标识模糊匹配"
//	@Param        supply_id  query  int     false  "本系统批次 ID 精确筛选"
//	@Param        grouped    query  bool    false  "分组统计：批次区间消费、最新上传统计和全筛选集汇总"
//	@Param        category_code query string false "按密钥格式编码精确筛选批次与汇总"
//	@Param        start_date query  string  false  "UTC 起始日期（YYYY-MM-DD），与结束日期同时提供，缺省当月至今"
//	@Param        end_date   query  string  false  "UTC 结束日期（含）"
//	@Param        type       query  int     false  "渠道分类"
//	@Param        status     query  int     false  "批次意向状态：1 启用 / 2 停用"
//	@Param        user_id    query  int     false  "按供应商过滤（管理员任意，总代含名下家族；供应商限本人或总代名下家族）"
//	@Param        lost       query  bool    false  "只看失联批次：存在主表/子表/远端状态未收敛的渠道（失联渠道页）"
//	@Param        pageIndex  query  int     false  "页码，从 1 起"
//	@Param        pageSize   query  int     false  "每页条数"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/supplies [get]
func (e Channels) Supplies(c *gin.Context) {
	s := channels.Service{}
	req := dto.SuppliesGetPageReq{}
	if err := e.MakeContext(c).MakeOrm().Bind(&req, binding.Query).Errors; err != nil {
		e.Errors = err
		return
	}
	if req.UserID < 0 {
		e.Error(400, nil, "无效的 user_id")
		return
	}
	q := channels.SuppliesQuery{
		Label: req.Label, Type: req.Type, CategoryCode: req.CategoryCode, Status: req.Status, UserID: req.UserID,
		SupplyID: req.SupplyID, Grouped: req.Grouped, LostOnly: req.Lost, PageIndex: req.GetPageIndex(), PageSize: req.GetPageSize(),
	}
	caller := nasubCaller(c)
	list, count, err := s.ListSupplies(c.Request.Context(), caller, q)
	if err != nil {
		clientErr(&e.Api, err, "获取上传批次失败")
		return
	}
	if len(list) > 0 {
		catalog, err := service.LoadChannelCatalog(e.Orm.WithContext(c.Request.Context()))
		if err != nil {
			clientErr(&e.Api, err, "获取渠道分类失败")
			return
		}
		for i := range list {
			catalog.Resolve(&list[i].Classification)
		}
	}
	data := gin.H{"list": list, "count": count, "pageIndex": req.GetPageIndex(), "pageSize": req.GetPageSize()}
	if req.Grouped {
		summary, err := s.PopulateGroupedSupplies(c.Request.Context(), caller, q, list, req.StartDate, req.EndDate)
		if err != nil {
			clientErr(&e.Api, err, "获取批次分组统计失败")
			return
		}
		data["summary"] = summary
	}
	e.OK(data, "ok")
}

func pathID(c *gin.Context) (int, error) {
	return strconv.Atoi(c.Param("id"))
}

func idAndPool(c *gin.Context) (id, poolID int, err error) {
	if id, err = pathID(c); err != nil {
		return 0, 0, err
	}
	// 0 或负数不是渠道 id：放下去会退化成"列表第一条"，命中别人的渠道。
	if id <= 0 {
		return 0, 0, errors.New("渠道 id 无效")
	}
	if raw := c.Param("pool_id"); raw != "" {
		if poolID, err = strconv.Atoi(raw); err != nil {
			return 0, 0, err
		}
		return id, poolID, nil
	}
	if raw := c.Query("pool_id"); raw != "" {
		if poolID, err = strconv.Atoi(raw); err != nil {
			return 0, 0, err
		}
	}
	return id, poolID, nil
}

// ResyncStart
//
//	@Summary      触发全量复刻
//	@Description  一次性批量回读全部站点的渠道实况（状态+消耗）进快照列；同一时刻一个任务，worker 的复刻执行器执行
//	@Tags         nasub-channels
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/resync [post]
func (e Channels) ResyncStart(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	cl := nasubCaller(c)
	job, err := channels.Service{}.ResyncStart(c.Request.Context(), cl, int(cl.UserID), cl.Username)
	if err != nil {
		clientErr(&e.Api, err, "触发全量复刻失败")
		return
	}
	e.OK(gin.H{"job": job}, "全量复刻已开始，worker 的复刻执行器按站点×页铺开")
}

// ResyncStatus
//
//	@Summary      全量复刻进度
//	@Description  最近一次全量复刻任务的台账（running/done/failed 与页级进度）
//	@Tags         nasub-channels
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/channels/resync [get]
func (e Channels) ResyncStatus(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	job, err := channels.Service{}.ResyncStatus(c.Request.Context(), nasubCaller(c))
	if err != nil {
		clientErr(&e.Api, err, "获取全量复刻进度失败")
		return
	}
	e.OK(gin.H{"job": job}, "ok")
}
