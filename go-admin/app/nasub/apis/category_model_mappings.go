package apis

import (
	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/dto"
)

type CategoryModelMappings struct{ api.Api }

func (e *CategoryModelMappings) mappingService(c *gin.Context, write bool) (*service.CategoryModelMappings, bool) {
	s := &service.CategoryModelMappings{}
	return s, initModelConfigService(&e.Api, c, write, &s.Service)
}

// List returns complete active category mapping configuration.
// @Summary 分类模型映射列表
// @Tags nasub-type-models
// @Security Bearer
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/category-model-mappings [get]
func (e CategoryModelMappings) List(c *gin.Context) {
	s, ok := e.mappingService(c, false)
	if !ok {
		return
	}
	rows, err := s.List(c.Request.Context())
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(rows, "ok")
}

// Save replaces one category's mapping defaults; an empty array clears them.
// @Summary 保存分类模型映射
// @Tags nasub-type-models
// @Security Bearer
// @Param category_code path string true "分类编码（兼容旧编码）"
// @Param body body dto.CategoryModelMappingsSaveReq true "公开模型名称到上游模型ID的映射"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/category-model-mappings/{category_code} [put]
func (e CategoryModelMappings) Save(c *gin.Context) {
	s, ok := e.mappingService(c, true)
	if !ok {
		return
	}
	var req dto.CategoryModelMappingsSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	view, err := s.Save(c.Request.Context(), c.Param("category_code"), req, user.GetUserId(c), user.GetUserName(c))
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(view, "ok")
}
