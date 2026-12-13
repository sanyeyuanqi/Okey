package apis

import (
	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/dto"
)

type BaseURLAllowlist struct{ api.Api }

// Get reads the configured supplier endpoint patterns.
// @Summary 查看 地址白名单
// @Tags nasub-type-models
// @Security Bearer
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/base-url-allowlist [get]
func (e BaseURLAllowlist) Get(c *gin.Context) {
	s := service.BaseURLAllowlist{}
	if !initModelConfigService(&e.Api, c, false, &s.Service) {
		return
	}
	settings, err := s.Get(c.Request.Context())
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(settings, "ok")
}

// Save replaces one category's endpoint patterns.
// @Summary 保存 地址白名单
// @Tags nasub-type-models
// @Security Bearer
// @Param category_code path string true "渠道分类码"
// @Param body body dto.BaseURLAllowlistSaveReq true "地址规则"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/base-url-allowlist/{category_code} [put]
func (e BaseURLAllowlist) Save(c *gin.Context) {
	s := service.BaseURLAllowlist{}
	if !initModelConfigService(&e.Api, c, true, &s.Service) {
		return
	}
	var req dto.BaseURLAllowlistSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	settings, err := s.Save(c.Request.Context(), c.Param("category_code"), req, user.GetUserId(c))
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(settings, "ok")
}
