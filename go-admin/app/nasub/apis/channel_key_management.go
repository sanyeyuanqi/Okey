package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"

	"go-admin/app/nasub/service/channels"
)

func (e Channels) BatchSetAdminTag(c *gin.Context) {
	if !e.keyManagementScope(c) {
		return
	}
	var req struct {
		IDs []int   `json:"ids"`
		Tag *string `json:"tag"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(&req); err != nil || req.Tag == nil {
		e.Error(http.StatusBadRequest, err, "请选择渠道并填写标签，清空请传空字符串")
		return
	}
	n, err := (channels.Service{}).BatchSetAdminTag(c.Request.Context(), e.Orm, nasubCaller(c), req.IDs, *req.Tag)
	if err != nil {
		clientErr(&e.Api, err, "保存渠道标签失败")
		return
	}
	e.OK(gin.H{"updated": n}, "渠道标签已保存")
}

func (e Channels) SetChannelBoost(c *gin.Context) {
	if !e.keyManagementScope(c) {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024)
	if err := c.ShouldBindJSON(&req); err != nil || req.Enabled == nil {
		e.Error(http.StatusBadRequest, err, "请选择是否开启优先调度")
		return
	}
	e.syncChannelPriority(c, req.Enabled)
}

func (e Channels) RecalculateChannelPriority(c *gin.Context) {
	if e.keyManagementScope(c) {
		e.syncChannelPriority(c, nil)
	}
}

func (e *Channels) keyManagementScope(c *gin.Context) bool {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return false
	}
	if user.GetRoleName(c) != "admin" || dataScopeOf(c) != "1" {
		e.Error(http.StatusForbidden, nil, "需要超级管理员的全部数据权限")
		return false
	}
	return true
}

func (e Channels) syncChannelPriority(c *gin.Context, boost *bool) {
	id, err := pathID(c)
	if err != nil || id <= 0 {
		e.Error(http.StatusBadRequest, err, "渠道 ID 无效")
		return
	}
	result, err := (channels.Service{}).SyncPriority(c.Request.Context(), e.Orm, nasubCaller(c), id, boost)
	if err != nil {
		clientErr(&e.Api, err, "同步渠道优先级失败")
		return
	}
	if result.AllSynced {
		e.OK(result, "优先级已同步")
		return
	}
	e.OK(result, "有站点尚未确认目标优先级")
}
