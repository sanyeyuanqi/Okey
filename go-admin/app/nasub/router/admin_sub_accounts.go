package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"go-admin/app/nasub/apis"
	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/common/middleware"
)

func init() { routerCheckRole = append(routerCheckRole, registerAdminSubAccountsRouter) }

func registerAdminSubAccountsRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	api := apis.AdminSubAccounts{}
	r := v1.Group("/nasub/admin/sub-accounts").Use(authMiddleware.MiddlewareFunc()).Use(middleware.AuthCheckRole()).
		Use(nasubmw.SupplierGuard()).Use(nasubmw.Audit())
	r.GET("", api.List)
	r.POST("", api.Create)
	r.PUT("/:id", api.Update)
}
