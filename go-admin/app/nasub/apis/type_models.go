package apis

import (
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/dto"
)

type TypeModels struct {
	api.Api
}

// List
//
//	@Summary      可选模型清单
//	@Description  默认返回已配置数字类型；includeCategories=true 时追加启用的补充分类及其模型清单
//	@Tags         nasub-type-models
//	@Security     Bearer
//	@Param        includeCategories query bool false "追加补充分类别（仅配置）"
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/type-models [get]
func (e TypeModels) List(c *gin.Context) {
	s := service.TypeModels{}
	req := dto.TypeModelsGetReq{}
	if err := e.MakeContext(c).MakeOrm().MakeService(&s.Service).Errors; err != nil {
		e.Errors = err
		return
	}
	if err := c.ShouldBindQuery(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	out, err := s.ListWithCategories(c.Request.Context(), req.IncludeCategories)
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(out, "ok")
}

// Save
//
//	@Summary      保存可选模型
//	@Description  保存数字渠道类型或支持的补充分类别模型清单；不能为空或全部停用；审计留痕
//	@Tags         nasub-type-models
//	@Accept       json
//	@Param        channel_type  path  string                     true  "数字渠道号或支持的补充分类别编码"
//	@Param        body          body  dto.TypeModelsSaveReq      true  "models：逗号分隔清单"
//	@Security     Bearer
//	@Success      200  {object} response.Response
//	@Router       /api/v1/nasub/type-models/{channel_type} [put]
func (e TypeModels) Save(c *gin.Context) {
	s := service.TypeModels{}
	req := dto.TypeModelsSaveReq{}
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	// The target is server-owned URI data; body fields cannot redirect a save.
	if channelType, err := strconv.Atoi(c.Param("channel_type")); err == nil {
		req.ChannelType = channelType
	} else {
		req.CategoryCode = c.Param("channel_type")
	}
	if err := e.MakeService(&s.Service).Errors; err != nil {
		e.Errors = err
		return
	}
	if req.ChannelType == models.OpenRouterChannelType {
		view, err := s.SaveOpenRouter(c.Request.Context(), req, user.GetUserId(c), user.GetUserName(c))
		if err != nil {
			nasubBizErr(&e.Api, err)
			return
		}
		e.OK(view, "ok")
		return
	}
	if err := s.Save(c.Request.Context(), req, user.GetUserId(c), user.GetUserName(c)); err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(nil, "ok")
}
