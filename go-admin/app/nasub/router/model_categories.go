package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"go-admin/app/nasub/apis"
	nasubmw "go-admin/app/nasub/middleware"
)

func init() { routerCheckRole = append(routerCheckRole, registerModelCategoriesRouter) }

func registerModelCategoriesRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	r := v1.Group("/nasub/model-categories").Use(authMiddleware.MiddlewareFunc()).
		Use(nasubmw.SupplierGuard()).Use(nasubmw.Audit())
	r.PATCH("/:code", apis.ModelCategories{}.Update)
}
