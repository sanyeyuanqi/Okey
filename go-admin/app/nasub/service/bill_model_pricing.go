package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// Bound the aggregate result, rather than loading every individual request.
// Hitting this cap preserves the existing discount and records why.
const billQuoteAggregateLimit = 100000

type billQuoteUsage struct {
	SupplyID, ChannelID int
	PoolID              int64
	DayStart            int64
	QuoteGroupID        int
	ModelName           string
	Quota               float64
	Negative            int64
	BillingKey          string
	KeyIndex            *int
	KeyCount            int
	SupplyMode          string
	TierAmounts         []billTierAmount `gorm:"-"`
}

type billQuotePart struct {
	Day         string           `json:"day"`
	Model       string           `json:"model"`
	GroupID     int              `json:"groupId"`
	QuoteID     int              `json:"quoteId,omitempty"`
	Rate        float64          `json:"rate"`
	FaceUSD     float64          `json:"faceUsd"`
	PayableUSD  float64          `json:"payableUsd"`
	PayableCNY  float64          `json:"payableCny,omitempty"`
	PriceUnit   string           `json:"priceUnit,omitempty"`
	PriceMode   string           `json:"priceMode,omitempty"`
	TierAmounts []billTierAmount `json:"tierAmounts,omitempty"`
	Fallback    string           `json:"fallback,omitempty"`
}

type billQuoteChannel struct {
	ChannelID  int             `json:"channelId"`
	FaceUSD    float64         `json:"faceUsd"`
	PayableUSD float64         `json:"payableUsd"`
	PayableCNY float64         `json:"payableCny,omitempty"`
	Fallback   string          `json:"fallback,omitempty"`
	Parts      []billQuotePart `json:"parts,omitempty"`
}

type billQuoteExplanation struct {
	Version      int                `json:"version"`
	FallbackRate float64            `json:"fallbackRate"`
	Fallback     string             `json:"fallback,omitempty"`
	Channels     []billQuoteChannel `json:"channels,omitempty"`
}

// applyBillModelQuotes never changes quota/face/watermarks. Quotes only price
// a channel's positive frozen face after the normalized, complete window of
// consume logs reconciles to that face within its six-decimal precision.
// Missing/mismatched usage retains the existing supplier/group discount.
// There are no calls to sites and no writes until commitBills' transaction.
func applyBillModelQuotes(ctx context.Context, orm *gorm.DB, bills []models.SettleBill, details map[int][]models.SettleBillChannel) ([]models.SettleBill, error) {
	if len(bills) == 0 || !orm.Migrator().HasTable(&models.ModelQuote{}) {
		return bills, nil
	}
	var configured models.ModelQuote
	if err := orm.WithContext(ctx).Select("id").Take(&configured).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		// Even before the first quote, retain attributed usage for future tiers.
		if !orm.Migrator().HasTable(&models.RequestLog{}) || !orm.Migrator().HasTable(&models.SupplierGroupChange{}) || !orm.Migrator().HasTable(&models.Pool{}) {
			return bills, nil
		}
	} else if err != nil {
		return nil, err
	}
	usage, err := billQuoteUsageRows(ctx, orm, bills)
	if err != nil {
		return nil, err
	}
	if len(usage) > billQuoteAggregateLimit {
		var advanced int64
		if err := orm.WithContext(ctx).Model(&models.ModelQuote{}).Where("price_mode = ? OR price_unit = ?", models.QuoteModeTiered, models.QuoteUnitCNYPerUSD).Count(&advanced).Error; err != nil {
			return nil, err
		}
		if advanced > 0 {
			// Apply the same bound per batch so an unrelated supplier can still be billed.
			if len(bills) > 1 {
				var ready []models.SettleBill
				middle := len(bills) / 2
				for _, half := range [][]models.SettleBill{bills[:middle], bills[middle:]} {
					priced, err := applyBillModelQuotes(ctx, orm, half, details)
					if err != nil {
						return nil, err
					}
					ready = append(ready, priced...)
				}
				return ready, nil
			}
			possible, err := billHasAdvancedQuote(ctx, orm, bills[0])
			if err != nil {
				return nil, err
			}
			if possible {
				log.Printf("nasub: 批次 %d 超出单次模型计费窗口上限，保留出账水位", bills[0].SupplyId)
				return nil, nil
			}
		}
		for i := range bills {
			if err := storeBillQuoteExplanation(&bills[i], billQuoteExplanation{Version: 1, FallbackRate: bills[i].Rate, Fallback: "usage_aggregate_limit"}); err != nil {
				return nil, err
			}
		}
		return bills, nil
	}
	poolSet, groupSet, typeSet := map[int64]bool{}, map[int]bool{}, map[int]bool{}
	byChannel := make(map[[2]int][]billQuoteUsage)
	for _, row := range usage {
		key := [2]int{row.SupplyID, row.ChannelID}
		byChannel[key] = append(byChannel[key], row)
		poolSet[row.PoolID] = true
		if row.QuoteGroupID > 0 {
			groupSet[row.QuoteGroupID] = true
		}
	}
	for _, bill := range bills {
		typeSet[bill.Type] = true
	}
	units := make(map[int64]float64, len(poolSet))
	if len(poolSet) > 0 {
		ids := make([]int64, 0, len(poolSet))
		for id := range poolSet {
			ids = append(ids, id)
		}
		var pools []struct {
			ID           int64
			QuotaPerUnit float64
		}
		if err := orm.WithContext(ctx).Unscoped().Model(&models.Pool{}).
			Select("id, quota_per_unit").Where("id IN ?", ids).Scan(&pools).Error; err != nil {
			return nil, err
		}
		for _, pool := range pools {
			units[pool.ID] = pool.QuotaPerUnit
		}
	}
	var quotes []models.ModelQuote
	if len(groupSet) > 0 {
		groups, types := make([]int, 0, len(groupSet)), make([]int, 0, len(typeSet))
		for id := range groupSet {
			groups = append(groups, id)
		}
		for id := range typeSet {
			types = append(types, id)
		}
		if err := orm.WithContext(ctx).Where("group_id IN ? AND channel_type IN ?", groups, types).
			Order("effective_from DESC, id DESC").Find(&quotes).Error; err != nil {
			return nil, err
		}
	}
	ready := make([]models.SettleBill, 0, len(bills))
	for i := range bills {
		bill := &bills[i]
		channelDetails := details[bill.SupplyId]
		canFreeze, err := prepareBillKeyUsage(ctx, orm, bill, channelDetails, byChannel, units, quotes, configured.Id != 0)
		if err != nil {
			return nil, err
		}
		if !canFreeze {
			log.Printf("nasub: 暂缓批次 %d 的模型报价出账：用量明细不足以核对金额，保留出账水位", bill.SupplyId)
			continue
		}
		explanation := billQuoteExplanation{Version: 1, FallbackRate: bill.Rate}
		payables := make([]float64, len(channelDetails))
		anyQuoted := false
		for j, detail := range channelDetails {
			priced, quoted := priceBillChannel(detail, bill.Type, bill.Rate, byChannel[[2]int{bill.SupplyId, detail.ChannelId}], units, quotes)
			explanation.Channels = append(explanation.Channels, priced)
			payables[j] = priced.PayableUSD
			channelDetails[j].PayableCNY = priced.PayableCNY
			bill.PayableCNY += priced.PayableCNY
			anyQuoted = anyQuoted || quoted
		}
		if anyQuoted {
			payable := 0.0
			for _, value := range payables {
				payable += value
			}
			if !finiteBillAmount(payable) || payable < 0 || bill.FaceUsd <= 0 {
				explanation.Fallback = "invalid_blended_payable"
			} else {
				bill.PayableUsd = roundBillAmount(payable)
				bill.Rate = bill.PayableUsd / bill.FaceUsd
				for j := range channelDetails {
					channelDetails[j].ModelPayableUsd = &payables[j]
				}
				details[bill.SupplyId] = channelDetails
			}
		}
		bill.PayableCNY = roundBillAmount(bill.PayableCNY)
		if configured.Id != 0 {
			if err := storeBillQuoteExplanation(bill, explanation); err != nil {
				return nil, err
			}
		}
		ready = append(ready, *bill)
	}
	return ready, nil
}

// The correlated lookup is indexed by (supplier, starts_at). It resolves the
// affiliation at each request's timestamp, including same-day group changes.
// Subaccounts use their owning supplier (the batch's AdminId), never the
// administrator who owns that supplier. UTC days are integer epoch days on
// both MySQL and SQLite; aggregate aliases are scoped through a derived table
// so they cannot collide with the batch's legacy channel group_id column.
func billQuoteUsageRows(ctx context.Context, orm *gorm.DB, bills []models.SettleBill) ([]billQuoteUsage, error) {
	var windows strings.Builder
	args := make([]any, 0, 3*len(bills))
	minStart, maxEnd := bills[0].WindowStart, bills[0].WindowEnd
	for i, bill := range bills {
		if i > 0 {
			windows.WriteString(" OR ")
		}
		windows.WriteString("(l.supply_id = ? AND l.created_at >= ? AND l.created_at < ?)")
		args = append(args, bill.SupplyId, bill.WindowStart, bill.WindowEnd)
		minStart, maxEnd = min(minStart, bill.WindowStart), max(maxEnd, bill.WindowEnd)
	}
	modelExpr := "l.model_name"
	if orm.Dialector.Name() == "mysql" {
		// Typical MySQL text collations fold case (and trailing spaces). A
		// model identifier is a byte string, matching Go quote resolution.
		modelExpr = "BINARY l.model_name"
	}
	sub := orm.WithContext(ctx).Table("nasub_request_log l").
		Joins("JOIN nasub_supply s ON s.id = l.supply_id AND s.owner_user_id = l.owner_user_id").
		Joins("LEFT JOIN nasub_portal_profile p ON p.user_id = s.owner_user_id").
		Where("l.type = ? AND l.created_at >= ? AND l.created_at < ?", models.RequestLogConsume, minStart, maxEnd).
		Where("("+windows.String()+")", args...).
		Select("l.supply_id, l.channel_id, l.pool_id, " + modelExpr + " AS model_name, COALESCE(l.billing_key, '') AS billing_key, l.key_index, s.key_count, s.mode AS supply_mode, l.quota, (l.created_at - (l.created_at % 86400)) AS day_start, " + billEventGroup + " AS quote_group_id")
	var usage []billQuoteUsage
	err := orm.WithContext(ctx).Table("(?) AS usage_rows", sub).
		Select("supply_id, channel_id, pool_id, model_name, day_start, quote_group_id, billing_key, key_index, key_count, supply_mode, SUM(quota) AS quota, SUM(CASE WHEN quota < 0 THEN 1 ELSE 0 END) AS negative").
		Group("supply_id, channel_id, pool_id, model_name, day_start, quote_group_id, billing_key, key_index, key_count, supply_mode").
		Order("supply_id, channel_id, day_start, quote_group_id, model_name, pool_id").
		Limit(billQuoteAggregateLimit + 1).Scan(&usage).Error
	return usage, err
}

func priceBillChannel(detail models.SettleBillChannel, channelType int, fallbackRate float64, usage []billQuoteUsage,
	units map[int64]float64, quotes []models.ModelQuote,
) (billQuoteChannel, bool) {
	out := billQuoteChannel{ChannelID: detail.ChannelId, FaceUSD: detail.FaceUsd, PayableUSD: roundBillAmount(detail.FaceUsd * fallbackRate)}
	if detail.FaceUsd <= 0 || !finiteBillAmount(detail.FaceUsd) {
		out.Fallback = "nonpositive_face"
		return out, false
	}
	if len(usage) == 0 {
		out.Fallback = "missing_usage"
		return out, false
	}
	face := 0.0
	for _, row := range usage {
		unit := units[row.PoolID]
		if unit <= 0 || !finiteBillAmount(unit) {
			out.Fallback = "pool_unit_unknown"
			return out, false
		}
		if row.Negative > 0 || row.Quota < 0 || !finiteBillAmount(row.Quota) {
			out.Fallback = "invalid_usage_quota"
			return out, false
		}
		face += row.Quota / unit
	}
	if face <= 0 || !finiteBillAmount(face) || math.Abs(face-detail.FaceUsd) > 0.000001 {
		out.Fallback = "usage_face_mismatch"
		return out, false
	}
	// Only decimal-precision reconciliation drift is normalized. Never scale
	// an incomplete/mismatched window into a complete bill.
	factor := detail.FaceUsd / face
	payable, quoted := 0.0, false
	for _, row := range usage {
		if row.Quota == 0 {
			continue
		}
		day := time.Unix(row.DayStart, 0).UTC().Format(pricingDate)
		part := billQuotePart{Day: day, Model: row.ModelName, GroupID: row.QuoteGroupID,
			Rate: fallbackRate, FaceUSD: row.Quota / units[row.PoolID] * factor}
		quote := billModelQuote(quotes, row.QuoteGroupID, channelType, row.ModelName, day)
		if quote != nil {
			part.QuoteID, part.Rate, quoted = quote.Id, quote.Rate, true
			part.PriceMode, part.PriceUnit = quote.PriceMode, quote.PriceUnit
		} else if row.QuoteGroupID == 0 {
			part.Fallback = "unassigned"
		} else {
			part.Fallback = "quote_missing"
		}
		charge := part.FaceUSD * part.Rate
		if part.PriceMode == models.QuoteModeTiered {
			charge = 0
			for _, slice := range row.TierAmounts {
				if slice.FaceUSD == 0 {
					continue
				}
				slice.FaceUSD *= factor
				charge += slice.FaceUSD * slice.Rate
				part.TierAmounts = append(part.TierAmounts, slice)
			}
			part.Rate = charge / part.FaceUSD
		}
		if part.PriceUnit == models.QuoteUnitCNYPerUSD {
			part.PayableCNY = charge
			out.PayableCNY += charge
		} else {
			part.PayableUSD = charge
			payable += charge
		}
		out.Parts = append(out.Parts, part)
	}
	out.PayableUSD = roundBillAmount(payable)
	out.PayableCNY = roundBillAmount(out.PayableCNY)
	return out, quoted
}

// The caller reads quotes newest effective day/id first. Model-specific
// quotes always beat wildcard quotes; both end dates are inclusive.
func billModelQuote(quotes []models.ModelQuote, groupID, channelType int, model, day string) *models.ModelQuote {
	var wildcard *models.ModelQuote
	for i := range quotes {
		quote := &quotes[i]
		if quote.GroupID != groupID || quote.ChannelType != channelType || quote.EffectiveFrom > day ||
			(quote.EffectiveTo != nil && *quote.EffectiveTo < day) || !validQuoteDate(quote.EffectiveFrom) ||
			!finiteBillAmount(quote.Rate) || quote.Rate < .0001 {
			continue
		}
		if model != "" && quote.Model == model {
			return quote
		}
		if quote.Model == "*" && wildcard == nil {
			wildcard = quote
		}
	}
	return wildcard
}

func storeBillQuoteExplanation(bill *models.SettleBill, explanation billQuoteExplanation) error {
	raw, err := json.Marshal(explanation)
	if err != nil {
		return fmt.Errorf("freeze model quote explanation: %w", err)
	}
	value := string(raw)
	bill.ModelQuoteBreakdown = &value
	return nil
}

func finiteBillAmount(value float64) bool   { return !math.IsNaN(value) && !math.IsInf(value, 0) }
func roundBillAmount(value float64) float64 { return math.Round(value*1e6) / 1e6 }
