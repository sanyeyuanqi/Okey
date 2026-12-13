package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/dto"
	"go-admin/app/nasub/service/newapi"
)

type Pools struct {
	service.Service
}

// views turns the stored rows into what a page may see, with the live status
// of each pool from the runtime set.
func (e *Pools) views(rows []models.Pool, live *connection.Pools) []dto.PoolView {
	out := make([]dto.PoolView, len(rows))
	liveByID := map[int64]*connection.Pool{}
	if live != nil {
		for _, p := range live.List() {
			liveByID[p.ID] = p
		}
	}
	definitions := models.ConfigurableModelCategories()
	categoryOptions := make([]dto.PoolCategoryOption, len(definitions))
	for i, def := range definitions {
		categoryOptions[i].ModelCategoryDefinition = def
	}
	for i, r := range rows {
		mode := r.AuthMode
		if mode == "" && runtime.Box() != nil {
			if cfg, err := connection.Decrypt(runtime.Box(), r); err == nil {
				mode = cfg.AuthMode
			}
		}
		dialect := r.Dialect
		if dialect == "" {
			dialect = "newapi"
		}
		v := dto.PoolView{Id: r.Id, Name: r.Name, BaseUrl: r.BaseUrl, AcceptNew: r.AcceptNew,
			IntakeRevision: r.IntakeRevision, CategoryRules: r.CategoryRules.OrEmpty(),
			PushPriority: r.PushPriority, PushWeight: r.PushWeight,
			QuotaPerUnit: r.QuotaPerUnit, Version: r.Version, PatSet: len(r.Pat) > 0,
			AuthMode: mode, LoginMode: mode == connection.AuthLogin, NewAPIUser: r.NewAPIUser,
			Dialect: dialect, AcceptedCategories: r.AcceptedCategories, CategoryOptions: categoryOptions,
			IntakeConfigured: r.IntakeConfigured, IntakeUpdatedAt: r.IntakeUpdatedAt, IntakeUpdatedBy: r.IntakeUpdatedBy}
		if p := liveByID[int64(r.Id)]; p != nil {
			v.QuotaPerUnit = p.QuotaPerUnit
			v.Reason = p.Reason
		}
		out[i] = v
	}
	return out
}

// GetPage 站点列表（服务端分页 + 名称/状态过滤）。
func (e *Pools) GetPage(c *dto.PoolsGetPageReq, list *[]dto.PoolView, count *int64) error {
	var rows []models.Pool
	q := e.Orm.Model(&models.Pool{}).Order("id")
	if c.Name != "" {
		q = q.Where("name LIKE ?", "%"+c.Name+"%")
	}
	switch c.All {
	case "", "enabled":
		q = q.Where("accept_new = ?", true)
	case "disabled":
		q = q.Where("accept_new = ?", false)
	case "all":
	}
	if err := q.Count(count).Error; err != nil {
		e.Log.Errorf("nasub pools count: %s", err)
		return err
	}
	if err := q.Limit(c.GetPageSize()).Offset((c.GetPageIndex() - 1) * c.GetPageSize()).Find(&rows).Error; err != nil {
		e.Log.Errorf("nasub pools page: %s", err)
		return err
	}
	*list = e.views(rows, runtime.Pools())
	return nil
}

// Get 站点详情。
func (e *Pools) Get(id int, out *dto.PoolView) error {
	var row models.Pool
	if err := e.Orm.First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ValidationError{errors.New("站点不存在")}
		}
		return err
	}
	*out = e.views([]models.Pool{row}, runtime.Pools())[0]
	// Use the same public IDs as the model configuration page. Keep this
	// catalogue off the paged list so it isn't repeated for every site.
	catalogue := TypeModels{Service: e.Service}
	rows, err := catalogue.listModelsForDefinitions(e.Orm, models.ConfigurableModelCategories())
	if err != nil {
		return err
	}
	byCode := make(map[string][]string, len(rows))
	for _, entry := range rows {
		code := entry.Code
		if code == "" {
			code = models.ModelCategoryForChannelType(entry.ChannelType)
		}
		disabled := channels.ModelList(entry.Disabled)
		byCode[code] = slices.DeleteFunc(channels.ModelList(entry.Models), func(name string) bool {
			return slices.Contains(disabled, name)
		})
	}
	for i, category := range out.CategoryOptions {
		out.CategoryOptions[i].Models = byCode[category.Code]
	}
	return nil
}

func inOf(c dto.PoolsControl) connection.Input {
	return connection.Input{Name: c.Name, AcceptNew: c.AcceptNew, AcceptedCategories: c.AcceptedCategories, BaseURL: c.BaseURL, PAT: c.PAT,
		IntakeRevision: c.IntakeRevision, CategoryRules: c.CategoryRules,
		PushPriority: c.PushPriority, PushWeight: c.PushWeight,
		AuthMode: c.AuthMode, NewAPIUser: c.NewAPIUser, Dialect: c.Dialect, ConfirmAddressChange: c.ConfirmAddressChange}
}

func (e *Pools) requirePool(ctx context.Context, id int) error {
	var pool models.Pool
	err := e.Orm.WithContext(ctx).Select("id").First(&pool, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &connection.Error{Status: http.StatusNotFound, Msg: "站点不存在"}
	}
	return err
}

func (e *Pools) UpstreamGroups(ctx context.Context, id int) ([]string, error) {
	if err := e.requirePool(ctx, id); err != nil {
		return nil, err
	}
	var pool *connection.Pool
	if live := runtime.Pools(); live != nil {
		pool = live.Get(int64(id))
	}
	if pool == nil || pool.API == nil || pool.Reason != "" {
		return nil, &connection.Error{Status: http.StatusServiceUnavailable, Msg: "实例连接不可用，暂时无法获取上游分组"}
	}
	groups, err := newapi.UpstreamGroups(ctx, pool.API)
	if err != nil {
		return nil, &connection.Error{Status: http.StatusBadGateway, Msg: "读取上游分组失败，请检查实例连接和管理员凭据"}
	}
	return groups, nil
}

func (e *Pools) PushRuleHistory(ctx context.Context, id, pageIndex, pageSize int) ([]dto.PoolPushRuleHistory, int64, error) {
	if err := e.requirePool(ctx, id); err != nil {
		return nil, 0, err
	}
	if pageIndex < 1 || pageSize < 1 || pageSize > dto.MaxPageSize {
		return nil, 0, ValidationError{errors.New("分页参数无效")}
	}
	q := e.Orm.WithContext(ctx).Model(&models.PoolPushRuleHistory{}).Where("pool_id = ?", id)
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	rows := []dto.PoolPushRuleHistory{}
	if int64(pageIndex-1) > count/int64(pageSize) {
		return rows, count, nil
	}
	err := q.Order("revision DESC").Offset((pageIndex - 1) * pageSize).Limit(pageSize).Find(&rows).Error
	return rows, count, err
}

// Insert 建站点：Merge → Save → 热重载。
func (e *Pools) Insert(ctx context.Context, c *dto.PoolsInsertReq, by int, byName string) (int64, []string, error) {
	m, err := connection.Merge(e.Orm, runtime.Box(), 0, inOf(c.PoolsControl))
	if err != nil {
		return 0, nil, err
	}
	m.ActorName = byName
	id, err := connection.Save(ctx, e.Orm, runtime.Box(), m, by)
	if err != nil {
		return 0, nil, err
	}
	runtime.Reload(context.WithoutCancel(ctx))
	e.audit(ctx, by, byName, "pool.create", fmt.Sprint(id), audit.Detail{"fields": m.Fields})
	return id, m.Fields, nil
}

// Update 改站点：地址变更必须带新 PAT 并确认，乐观锁防并发。
func (e *Pools) Update(ctx context.Context, c *dto.PoolsUpdateReq, by int, byName string) ([]string, error) {
	m, err := connection.Merge(e.Orm, runtime.Box(), int64(c.Id), inOf(c.PoolsControl))
	if err != nil {
		return nil, err
	}
	m.ActorName = byName
	if _, err := connection.Save(ctx, e.Orm, runtime.Box(), m, by); err != nil {
		return nil, err
	}
	// Category rules are read from SQL at match and push time. A rules-only
	// update never needs to sign in to, or make requests against, any site.
	if m.NeedsReload() {
		runtime.Reload(context.WithoutCancel(ctx))
	}
	e.audit(ctx, by, byName, "pool.update", fmt.Sprint(c.Id), audit.Detail{"fields": m.Fields})
	return m.Fields, nil
}

func (e *Pools) audit(ctx context.Context, by int, byName, action, target string, d audit.Detail) {
	if err := audit.Write(ctx, e.Orm, audit.Record{ActorID: by, ActorName: byName, Action: action,
		Target: "pool", TargetID: target, Success: true, Detail: d}); err != nil {
		e.Log.Errorf("audit %s: %v", action, err)
	}
}
