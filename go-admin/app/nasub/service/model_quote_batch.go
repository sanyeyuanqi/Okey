package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
)

func (s SupplierPricing) PopulateQuoteCounts(ctx context.Context, groups []SupplierGroupView) error {
	if len(groups) == 0 {
		return nil
	}
	db := s.DB.WithContext(ctx)
	model := "model"
	if db.Dialector.Name() == "mysql" {
		model = "BINARY model"
	}
	today := time.Now().UTC().Format(pricingDate)
	scopes := db.Model(&models.ModelQuote{}).Distinct("group_id, channel_type, "+model+" AS name").
		Where("effective_from <= ? AND (effective_to IS NULL OR effective_to >= ?)", today, today)
	var counts []struct {
		ID, SeriesCount, ModelCount int64
	}
	if err := db.Table("(?) AS scopes", scopes).
		Select("group_id AS id, COUNT(DISTINCT channel_type) AS series_count, COUNT(*) AS model_count").
		Group("group_id").Scan(&counts).Error; err != nil {
		return err
	}
	byID := make(map[int64]int, len(groups))
	for i := range groups {
		byID[int64(groups[i].ID)] = i
	}
	for _, c := range counts {
		if i, ok := byID[c.ID]; ok {
			groups[i].SeriesCount = c.SeriesCount
			groups[i].ModelCount = c.ModelCount
		}
	}
	return nil
}

func validPrice(value, maximum float64) bool {
	return value >= .0001 && value <= maximum && math.Abs(math.Round(value*1e4)/1e4-value) < 1e-9
}

func normalizeQuotePrice(q *models.ModelQuote) error {
	if q.PriceUnit == "" {
		q.PriceUnit = models.QuoteUnitDiscount
	}
	if q.PriceMode == "" {
		q.PriceMode = models.QuoteModeFlat
	}
	maximum := 10.0
	switch q.PriceUnit {
	case models.QuoteUnitDiscount:
	case models.QuoteUnitCNYPerUSD:
		maximum = 999.9999 // rate column is DECIMAL(7,4)
	default:
		return ValidationError{errors.New("报价单位无效")}
	}
	switch q.PriceMode {
	case models.QuoteModeFlat:
		if len(q.Tiers) != 0 || !validPrice(q.Rate, maximum) {
			return ValidationError{errors.New("统一价须在所选单位的有效范围内，最多四位小数")}
		}
	case models.QuoteModeTiered:
		if len(q.Tiers) == 0 || q.Tiers[0].FromAmount != 0 {
			return ValidationError{errors.New("分档报价的第一档须从零开始")}
		}
		for i, tier := range q.Tiers {
			if math.IsInf(tier.FromAmount, 0) || math.IsNaN(tier.FromAmount) ||
				math.Abs(math.Round(tier.FromAmount*1e6)/1e6-tier.FromAmount) > 1e-9 ||
				(i > 0 && tier.FromAmount <= q.Tiers[i-1].FromAmount) {
				return ValidationError{errors.New("各档起点须递增且最多六位小数")}
			}
			if !validPrice(tier.Rate, maximum) {
				return ValidationError{fmt.Errorf("各档价格须在 0.0001 至 %g 之间且最多四位小数", maximum)}
			}
		}
		q.Rate = q.Tiers[0].Rate
	default:
		return ValidationError{errors.New("报价方式无效")}
	}
	return nil
}

func (s SupplierPricing) CreateQuote(ctx context.Context, quote models.ModelQuote, actor string) (models.ModelQuote, error) {
	rows, err := s.CreateQuotes(ctx, quote, []int{quote.GroupID}, []string{quote.Model}, actor)
	if err != nil {
		return models.ModelQuote{}, err
	}
	return rows[0], nil
}

func (s SupplierPricing) CreateQuotes(ctx context.Context, quote models.ModelQuote, groupIDs []int, names []string, actor string) ([]models.ModelQuote, error) {
	if len(groupIDs) == 0 || len(names) == 0 || models.ModelCategoryForChannelType(quote.ChannelType) == "" {
		return nil, ValidationError{errors.New("请选择供应商分组、渠道分类和模型")}
	}
	seen := make(map[string]bool, len(names))
	for i, raw := range names {
		name := strings.TrimSpace(raw)
		if name != "*" {
			if err := validModelName(name); err != nil {
				return nil, err
			}
			if len(name) > 64 || strings.ContainsAny(name, "*,") {
				return nil, ValidationError{errors.New("具体模型名称无效")}
			}
		}
		if seen[name] {
			return nil, ValidationError{errors.New("同一报价不能重复选择模型")}
		}
		seen[name] = true
		names[i] = name
	}
	quote.Note = strings.TrimSpace(quote.Note)
	if utf8.RuneCountInString(quote.Note) > 300 {
		return nil, ValidationError{errors.New("备注最多 300 个字符")}
	}
	if err := normalizeQuotePrice(&quote); err != nil {
		return nil, err
	}
	today := time.Now().UTC().Format(pricingDate)
	if !validQuoteDate(quote.EffectiveFrom) || quote.EffectiveFrom < today {
		return nil, ValidationError{errors.New("生效日须为今天或之后的 UTC 日期")}
	}
	if err := validateQuoteEnd(quote.EffectiveTo, quote.EffectiveFrom); err != nil {
		return nil, err
	}
	quote.Id, quote.UpdatedAt = 0, time.Time{}
	quote.BatchID, quote.Actor = uuid.NewString(), actor
	var rows []models.ModelQuote
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&models.SupplierGroup{}).Where("id IN ?", groupIDs).Count(&count).Error; err != nil {
			return err
		}
		if count != int64(len(groupIDs)) {
			return ValidationError{errors.New("供应商分组不存在或重复")}
		}
		for _, group := range groupIDs {
			for _, name := range names {
				quote.GroupID, quote.Model = group, name
				rows = append(rows, quote)
			}
		}
		if err := tx.CreateInBatches(&rows, 50).Error; err != nil {
			return err
		}
		history := make([]models.ModelQuoteHistory, len(rows))
		for i, row := range rows {
			history[i] = quoteHistoryEntry(row, nil, "created", actor)
		}
		return tx.CreateInBatches(&history, 50).Error
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

func (s SupplierPricing) ChangeQuoteEndDates(ctx context.Context, quoteID int, ids []int, end *string, actor string) error {
	if quoteID <= 0 || !slices.Contains(ids, quoteID) {
		return ValidationError{errors.New("报价编号无效")}
	}
	today := time.Now().UTC().Format(pricingDate)
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []models.ModelQuote
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", ids).Order("id").Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return ValidationError{errors.New("报价不存在或重复")}
		}
		for _, q := range rows {
			if len(rows) > 1 && (q.BatchID == "" || q.GroupID != rows[0].GroupID || q.BatchID != rows[0].BatchID || q.ChannelType != rows[0].ChannelType) {
				return ValidationError{errors.New("请选择同一分组内同批次的报价")}
			}
			if q.EffectiveTo != nil && *q.EffectiveTo < today {
				return ValidationError{errors.New("报价已结束，请新增报价版本")}
			}
			if err := validateQuoteEnd(end, max(today, q.EffectiveFrom)); err != nil {
				return err
			}
			old := q.EffectiveTo
			if (old == nil && end == nil) || (old != nil && end != nil && *old == *end) {
				continue
			}
			if err := tx.Model(&q).Updates(map[string]any{"effective_to": end, "actor": actor}).Error; err != nil {
				return err
			}
			q.EffectiveTo = end
			h := quoteHistoryEntry(q, old, "end_date", actor)
			if err := tx.Create(&h).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
