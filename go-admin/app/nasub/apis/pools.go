package apis

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"

	"github.com/go-admin-team/go-admin-core/v2/sdk/api"
	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/dto"
)

type Pools struct {
	api.Api
}

// Remove deletes the local instance configuration.
//
//	@Summary      删除本地站点配置
//	@Tags         nasub-pools
//	@Param        id path int true "站点 id"
//	@Security     Bearer
//	@Success      200 {object} response.Response
//	@Router       /api/v1/nasub/pools/{id} [delete]
func (e Pools) Remove(c *gin.Context) {
	s := service.Pools{}
	req := dto.PoolsGetReq{}
	if err := e.MakeContext(c).MakeOrm().Bind(&req, nil).MakeService(&s.Service).Errors; err != nil {
		e.Errors = err
		return
	}
	if err := s.Remove(c.Request.Context(), req.Id, user.GetUserId(c), user.GetUserName(c)); err != nil {
		e.clientErr(c, err, "删除站点失败")
		return
	}
	e.OK(nil, "删除站点成功")
}

// clientErr answers a connection.Error with its own status and text, and
// everything else as an internal error that quotes nothing.
func (e Pools) clientErr(c *gin.Context, err error, msg string) {
	var ce *connection.Error
	if errors.As(err, &ce) {
		e.Error(ce.Status, err, ce.Msg)
		return
	}
	if errors.Is(err, connection.ErrConflict) {
		e.Error(http.StatusConflict, err, connection.ErrConflict.Error())
		return
	}
	e.Error(500, err, msg)
}

// GetPage
//
//	@Summary      站点列表
//	@Description  凭据只显示是否已设置与 key 库 host；运行状态来自当前连接集
//	@Tags         nasub-pools
//	@Param        name  query  string  false  "名称包含"
//	@Security    Bearer
//	@Success      200  {object} response.Response{data=response.Page{list=[]dto.PoolView}}
//	@Router       /api/v1/nasub/pools [get]
func (e Pools) GetPage(c *gin.Context) {
	s := service.Pools{}
	req := dto.PoolsGetPageReq{}
	list := make([]dto.PoolView, 0)
	var count int64
	err := e.MakeContext(c).MakeOrm().Bind(&req, binding.Query).MakeService(&s.Service).Errors
	if err != nil {
		e.Errors = err
		return
	}
	if err := s.GetPage(&req, &list, &count); err != nil {
		e.Error(500, err, "获取站点列表失败")
		return
	}
	e.PageOK(list, int(count), req.GetPageIndex(), req.GetPageSize(), "ok")
}

// Get
//
//	@Summary      站点详情
//	@Tags         nasub-pools
//	@Param        id  path  int  true  "站点 id"
//	@Security    Bearer
//	@Success      200  {object} response.Response{data=dto.PoolView}
//	@Router       /api/v1/nasub/pools/{id} [get]
func (e Pools) Get(c *gin.Context) {
	s := service.Pools{}
	req := dto.PoolsGetReq{}
	var out dto.PoolView
	err := e.MakeContext(c).MakeOrm().Bind(&req, nil).MakeService(&s.Service).Errors
	if err != nil {
		e.Errors = err
		return
	}
	if err := s.Get(req.Id, &out); err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(out, "ok")
}

func (e *Pools) readInstance(c *gin.Context) (*service.Pools, int) {
	e.MakeContext(c)
	var req dto.PoolsGetReq
	if err := c.ShouldBindUri(&req); err != nil || req.Id <= 0 {
		e.Error(http.StatusBadRequest, err, "实例 ID 无效")
		return nil, 0
	}
	s := &service.Pools{}
	if err := e.MakeOrm().MakeService(&s.Service).Errors; err != nil {
		e.Error(http.StatusInternalServerError, err, "读取实例配置失败")
		return nil, 0
	}
	return s, req.Id
}

// UpstreamGroups reads the group names configured on the selected instance.
//
//	@Summary      获取实例的上游分组
//	@Tags         nasub-pools
//	@Param        id  path int true "实例 ID"
//	@Security     Bearer
//	@Success      200 {object} response.Response{data=[]string}
//	@Router       /api/v1/nasub/pools/{id}/upstream-groups [get]
func (e Pools) UpstreamGroups(c *gin.Context) {
	s, id := e.readInstance(c)
	if s == nil {
		return
	}
	groups, err := s.UpstreamGroups(c.Request.Context(), id)
	if err != nil {
		e.clientErr(c, err, "获取上游分组失败")
		return
	}
	e.OK(groups, "ok")
}

// PushRuleHistory lists saved rule revisions for one instance.
//
//	@Summary      查看实例推送规则修改记录
//	@Description  按版本倒序返回修改人、修改时间和修改前后的规则。
//	@Tags         nasub-pools
//	@Param        id        path   int true  "实例 ID"
//	@Param        pageIndex query  int false "页码，从 1 开始"
//	@Param        pageSize  query  int false "每页条数，默认 10，最多 1000"
//	@Security     Bearer
//	@Success      200 {object} response.Response{data=response.Page{list=[]dto.PoolPushRuleHistory}}
//	@Router       /api/v1/nasub/pools/{id}/push-rules/history [get]
func (e Pools) PushRuleHistory(c *gin.Context) {
	s, id := e.readInstance(c)
	if s == nil {
		return
	}
	var page dto.Pagination
	if err := c.ShouldBindQuery(&page); err != nil {
		e.Error(http.StatusBadRequest, err, "分页参数无效")
		return
	}
	pageIndex, pageSize := page.GetPageIndex(), page.GetPageSize()
	list, count, err := s.PushRuleHistory(c.Request.Context(), id, pageIndex, pageSize)
	if err != nil {
		e.clientErr(c, err, "获取实例修改记录失败")
		return
	}
	e.PageOK(list, int(count), pageIndex, pageSize, "ok")
}

// Insert
//
//	@Summary      新建站点
//	@Description  凭据落库后热重载；名称与地址全局唯一
//	@Tags         nasub-pools
//	@Accept       json
//	@Param        body  body  dto.PoolsInsertReq  true  "站点表单"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/pools [post]
func (e Pools) Insert(c *gin.Context) {
	s := service.Pools{}
	req := dto.PoolsInsertReq{}
	if err := e.MakeContext(c).MakeOrm().MakeService(&s.Service).Errors; err != nil {
		e.Error(http.StatusInternalServerError, err, "新建站点失败")
		return
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(http.StatusBadRequest, err, "站点参数无效")
		return
	}
	id, fields, err := s.Insert(c.Request.Context(), &req, user.GetUserId(c), user.GetUserName(c))
	if err != nil {
		e.clientErr(c, err, "新建站点失败")
		return
	}
	e.OK(gin.H{"id": id, "fields": fields}, "新建站点成功")
}

// Update
//
//	@Summary      修改站点
//	@Description  修改推送规则时提交读取到的 intake_revision；版本冲突返回 409。更改实例地址时须确认并提交新凭据。
//	@Tags         nasub-pools
//	@Accept       json
//	@Param        id    path  int                 true  "站点 id"
//	@Param        body  body  dto.PoolsUpdateReq  true  "站点表单"
//	@Security    Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/pools/{id} [put]
func (e Pools) Update(c *gin.Context) {
	s := service.Pools{}
	req := dto.PoolsUpdateReq{}
	if err := e.MakeContext(c).MakeOrm().MakeService(&s.Service).Errors; err != nil {
		e.Error(http.StatusInternalServerError, err, "修改站点失败")
		return
	}
	if err := c.ShouldBindUri(&req); err != nil || req.Id <= 0 {
		e.Error(http.StatusBadRequest, err, "实例 ID 无效")
		return
	}
	if err := c.ShouldBindJSON(&req.PoolsControl); err != nil {
		e.Error(http.StatusBadRequest, err, "站点参数无效")
		return
	}
	fields, err := s.Update(c.Request.Context(), &req, user.GetUserId(c), user.GetUserName(c))
	if err != nil {
		e.clientErr(c, err, "修改站点失败")
		return
	}
	e.OK(gin.H{"fields": fields}, "修改站点成功")
}
