package apis

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/dto"
)

type ModelPlatforms struct{ api.Api }

// CreateCategory creates a configuration category and adds it to this platform.
// @Summary 创建模型分类并绑定当前平台
// @Tags nasub-type-models
// @Security Bearer
// @Param id path int true "平台编号"
// @Param body body dto.ModelPlatformCategoryCreateReq true "分类名称和编码"
// @Success 200 {object} response.Response{data=dto.ModelPlatformView}
// @Router /api/v1/nasub/model-platforms/{id}/categories [post]
func (e ModelPlatforms) CreateCategory(c *gin.Context) {
	s, ok := e.platformService(c, true)
	if !ok {
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		e.Error(400, nil, "平台编号无效")
		return
	}
	var req dto.ModelPlatformCategoryCreateReq
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	view, err := s.CreateCategory(c.Request.Context(), id, req, user.GetUserId(c), user.GetUserName(c))
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(view, "ok")
}

// RemoveCategory detaches this category from one platform.
// @Summary 解除模型分类与平台的绑定
// @Tags nasub-type-models
// @Security Bearer
// @Param id path int true "平台编号"
// @Param code path string true "分类编码"
// @Success 200 {object} response.Response{data=dto.ModelPlatformView}
// @Router /api/v1/nasub/model-platforms/{id}/categories/{code} [delete]
func (e ModelPlatforms) RemoveCategory(c *gin.Context) {
	s, ok := e.platformService(c, true)
	if !ok {
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		e.Error(400, nil, "平台编号无效")
		return
	}
	view, err := s.RemoveCategory(c.Request.Context(), id, c.Param("code"), user.GetUserId(c), user.GetUserName(c))
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(view, "ok")
}

func (e *ModelPlatforms) platformService(c *gin.Context, write bool) (*service.ModelPlatforms, bool) {
	s := &service.ModelPlatforms{}
	return s, initModelConfigService(&e.Api, c, write, &s.Service)
}

// List returns operator-defined model-platform groups.
// @Summary 模型配置的平台分组列表
// @Tags nasub-type-models
// @Security Bearer
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/model-platforms [get]
func (e ModelPlatforms) List(c *gin.Context) {
	s, ok := e.platformService(c, false)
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

// Save creates or fully replaces a platform's name and category memberships.
// @Summary 保存模型配置的平台分组
// @Tags nasub-type-models
// @Security Bearer
// @Param body body dto.ModelPlatformSaveReq true "平台名称和分类编码"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/model-platforms [post]
// @Router /api/v1/nasub/model-platforms/{id} [put]
func (e ModelPlatforms) Save(c *gin.Context) {
	s, ok := e.platformService(c, true)
	if !ok {
		return
	}
	id := 0
	if c.Request.Method == http.MethodPut {
		var err error
		id, err = strconv.Atoi(c.Param("id"))
		if err != nil || id <= 0 {
			e.Error(400, nil, "平台编号无效")
			return
		}
	}
	var req dto.ModelPlatformSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	row, err := s.Save(c.Request.Context(), id, req, user.GetUserId(c), user.GetUserName(c))
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(row, "ok")
}

// Status updates a platform's enabled flag without replacing its categories.
// @Summary 启用或停用模型平台
// @Tags nasub-type-models
// @Security Bearer
// @Param id path int true "平台编号"
// @Param body body dto.ModelPlatformStatusReq true "平台启用状态"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/model-platforms/{id}/status [put]
func (e ModelPlatforms) Status(c *gin.Context) {
	s, ok := e.platformService(c, true)
	if !ok {
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		e.Error(400, nil, "平台编号无效")
		return
	}
	var req dto.ModelPlatformStatusReq
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	view, err := s.SetStatus(c.Request.Context(), id, req, user.GetUserId(c), user.GetUserName(c))
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(view, "ok")
}

// Delete removes only the operator-defined group and its bindings.
// @Summary 删除模型配置的平台分组
// @Tags nasub-type-models
// @Security Bearer
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/model-platforms/{id} [delete]
func (e ModelPlatforms) Delete(c *gin.Context) {
	s, ok := e.platformService(c, true)
	if !ok {
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		e.Error(400, nil, "平台编号无效")
		return
	}
	if err := s.Delete(c.Request.Context(), id, user.GetUserId(c), user.GetUserName(c)); err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(nil, "ok")
}
