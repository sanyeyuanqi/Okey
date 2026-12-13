package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"go-admin/app/nasub/apis"
	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerAmountSyncRouter)
}

func registerAmountSyncRouter(v1 *gin.RouterGroup, auth *jwt.GinJWTMiddleware) {
	api := apis.KeyAmountSync{}
	r := v1.Group("/nasub/key-management").Use(auth.MiddlewareFunc(), middleware.AuthCheckRole(),
		nasubmw.SupplierGuard(), nasubmw.WorkbenchGuard(), nasubmw.Audit())
	r.GET("/amount-sync", api.Status)
	r.POST("/amount-sync", api.Start)
}
