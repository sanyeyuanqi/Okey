package service

import (
	"context"
	"encoding/json"
	"math"
	"strconv"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

const billEventGroup = `COALESCE((SELECT gc.group_id FROM nasub_supplier_group_change gc
	WHERE gc.user_id = CASE WHEN p.level = 3 THEN s.admin_id ELSE s.owner_user_id END
	AND gc.starts_at <= l.created_at ORDER BY gc.starts_at DESC, gc.id DESC LIMIT 1), 0)`

type billTierAmount struct {
	FromAmount float64 `json:"fromAmount"`
	Rate       float64 `json:"rate"`
	FaceUSD    float64 `json:"faceUsd"`
}

func billKeyID(key string, index *int, count int, mode string) string {
	if key == models.UnresolvedBillingKey {
		return ""
	}
	if key != "" {
		return key
	}
	if index != nil && *index >= 0 {
		return "slot:" + strconv.Itoa(*index)
	}
	if mode != "multi_to_single" && count <= 1 {
		return "slot:0"
	}
	return ""
}

// Freeze each reconciled window, including usage billed at a flat price:
// changing a quote must not reset a key's lifetime consumption.
func prepareBillKeyUsage(ctx context.Context, db *gorm.DB, bill *models.SettleBill,
	details []models.SettleBillChannel, usage map[[2]int][]billQuoteUsage, units map[int64]float64, quotes []models.ModelQuote, configured bool,
) (bool, error) {
	window := make(map[string]float64)
	// A streamed event must find its validated (channel, site, model, group, day, key) aggregate.
	tierRows := make(map[tierUsageID]*billQuoteUsage)
	complete, attributed := len(details) > 0, true
	for _, detail := range details {
		face := 0.0
		rows := usage[[2]int{bill.SupplyId, detail.ChannelId}]
		for i := range rows {
			row := &rows[i]
			unit := units[row.PoolID]
			if unit <= 0 || !finiteBillAmount(unit) || row.Negative != 0 || row.Quota < 0 {
				complete = false
				continue
			}
			amount := row.Quota / unit
			face += amount
			if amount == 0 {
				continue
			}
			key := billKeyID(row.BillingKey, row.KeyIndex, row.KeyCount, row.SupplyMode)
			if key == "" {
				attributed = false
			}
			window[key] += amount
			day := time.Unix(row.DayStart, 0).UTC().Format(pricingDate)
			q := billModelQuote(quotes, row.QuoteGroupID, bill.Type, row.ModelName, day)
			if q != nil && q.PriceMode == models.QuoteModeTiered {
				tierRows[tierUsageID{row.ChannelID, row.PoolID, row.QuoteGroupID, row.DayStart, row.ModelName, key, slotNumber(row.KeyIndex)}] = row
			}
		}
		if math.Abs(face-detail.FaceUsd) > .000001 || detail.FaceUsd < 0 {
			complete = false
		}
	}
	if !complete {
		if !configured {
			return true, nil
		}
		// A missing model or price unit cannot safely be inferred from channel-level consumption.
		possible, err := billHasAdvancedQuote(ctx, db, *bill)
		return !possible, err
	}
	if attributed && len(window) > 0 {
		raw, err := json.Marshal(window)
		if err != nil {
			return false, err
		}
		value := string(raw)
		bill.KeyUsageTotals = &value
	}
	if len(tierRows) == 0 {
		return true, nil
	}
	if !attributed {
		return false, nil
	}
	opening, ok, err := openingKeyAmounts(ctx, db, *bill)
	if err != nil || !ok {
		return false, err
	}
	return priceTierEvents(ctx, db, *bill, opening, window, tierRows, units, quotes)
}

func billHasAdvancedQuote(ctx context.Context, db *gorm.DB, bill models.SettleBill) (bool, error) {
	// Include the affiliation at window start, and any new affiliation during the window.
	var count int64
	owner := "CASE WHEN p.level = 3 THEN s.admin_id ELSE s.owner_user_id END"
	from := time.Unix(bill.WindowStart, 0).UTC().Format(pricingDate)
	to := time.Unix(bill.WindowEnd-1, 0).UTC().Format(pricingDate)
	err := db.WithContext(ctx).Table("nasub_supply s").
		Joins("LEFT JOIN nasub_portal_profile p ON p.user_id = s.owner_user_id").
		Joins("JOIN nasub_supplier_group_change c ON c.user_id = "+owner).
		Joins("JOIN nasub_model_quote q ON q.group_id = c.group_id AND q.channel_type = s.type").
		Where("s.id = ? AND c.starts_at < ?", bill.SupplyId, bill.WindowEnd).
		Where("(c.starts_at >= ? OR c.id = (SELECT c2.id FROM nasub_supplier_group_change c2 WHERE c2.user_id = c.user_id AND c2.starts_at <= ? ORDER BY c2.starts_at DESC, c2.id DESC LIMIT 1))", bill.WindowStart, bill.WindowStart).
		Where("q.effective_from <= ? AND (q.effective_to IS NULL OR q.effective_to >= ?)", to, from).
		Where("(q.price_unit = ? OR q.price_mode = ?)", models.QuoteUnitCNYPerUSD, models.QuoteModeTiered).
		Count(&count).Error
	return count > 0, err
}

type tierUsageID struct {
	channel    int
	pool       int64
	group      int
	day        int64
	model, key string
	slot       int
}

func slotNumber(index *int) int {
	if index == nil {
		return -1
	}
	return *index
}

type keyUsageEvent struct {
	ChannelID  int
	PoolID     int64
	GroupID    int
	ModelName  string
	CreatedAt  int64
	KeyIndex   *int
	BillingKey string
	KeyCount   int
	Mode       string
	Quota      int64
	Unit       float64
}

// Scan in consumption order across all of the key's models, templates and sites.
// A tied timestamp uses the site's ID and native log ID as deterministic tie breakers.
func walkKeyEvents(ctx context.Context, db *gorm.DB, supply int, from, to int64, visit func(keyUsageEvent) bool) (bool, error) {
	q := db.WithContext(ctx).Table("nasub_request_log l").
		Joins("JOIN nasub_supply s ON s.id = l.supply_id AND s.owner_user_id = l.owner_user_id").
		Joins("LEFT JOIN nasub_portal_profile p ON p.user_id = s.owner_user_id").
		Joins("LEFT JOIN nasub_pool site ON site.id = l.pool_id").
		Where("l.supply_id = ? AND l.type = ? AND l.created_at >= ? AND l.created_at < ?", supply, models.RequestLogConsume, from, to).
		Select("l.channel_id, l.pool_id, l.model_name, l.created_at, l.key_index, l.billing_key, s.key_count, s.mode, l.quota, COALESCE(site.quota_per_unit,0) AS unit, " + billEventGroup + " AS group_id").
		Order("l.created_at, l.pool_id, l.log_id")
	rows, err := q.Rows()
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var event keyUsageEvent
		if err := db.ScanRows(rows, &event); err != nil {
			return false, err
		}
		if event.Quota == 0 {
			continue
		}
		if event.Quota < 0 || event.Unit <= 0 || !finiteBillAmount(event.Unit) || !visit(event) {
			return false, nil
		}
	}
	return true, rows.Err()
}

func openingKeyAmounts(ctx context.Context, db *gorm.DB, bill models.SettleBill) (map[string]float64, bool, error) {
	totals := make(map[string]float64)
	var past []models.SettleBill
	if err := db.WithContext(ctx).Select("window_start, window_end, face_usd, key_usage_totals").
		Where("supply_id = ? AND window_end <= ? AND status <> ?", bill.SupplyId, bill.WindowStart, models.BillRolled).
		Order("window_end, id").Find(&past).Error; err != nil {
		return nil, false, err
	}
	for _, prev := range past {
		if prev.KeyUsageTotals != nil {
			var values map[string]float64
			if err := json.Unmarshal([]byte(*prev.KeyUsageTotals), &values); err != nil {
				return nil, false, err
			}
			for key, amount := range values {
				totals[key] += amount
			}
			continue
		}
		face := 0.0
		observed := make(map[string]float64)
		ok, err := walkKeyEvents(ctx, db, bill.SupplyId, prev.WindowStart, prev.WindowEnd, func(e keyUsageEvent) bool {
			key := billKeyID(e.BillingKey, e.KeyIndex, e.KeyCount, e.Mode)
			amount := float64(e.Quota) / e.Unit
			face += amount
			observed[key] += amount
			return key != ""
		})
		if err != nil || !ok || face-prev.FaceUsd > .000001 {
			return nil, false, err
		}
		if prev.FaceUsd-face > .000001 {
			key, known, err := legacyWindowKey(ctx, db, bill.SupplyId, prev.WindowStart, prev.WindowEnd)
			if err != nil || !known || (len(observed) > 0 && (len(observed) != 1 || observed[key] == 0)) {
				return nil, false, err
			}
			observed[key] = prev.FaceUsd
		}
		for key, amount := range observed {
			totals[key] += amount
		}
	}
	return totals, true, nil
}

func priceTierEvents(ctx context.Context, db *gorm.DB, bill models.SettleBill, opening, window map[string]float64, tierRows map[tierUsageID]*billQuoteUsage, units map[int64]float64, quotes []models.ModelQuote) (bool, error) {
	spend := make(map[string]float64)
	ok, err := walkKeyEvents(ctx, db, bill.SupplyId, bill.WindowStart, bill.WindowEnd, func(e keyUsageEvent) bool {
		key := billKeyID(e.BillingKey, e.KeyIndex, e.KeyCount, e.Mode)
		if key == "" {
			return false
		}
		start := opening[key] + spend[key]
		amount := float64(e.Quota) / e.Unit
		spend[key] += amount
		day := models.RequestLogDayStart(e.CreatedAt)
		row := tierRows[tierUsageID{e.ChannelID, e.PoolID, e.GroupID, day, e.ModelName, key, slotNumber(e.KeyIndex)}]
		if row == nil {
			return true // Flat-priced and unquoted events also advance this key.
		}
		q := billModelQuote(quotes, e.GroupID, bill.Type, e.ModelName, time.Unix(day, 0).UTC().Format(pricingDate))
		if len(row.TierAmounts) == 0 {
			for _, tier := range q.Tiers {
				row.TierAmounts = append(row.TierAmounts, billTierAmount{FromAmount: tier.FromAmount, Rate: tier.Rate})
			}
		}
		for i := range row.TierAmounts {
			tier := &row.TierAmounts[i]
			end := start + amount
			if i+1 < len(row.TierAmounts) {
				end = min(end, row.TierAmounts[i+1].FromAmount)
			}
			tier.FaceUSD += max(0, end-max(start, tier.FromAmount))
		}
		return true
	})
	if err != nil || !ok || len(window) != len(spend) {
		return false, err
	}
	for key, amount := range window {
		if math.Abs(spend[key]-amount) > .000001 {
			return false, nil
		}
	}
	for _, row := range tierRows {
		allocated := 0.0
		for _, tier := range row.TierAmounts {
			allocated += tier.FaceUSD
		}
		if math.Abs(allocated-row.Quota/units[row.PoolID]) > .000001 {
			return false, nil
		}
	}
	return true, nil
}
