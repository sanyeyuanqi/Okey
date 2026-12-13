package apis

import (
	"context"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"gorm.io/gorm"

	"go-admin/app/nasub/middleware"
	"go-admin/app/nasub/service/channels"
)

func (e Channels) readUploadTasks(c *gin.Context, query url.Values) {
	c.Set(middleware.UploadTaskRead, true)
	if query.Has("async") || (query.Has("upload_task") && query.Has("upload_tasks")) {
		e.Error(http.StatusBadRequest, nil, "请单独查询上传任务")
		return
	}
	owner := int64(user.GetUserId(c))
	if owner <= 0 {
		e.Error(http.StatusUnauthorized, nil, "请先登录")
		return
	}
	ctx := c.Request.Context()
	if query.Has("upload_tasks") {
		if len(query["upload_tasks"]) != 1 || query.Get("upload_tasks") != "1" {
			e.Error(http.StatusBadRequest, nil, "任务列表参数无效")
			return
		}
		jobs, err := channels.ListUploadJobs(ctx, e.Orm, owner)
		if err != nil {
			clientErr(&e.Api, err, "读取上传任务失败")
			return
		}
		e.OK(jobs, "ok")
		return
	}
	id := query.Get("upload_task")
	if len(query["upload_task"]) != 1 || id == "" || len(id) > 64 {
		e.Error(http.StatusBadRequest, nil, "上传任务标识无效")
		return
	}
	job, err := channels.GetUploadJob(ctx, e.Orm, owner, id)
	if err != nil {
		clientErr(&e.Api, err, "读取上传任务失败")
		return
	}
	e.OK(job, "ok")
}

// Background failures complete after the HTTP request has already succeeded.
// The request middleware records refusals from synchronous submissions.
func runUploadJob(ctx context.Context, db *gorm.DB, cl channels.Caller, req channels.CreateRequest) (channels.CreateResult, error) {
	made, err := createChannelWithAudit(ctx, db, cl, req)
	if err != nil {
		channels.AuditUploadFailure(ctx, db, cl, req.Type, err)
	}
	return made, err
}
