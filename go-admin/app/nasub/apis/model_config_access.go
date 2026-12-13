package apis

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/jwtauth/user"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"
	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"

	"go-admin/common/middleware"
)

// Model configuration tabs inherit the deployed type-models grants. A grant
// for a single numeric type does not authorize replacing global configuration.
func initModelConfigService(e *api.Api, c *gin.Context, write bool, s *coreservice.Service) bool {
	if err := e.MakeContext(c).Errors; err != nil {
		return false
	}
	path, method := "/api/v1/nasub/type-models", http.MethodGet
	if write {
		path, method = "/api/v1/nasub/type-models/:channel_type", http.MethodPut
	}
	if user.GetRoleName(c) != "admin" && sdk.Runtime.GetCasbinByTenant(c.Request.Host) == nil {
		e.Error(500, nil, "权限服务暂不可用")
		return false
	}
	allowed, err := middleware.EnforceRoleFor(c, path, method)
	if err != nil {
		e.Error(500, err, "权限检查失败")
		return false
	}
	if !allowed {
		e.Error(403, nil, "没有模型配置的查看或编辑权限")
		return false
	}
	if err := e.MakeOrm().MakeService(s).Errors; err != nil {
		e.Error(500, err, "数据库连接不可用")
		return false
	}
	return true
}
