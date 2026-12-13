package apis

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/service"
	"go-admin/app/nasub/service/dto"
)

type AdminSubAccounts struct{ api.Api }

// List
// @Summary 后台子账户列表
// @Tags nasub-admin-sub-accounts
// @Param username query string false "账号"
// @Param nickName query string false "昵称"
// @Param parentId query int false "所属供应商"
// @Param status query string false "1停用/2启用"
// @Param pageIndex query int false "页码"
// @Param pageSize query int false "每页条数"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/admin/sub-accounts [get]
// @Security Bearer
func (e AdminSubAccounts) List(c *gin.Context) {
	s := service.AdminSubAccounts{}
	req := dto.AdminSubAccountsGetPageReq{}
	if err := e.MakeContext(c).MakeOrm().Bind(&req, binding.Query).MakeService(&s.Service).Errors; err != nil {
		e.Error(400, err, "查询条件无效")
		return
	}
	list := make([]dto.AdminSubAccountView, 0)
	var count int64
	if err := s.List(c.Request.Context(), supplierCaller(c), req, &list, &count); err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.PageOK(list, int(count), req.GetPageIndex(), req.GetPageSize(), "ok")
}

// Create
// @Summary 后台创建供应商的子账户
// @Tags nasub-admin-sub-accounts
// @Accept json
// @Param body body dto.AdminSubAccountCreateReq true "账号、昵称及所属供应商；初始密码固定123456"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/admin/sub-accounts [post]
// @Security Bearer
func (e AdminSubAccounts) Create(c *gin.Context) {
	s := service.AdminSubAccounts{}
	req := dto.AdminSubAccountCreateReq{}
	if err := e.MakeContext(c).MakeOrm().Bind(&req, binding.JSON).MakeService(&s.Service).Errors; err != nil {
		e.Error(400, err, "创建信息无效")
		return
	}
	id, err := s.Create(c.Request.Context(), supplierCaller(c), req)
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(id, "子账户已创建")
}

// Update
// @Summary 后台修改子账户昵称、密码或状态
// @Tags nasub-admin-sub-accounts
// @Accept json
// @Param id path int true "子账户ID"
// @Param body body dto.AdminSubAccountUpdateReq true "昵称、可选密码及状态；不改变父级与角色"
// @Success 200 {object} response.Response
// @Router /api/v1/nasub/admin/sub-accounts/{id} [put]
// @Security Bearer
func (e AdminSubAccounts) Update(c *gin.Context) {
	s := service.AdminSubAccounts{}
	req := dto.AdminSubAccountUpdateReq{}
	if err := e.MakeContext(c).MakeOrm().Bind(&req, binding.JSON).MakeService(&s.Service).Errors; err != nil {
		e.Error(400, err, "修改信息无效")
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		e.Error(400, errors.New("invalid sub-account id"), "子账户ID无效")
		return
	}
	req.ID = id
	if err := s.Update(c.Request.Context(), supplierCaller(c), req); err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(nil, "子账户已修改")
}
