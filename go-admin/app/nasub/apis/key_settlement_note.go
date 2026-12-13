package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"

	"go-admin/app/nasub/service/channels"
)

// SetKeySettlementNote
//
//	@Summary      保存渠道结算备注
//	@Tags         nasub-channels
//	@Accept       json
//	@Param        id   path int    true "渠道 ID"
//	@Param        body body object true "结算备注，空字符串清空"
//	@Security     Bearer
//	@Success      200 {object} response.Response
//	@Router       /api/v1/nasub/key-management/{id}/settlement-note [post]
func (e Channels) SetKeySettlementNote(c *gin.Context) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	caller := nasubCaller(c)
	if caller.Supplier || !caller.AllData || caller.UserID <= 0 || user.GetRoleName(c) != "admin" {
		e.Error(http.StatusForbidden, nil, "仅全部数据超级管理员可编辑结算备注")
		return
	}
	id, err := pathID(c)
	if err != nil || id <= 0 {
		e.Error(http.StatusBadRequest, nil, "无效的渠道 ID")
		return
	}
	var req struct {
		Note *string `json:"settlement_note"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(&req); err != nil || req.Note == nil {
		e.Error(http.StatusBadRequest, nil, "请输入结算备注，清空请传空字符串")
		return
	}
	if err := (channels.Service{}).SetKeySettlementNote(c.Request.Context(), e.Orm, caller, id, *req.Note); err != nil {
		clientErr(&e.Api, err, "保存结算备注失败")
		return
	}
	e.OK(nil, "结算备注已保存")
}
