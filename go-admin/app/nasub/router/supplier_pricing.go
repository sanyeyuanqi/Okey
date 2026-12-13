package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"go-admin/app/nasub/apis"
	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerSupplierPricing)
}

func registerSupplierPricing(v1 *gin.RouterGroup, auth *jwt.GinJWTMiddleware) {
	e := apis.SupplierPricing{}
	r := v1.Group("/nasub", auth.MiddlewareFunc(), middleware.AuthCheckRole(), nasubmw.SupplierGuard(), nasubmw.Audit())
	groups := r.Group("/supplier-groups")
	groups.GET("", e.Groups)
	groups.POST("", e.SaveGroup)
	groups.PUT("/:id", e.SaveGroup)
	groups.PUT("/members/:userId", e.AssignGroup)
	quotes := r.Group("/model-quotes")
	quotes.GET("", e.Quotes)
	quotes.POST("", e.CreateQuote)
	quotes.GET("/history", e.History)
	quotes.GET("/options", e.Options)
	quotes.PUT("/:id/end-date", e.ChangeEndDate)
}
