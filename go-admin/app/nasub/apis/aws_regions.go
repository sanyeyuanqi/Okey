package apis

import (
	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/dto"
)

type AWSRegions struct{ api.Api }

// Get reads the three configured AWS region buckets.
// @Summary 查看 AWS 区域配置
// @Tags nasub-type-models
// @Security Bearer
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/aws-regions [get]
func (e AWSRegions) Get(c *gin.Context) {
	s := service.AWSRegions{}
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

// Save replaces all AWS region buckets together.
// @Summary 保存 AWS 区域配置
// @Tags nasub-type-models
// @Security Bearer
// @Param body body dto.AWSRegionSettingsSaveReq true "区域分组与启停状态"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/aws-regions [put]
func (e AWSRegions) Save(c *gin.Context) {
	s := service.AWSRegions{}
	if !initModelConfigService(&e.Api, c, true, &s.Service) {
		return
	}
	var req dto.AWSRegionSettingsSaveReq
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	settings, err := s.Save(c.Request.Context(), req, user.GetUserId(c))
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(settings, "ok")
}
