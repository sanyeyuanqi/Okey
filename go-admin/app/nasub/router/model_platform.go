package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"go-admin/app/nasub/apis"
	nasubmw "go-admin/app/nasub/middleware"
)

func init() { routerCheckRole = append(routerCheckRole, registerModelPlatformsRouter) }

func registerModelPlatformsRouter(v1 *gin.RouterGroup, authMiddleware *jwt.GinJWTMiddleware) {
	api := apis.ModelPlatforms{}
	// Each handler explicitly enforces the corresponding pre-existing model
	// configuration signature, so existing deployed roles need no new grants.
	r := v1.Group("/nasub/model-platforms").Use(authMiddleware.MiddlewareFunc()).
		Use(nasubmw.SupplierGuard()).Use(nasubmw.Audit())
	r.GET("", api.List)
	r.POST("", api.Save)
	r.POST("/:id/categories", api.CreateCategory)
	r.DELETE("/:id/categories/:code", api.RemoveCategory)
	r.PUT("/:id", api.Save)
	r.PUT("/:id/status", api.Status)
	r.DELETE("/:id", api.Delete)
}
