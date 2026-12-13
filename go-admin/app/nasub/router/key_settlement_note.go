package router

import (
	"github.com/gin-gonic/gin"
	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"go-admin/app/nasub/apis"
	nasubmw "go-admin/app/nasub/middleware"
	"go-admin/common/middleware"
)

func init() {
	routerCheckRole = append(routerCheckRole, registerKeySettlementNote)
}

func registerKeySettlementNote(v1 *gin.RouterGroup, auth *jwt.GinJWTMiddleware) {
	api := apis.Channels{}
	r := v1.Group("/nasub/key-management").Use(auth.MiddlewareFunc(), middleware.AuthCheckRole(), nasubmw.SupplierGuard(), nasubmw.Audit())
	r.POST("/:id/settlement-note", api.SetKeySettlementNote)
}
