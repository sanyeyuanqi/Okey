package apis

import (
	"encoding/json"
	"io"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/dto"
)

type ModelCategories struct{ api.Api }

// Update changes only the shared category's display name.
// @Summary 修改共享分类显示名
// @Tags nasub-type-models
// @Security Bearer
// @Param code path string true "分类编码"
// @Param body body dto.ModelCategoryUpdateReq true "分类显示名"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/model-categories/{code} [patch]
func (e ModelCategories) Update(c *gin.Context) {
	s := service.ModelCategories{}
	if !initModelConfigService(&e.Api, c, true, &s.Service) {
		return
	}
	var req dto.ModelCategoryUpdateReq
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		e.Error(400, err, "请仅提交分类显示名 name")
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		e.Error(400, err, "请提交一个 JSON 对象")
		return
	}
	if err := s.Update(c.Request.Context(), c.Param("code"), req, user.GetUserId(c), user.GetUserName(c)); err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(nil, "ok")
}
