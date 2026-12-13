package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"go-admin/app/nasub/apis"
	nasubmw "go-admin/app/nasub/middleware"
)

func init() { routerCheckRole = append(routerCheckRole, registerCategoryModelMappingsRouter) }

func registerCategoryModelMappingsRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	api := apis.CategoryModelMappings{}
	// Handlers inherit deployed type-models read/edit signatures, retaining the
	// exact/pattern distinction rather than adding blanket grants to new paths.
	r := v1.Group("/nasub/category-model-mappings").Use(authMiddleware.MiddlewareFunc()).
		Use(nasubmw.SupplierGuard()).Use(nasubmw.Audit())
	r.GET("", api.List)
	r.PUT("/:category_code", api.Save)
}
