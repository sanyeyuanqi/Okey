package router

import (
	"go-admin/app/nasub/apis"

	"github.com/gin-gonic/gin"
)

func init() {
	routerNoCheckRole = append(routerNoCheckRole, registerPingRouter)
}

// registerPingRouter 是免鉴权探针。它存在的第一个用途是实测 NoCheckRole
// 组在引擎级中间件下的行为——WithContextDb 对未配置 Host 的取库、Sentinel
// 对该路径的限流——即设计文档 §4.3 的 C2 验证项；后续 brand 等公开路由沿
// 用同一个组。
func registerPingRouter(v1 *gin.RouterGroup) {
	api := apis.Ping{}
	r := v1.Group("/nasub")
	{
		r.GET("/ping", api.Ping)
	}
}
