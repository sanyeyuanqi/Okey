package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	admin "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
	"go-admin/app/nasub/service/intake"
)

type SupplierGroupView struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	SupplierCount int64  `json:"supplierCount"`
	SeriesCount   int64  `json:"seriesCount"`
	ModelCount    int64  `json:"modelCount"`
}

type SupplierPricing struct{ DB *gorm.DB }

func (s SupplierPricing) Groups(ctx context.Context, caller channels.Caller) ([]SupplierGroupView, error) {
	db := s.DB.WithContext(ctx)
	var groups []models.SupplierGroup
	if err := db.Order("name, id").Find(&groups).Error; err != nil {
		return nil, err
	}
	out := make([]SupplierGroupView, 0, len(groups))
	if len(groups) == 0 {
		return out, nil
	}
	count := db.Table("nasub_supplier_group_member m").
		Joins("JOIN sys_user u ON u.user_id = m.user_id AND u.deleted_at = 0").
		Joins("JOIN nasub_portal_profile p ON p.user_id = u.user_id AND p.level IN ?", []int{models.LevelSupplier, models.LevelMaster})
	if !caller.AllData {
		count = count.Where("u.create_by = ?", caller.UserID)
	}
	var totals []struct {
		GroupID int
		N       int64
	}
	if err := count.Select("m.group_id, COUNT(*) AS n").Group("m.group_id").Scan(&totals).Error; err != nil {
		return nil, err
	}
	byID := make(map[int]int64, len(totals))
	for _, row := range totals {
		byID[row.GroupID] = row.N
	}
	for _, g := range groups {
		out = append(out, SupplierGroupView{ID: g.Id, Name: g.Name, SupplierCount: byID[g.Id]})
	}
	return out, nil
}

func (s SupplierPricing) SaveGroup(ctx context.Context, id int, name string) (models.SupplierGroup, error) {
	var group models.SupplierGroup
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return group, ValidationError{errors.New("分组名称须为 1 至 80 个字符")}
	}
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var duplicate int64
		if err := tx.Model(&models.SupplierGroup{}).Where("name = ? AND id <> ?", name, id).Count(&duplicate).Error; err != nil {
			return err
		}
		if duplicate > 0 {
			return ValidationError{errors.New("供应商归属组名称已存在")}
		}
		if id == 0 {
			group.Name = name
			return tx.Create(&group).Error
		}
		if err := requirePricingGroup(tx, id, &group); err != nil {
			return err
		}
		return tx.Model(&group).Update("name", name).Error
	})
	return group, err
}

func requirePricingGroup(db *gorm.DB, id int, group *models.SupplierGroup) error {
	if id <= 0 {
		return ValidationError{errors.New("请选择供应商归属组")}
	}
	err := db.First(group, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ValidationError{errors.New("供应商归属组不存在")}
	}
	return err
}

func (s SupplierPricing) AssignGroup(ctx context.Context, caller channels.Caller, userID, groupID int) error {
	if userID <= 0 || groupID < 0 {
		return ValidationError{errors.New("供应商或归属组无效")}
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u admin.SysUser
		q := tx.Model(&admin.SysUser{}).
			Joins("JOIN nasub_portal_profile p ON p.user_id = sys_user.user_id AND p.level IN ?", []int{models.LevelSupplier, models.LevelMaster}).
			Where("sys_user.user_id = ?", userID)
		if !caller.AllData {
			q = q.Where("sys_user.create_by = ?", caller.UserID)
		}
		if err := q.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ValidationError{errors.New("供应商不存在或无权修改")}
			}
			return err
		}
		if groupID != 0 {
			if err := requirePricingGroup(tx, groupID, &models.SupplierGroup{}); err != nil {
				return err
			}
		}
		var member models.SupplierGroupMember
		if err := tx.Where("user_id = ?", userID).Find(&member).Error; err != nil {
			return err
		}
		if member.GroupID == groupID {
			return nil
		}
		if groupID == 0 {
			if err := tx.Delete(&member).Error; err != nil {
				return err
			}
		} else if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"group_id"}),
		}).Create(&models.SupplierGroupMember{UserID: userID, GroupID: groupID}).Error; err != nil {
			return err
		}
		return tx.Create(&models.SupplierGroupChange{UserID: userID, GroupID: groupID, StartsAt: time.Now().Unix()}).Error
	})
}

const pricingDate = "2006-01-02"

// Fetch only the winning quote for each group, channel type and model before
// taking the range. Open-ended older versions can overlap their replacements.
func (e *Suppliers) populateGroupQuoteRates(ctx context.Context, list []dto.SupplierView) error {
	type groupPrices struct {
		discount *dto.GroupQuoteRates
		cny      *dto.GroupQuoteRates
		defaults []dto.GroupDefaultQuote
	}
	ranges := make(map[int64]*groupPrices)
	var ids []int64
	for _, supplier := range list {
		if supplier.SupplierGroupID == nil || *supplier.SupplierGroupID <= 0 {
			continue
		}
		id := *supplier.SupplierGroupID
		if _, seen := ranges[id]; !seen {
			ids = append(ids, id)
			ranges[id] = &groupPrices{}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	db := e.Orm.WithContext(ctx)
	model := "model"
	if db.Dialector.Name() == "mysql" {
		model = "BINARY model" // Match the case-sensitive model names used in billing.
	}
	today := time.Now().UTC().Format(pricingDate)
	versions := db.Model(&models.ModelQuote{}).
		Select("group_id, channel_type, model, rate, price_unit, price_mode, tiers, ROW_NUMBER() OVER (PARTITION BY group_id, channel_type, "+model+" ORDER BY effective_from DESC, id DESC) AS version_rank").
		Where("group_id IN ? AND effective_from <= ? AND (effective_to IS NULL OR effective_to >= ?)", ids, today, today)
	var rows []models.ModelQuote
	if err := db.Table("(?) AS versions", versions).
		Select("group_id, channel_type, model, rate, price_unit, price_mode, tiers").
		Where("version_rank = 1").Order("group_id, channel_type").Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		prices := ranges[int64(row.GroupID)]
		if row.Model == "*" {
			prices.defaults = append(prices.defaults, dto.GroupDefaultQuote{
				ChannelType: row.ChannelType, PriceUnit: row.PriceUnit, PriceMode: row.PriceMode,
				Rate: row.Rate, Tiers: row.Tiers,
			})
		}
		target := &prices.discount
		if row.PriceUnit == models.QuoteUnitCNYPerUSD {
			target = &prices.cny
		}
		if row.PriceMode == models.QuoteModeTiered {
			for _, tier := range row.Tiers {
				*target = extendQuoteRange(*target, tier.Rate)
			}
		} else {
			*target = extendQuoteRange(*target, row.Rate)
		}
	}
	for i := range list {
		if id := list[i].SupplierGroupID; id != nil {
			if prices := ranges[*id]; prices != nil {
				list[i].GroupQuoteRates = prices.discount
				list[i].GroupQuoteCNYRates = prices.cny
				list[i].GroupDefaultQuotes = prices.defaults
			}
		}
	}
	return nil
}

func extendQuoteRange(current *dto.GroupQuoteRates, rate float64) *dto.GroupQuoteRates {
	if current == nil {
		return &dto.GroupQuoteRates{MinRate: rate, MaxRate: rate}
	}
	current.MinRate = min(current.MinRate, rate)
	current.MaxRate = max(current.MaxRate, rate)
	return current
}

func validQuoteDate(s string) bool {
	d, err := time.Parse(pricingDate, s)
	return err == nil && d.Format(pricingDate) == s && d.Year() >= 1900
}

func (s SupplierPricing) Quotes(ctx context.Context, groupID int) ([]models.ModelQuote, error) {
	rows := make([]models.ModelQuote, 0)
	if err := requirePricingGroup(s.DB.WithContext(ctx), groupID, &models.SupplierGroup{}); err != nil {
		return nil, err
	}
	err := s.DB.WithContext(ctx).Where("group_id = ?", groupID).
		Order("channel_type, model, effective_from DESC, id DESC").Find(&rows).Error
	return rows, err
}

func (s SupplierPricing) QuoteHistory(ctx context.Context, groupID int) ([]models.ModelQuoteHistory, error) {
	rows := make([]models.ModelQuoteHistory, 0)
	if err := requirePricingGroup(s.DB.WithContext(ctx), groupID, &models.SupplierGroup{}); err != nil {
		return nil, err
	}
	err := s.DB.WithContext(ctx).Where("group_id = ?", groupID).Order("id DESC").Find(&rows).Error
	return rows, err
}

func validateQuoteEnd(end *string, earliest string) error {
	if end != nil && (!validQuoteDate(*end) || *end < earliest) {
		return ValidationError{errors.New("结束日须为有效的 UTC 日期，且不能早于允许的生效日期")}
	}
	return nil
}

func (s SupplierPricing) ChangeEndDate(ctx context.Context, quoteID int, end *string, actor string) error {
	return s.ChangeQuoteEndDates(ctx, quoteID, []int{quoteID}, end, actor)
}

func quoteHistoryEntry(q models.ModelQuote, oldEnd *string, action, actor string) models.ModelQuoteHistory {
	return models.ModelQuoteHistory{
		BatchID: q.BatchID, PriceUnit: q.PriceUnit, PriceMode: q.PriceMode, Tiers: q.Tiers,
		QuoteID: q.Id, GroupID: q.GroupID, ChannelType: q.ChannelType, Model: q.Model,
		Rate: q.Rate, EffectiveFrom: q.EffectiveFrom, EffectiveTo: q.EffectiveTo, OldEndDate: oldEnd,
		Action: action, Note: q.Note, Actor: actor,
	}
}

type ModelQuoteOption struct {
	ChannelType int      `json:"channelType"`
	Models      []string `json:"models"`
}

func (s SupplierPricing) QuoteOptions(ctx context.Context) ([]ModelQuoteOption, error) {
	types := models.UploadChannelTypes()
	rows, err := intake.ModelSelections(s.DB.WithContext(ctx), types)
	if err != nil {
		return nil, err
	}
	byType := make(map[int][]string, len(rows))
	for _, row := range rows {
		disabled := channels.ModelList(row.Disabled)
		for _, model := range channels.ModelList(row.Models) {
			if !slices.Contains(disabled, model) {
				byType[row.ChannelType] = append(byType[row.ChannelType], model)
			}
		}
	}
	options := make([]ModelQuoteOption, 0, len(types))
	for _, kind := range types {
		options = append(options, ModelQuoteOption{ChannelType: kind, Models: append([]string{}, byType[kind]...)})
	}
	return options, nil
}
