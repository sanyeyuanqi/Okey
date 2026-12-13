package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"go-admin/app/nasub/apis"
	nasubmw "go-admin/app/nasub/middleware"
)

func init() { routerCheckRole = append(routerCheckRole, registerAWSRegionsRouter) }

func registerAWSRegionsRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	api := apis.AWSRegions{}
	r := v1.Group("/nasub/aws-regions").Use(authMiddleware.MiddlewareFunc()).
		Use(nasubmw.SupplierGuard()).Use(nasubmw.Audit())
	r.GET("", api.Get)
	r.PUT("", api.Save)
}
