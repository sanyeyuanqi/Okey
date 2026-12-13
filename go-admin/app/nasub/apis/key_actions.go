package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"

	"go-admin/app/nasub/service/channels"
)

func (e Channels) DeleteManagedKey(c *gin.Context) {
	e.managedKeyAction(c, true)
}

func (e Channels) ResetManagedRedirects(c *gin.Context) {
	e.managedKeyAction(c, false)
}

func (e Channels) managedKeyAction(c *gin.Context, remove bool) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Errors = err
		return
	}
	caller := nasubCaller(c)
	if caller.Supplier || !caller.AllData || caller.UserID <= 0 || user.GetRoleName(c) != "admin" {
		e.Error(http.StatusForbidden, nil, "仅超级管理员可执行此操作")
		return
	}
	id, err := pathID(c)
	if err != nil || id <= 0 {
		e.Error(http.StatusBadRequest, nil, "无效的渠道 ID")
		return
	}
	var pending []int64
	s := channels.Service{}
	if remove {
		pending, err = s.SoftDelete(c.Request.Context(), caller, id, int(caller.UserID), caller.Username)
	} else {
		pending, err = s.SyncKeyRedirects(c.Request.Context(), caller, id)
	}
	if err != nil {
		clientErr(&e.Api, err, "渠道操作失败")
		return
	}
	fanOutOK(&e.Api, pending)
}
