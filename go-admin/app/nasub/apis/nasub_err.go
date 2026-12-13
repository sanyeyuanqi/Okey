package apis

import (
	"errors"

	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/service"
)

func nasubBizErr(e *api.Api, err error) {
	var ve service.ValidationError
	if errors.As(err, &ve) {
		e.Error(400, err, ve.Error())
		return
	}
	e.Error(500, err, "操作失败，请稍后再试")
}
