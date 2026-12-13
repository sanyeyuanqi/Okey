package apis

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/requestlog"
)

type KeyAmountSync struct {
	api.Api
}

// AmountSync
//
//	@Summary	读取用量金额同步状态
//	@Tags		nasub-channels
//	@Security	Bearer
//	@Success	200 {object} response.Response
//	@Router		/api/v1/nasub/key-management/amount-sync [get]
func (e KeyAmountSync) Status(c *gin.Context) {
	e.serve(c, false)
}

// Start
//
//	@Summary	提交额外一轮金额同步
//	@Tags		nasub-channels
//	@Security	Bearer
//	@Success	200 {object} response.Response
//	@Router		/api/v1/nasub/key-management/amount-sync [post]
func (e KeyAmountSync) Start(c *gin.Context) {
	e.serve(c, true)
}

func (e *KeyAmountSync) serve(c *gin.Context, start bool) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Error(http.StatusInternalServerError, err, "数据库连接获取失败")
		return
	}
	if user.GetUserId(c) <= 0 || user.GetRoleName(c) != "admin" || dataScopeOf(c) != "1" {
		e.Error(http.StatusForbidden, nil, "仅全部数据管理员可使用金额同步")
		return
	}
	ctx := c.Request.Context()
	tune, pools := runtime.Tune(), runtime.Pools()
	if start {
		if err := requestlog.EnqueueAmountSync(ctx, e.Orm, pools, tune.RequestLog, time.Now().Unix()); err != nil {
			switch {
			case errors.Is(err, requestlog.ErrAmountSyncBusy):
				e.Error(http.StatusConflict, nil, "金额同步正在排队或进行中")
			case errors.Is(err, requestlog.ErrAmountSyncUnavailable):
				e.Error(http.StatusConflict, nil, "消费日志同步未启用或没有可同步的站点")
			default:
				e.Error(http.StatusInternalServerError, err, "提交金额同步失败")
			}
			return
		}
	}
	state, err := requestlog.GetAmountSyncStatus(ctx, e.Orm, pools, tune.RequestLog, tune.RequestLogEvery)
	if err != nil {
		e.Error(http.StatusInternalServerError, err, "获取金额同步状态失败")
		return
	}
	e.OK(state, "ok")
}
