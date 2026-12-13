package apis

import (
	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/dto"
)

type AWSModelRedirects struct{ api.Api }

// Get reads regional AWS model redirects.
// @Summary 查看 AWS 模型重定向
// @Tags nasub-type-models
// @Security Bearer
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/aws-model-redirects [get]
func (e AWSModelRedirects) Get(c *gin.Context) {
	s := service.AWSModelRedirects{}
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

// Save replaces all three regional redirect maps together.
// @Summary 保存 AWS 模型重定向
// @Tags nasub-type-models
// @Security Bearer
// @Param body body dto.AWSModelRedirectSettings true "分组模型映射"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/aws-model-redirects [put]
func (e AWSModelRedirects) Save(c *gin.Context) {
	s := service.AWSModelRedirects{}
	if !initModelConfigService(&e.Api, c, true, &s.Service) {
		return
	}
	var req dto.AWSModelRedirectSettings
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
