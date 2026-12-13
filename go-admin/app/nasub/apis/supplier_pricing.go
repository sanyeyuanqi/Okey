package apis

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service"
	"go-admin/common/middleware"
)

type SupplierPricing struct{ api.Api }

func (e *SupplierPricing) pricing(c *gin.Context, write bool) (service.SupplierPricing, bool) {
	if err := e.MakeContext(c).MakeOrm().Errors; err != nil {
		e.Error(500, err, "数据库连接不可用")
		return service.SupplierPricing{}, false
	}
	if write && !nasubCaller(c).AllData {
		e.Error(403, nil, "修改供应商归属组或模型折扣需要全部数据权限")
		return service.SupplierPricing{}, false
	}
	return service.SupplierPricing{DB: e.Orm}, true
}

func (e *SupplierPricing) pricingResponse(data any, err error) {
	if err != nil {
		nasubBizErr(&e.Api, err)
		return
	}
	e.OK(data, "ok")
}

func (e SupplierPricing) Groups(c *gin.Context) {
	if s, ok := e.pricing(c, false); ok {
		withQuotes := c.Query("includeQuoteCounts") == "true"
		if withQuotes {
			allowed, err := middleware.EnforceRoleFor(c, "/api/v1/nasub/model-quotes", http.MethodGet)
			if err != nil {
				e.Error(500, err, "校验模型折扣查看权限失败")
				return
			}
			if !allowed {
				e.Error(403, nil, "需要模型折扣查看权限")
				return
			}
		}
		rows, err := s.Groups(c.Request.Context(), nasubCaller(c))
		if err == nil && withQuotes {
			err = s.PopulateQuoteCounts(c.Request.Context(), rows)
		}
		e.pricingResponse(rows, err)
	}
}

func (e SupplierPricing) SaveGroup(c *gin.Context) {
	s, ok := e.pricing(c, true)
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	id := 0
	if c.Request.Method == "PUT" {
		id, _ = strconv.Atoi(c.Param("id"))
		if id <= 0 {
			e.Error(400, nil, "归属组编号无效")
			return
		}
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	group, err := s.SaveGroup(c.Request.Context(), id, req.Name)
	e.pricingResponse(group, err)
}

func (e SupplierPricing) AssignGroup(c *gin.Context) {
	s, ok := e.pricing(c, true)
	if !ok {
		return
	}
	var req struct {
		GroupID *int `json:"groupId" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "请选择供应商归属组")
		return
	}
	id, _ := strconv.Atoi(c.Param("userId"))
	e.pricingResponse(nil, s.AssignGroup(c.Request.Context(), nasubCaller(c), id, *req.GroupID))
}

func (e SupplierPricing) Quotes(c *gin.Context) {
	if s, ok := e.pricing(c, false); ok {
		id, _ := strconv.Atoi(c.Query("groupId"))
		rows, err := s.Quotes(c.Request.Context(), id)
		e.pricingResponse(rows, err)
	}
}

func (e SupplierPricing) History(c *gin.Context) {
	if s, ok := e.pricing(c, false); ok {
		id, _ := strconv.Atoi(c.Query("groupId"))
		rows, err := s.QuoteHistory(c.Request.Context(), id)
		e.pricingResponse(rows, err)
	}
}

func (e SupplierPricing) Options(c *gin.Context) {
	if s, ok := e.pricing(c, false); ok {
		rows, err := s.QuoteOptions(c.Request.Context())
		e.pricingResponse(rows, err)
	}
}

func (e SupplierPricing) CreateQuote(c *gin.Context) {
	s, ok := e.pricing(c, true)
	if !ok {
		return
	}
	var req struct {
		models.ModelQuote
		GroupIDs []int    `json:"groupIds"`
		Models   []string `json:"models"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	if req.GroupIDs != nil || req.Models != nil {
		rows, err := s.CreateQuotes(c.Request.Context(), req.ModelQuote, req.GroupIDs, req.Models, nasubCaller(c).Username)
		e.pricingResponse(rows, err)
		return
	}
	row, err := s.CreateQuote(c.Request.Context(), req.ModelQuote, nasubCaller(c).Username)
	e.pricingResponse(row, err)
}

func (e SupplierPricing) ChangeEndDate(c *gin.Context) {
	s, ok := e.pricing(c, true)
	if !ok {
		return
	}
	id, _ := strconv.Atoi(c.Param("id"))
	var req struct {
		EffectiveTo json.RawMessage `json:"effectiveTo"`
		QuoteIDs    []int           `json:"quoteIds"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		e.Error(400, err, "参数不合法")
		return
	}
	var end *string
	if id <= 0 || len(req.EffectiveTo) == 0 || json.Unmarshal(req.EffectiveTo, &end) != nil {
		e.Error(400, errors.New("报价编号或结束日无效"), "报价编号或结束日无效")
		return
	}
	if req.QuoteIDs == nil {
		req.QuoteIDs = []int{id}
	}
	e.pricingResponse(nil, s.ChangeQuoteEndDates(c.Request.Context(), id, req.QuoteIDs, end, nasubCaller(c).Username))
}
