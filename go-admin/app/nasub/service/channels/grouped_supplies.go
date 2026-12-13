package channels

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
)

// Grouped spending follows UTC billing days. Frozen bills already contain the
// face amount at the unit that applied then. After the freeze watermark only
// attributed consumption logs can be dated; a lifetime counter cannot tell
// which part of an unbilled balance belongs to a selected day.
type spendRange struct {
	start, end time.Time // exclusive end
}

func monthToDate(now time.Time) spendRange {
	today := now.UTC().Truncate(24 * time.Hour)
	return spendRange{today.AddDate(0, 0, 1-today.Day()), today.AddDate(0, 0, 1)}
}

func parseSpendRange(start, end string, now time.Time) (spendRange, error) {
	if start == "" && end == "" {
		return monthToDate(now), nil
	}
	a, ea := time.Parse(time.DateOnly, start)
	b, eb := time.Parse(time.DateOnly, end)
	if ea != nil || eb != nil || a.After(b) {
		return spendRange{}, errf(400, "请选择有效的起止日期（YYYY-MM-DD）")
	}
	return spendRange{a, b.AddDate(0, 0, 1)}, nil
}

type GroupSummary struct {
	ChannelCount            int64          `json:"channel_count"`
	TotalUsedDollar         float64        `json:"total_used_dollar"`
	MonthUsedDollar         float64        `json:"month_used_dollar"`
	PeriodUsedDollar        float64        `json:"period_used_dollar"`
	CategorySpend           *CategorySpend `json:"category_spend,omitempty"`
	LastSnapshotAt          *int64         `json:"last_snapshot_at,omitempty"`
	SnapshotIntervalSeconds int64          `json:"snapshot_interval_seconds,omitempty"`
}

// Count current credentials once even if the same key was published to several
// sites. A missing slot history (legacy uploads or an uncertain rotation)
// makes the count unknown for this batch. Fingerprints stay on the server.
func populateCurrentKeyCounts(db *gorm.DB, rows []SupplyRow, ids []int, now int64) error {
	var placements []struct {
		SupplyID int
		History  []byte
	}
	if err := db.Table("nasub_channel c").
		Select("c.supply_id, p.billing_key_history AS history").
		Joins("JOIN nasub_channel_placement p ON p.channel_id = c.id").
		Where("c.supply_id IN ? AND c.deleted_at = 0 AND p.state = ? AND (p.state_hash IS NULL OR p.state_hash <> 0)", ids, models.PlacementCreated).
		Scan(&placements).Error; err != nil {
		return err
	}
	keys := make(map[int]map[string]struct{}, len(ids))
	unknown := make(map[int]bool)
	for _, p := range placements {
		var history []models.BillingKeyVersion
		if json.Unmarshal(p.History, &history) != nil {
			unknown[p.SupplyID] = true
			continue
		}
		var slots []string
		for i := len(history) - 1; i >= 0; i-- {
			if history[i].From <= now {
				slots = history[i].Slots
				break
			}
		}
		if len(slots) == 0 {
			unknown[p.SupplyID] = true
			continue
		}
		if keys[p.SupplyID] == nil {
			keys[p.SupplyID] = make(map[string]struct{})
		}
		for _, slot := range slots {
			keys[p.SupplyID][slot] = struct{}{}
		}
	}
	for i := range rows {
		id := rows[i].ID
		if !unknown[id] {
			count := len(keys[id])
			rows[i].CurrentKeyCount = &count
		}
	}
	return nil
}

// Read only the authorized batches' or channels' data. For summary totals
// aggregate in SQL across the full filtered set, independent of pagination.
func spendQuery(db *gorm.DB, dates spendRange, supplyIDs, channelIDs any, total bool) *gorm.DB {
	key := "b.supply_id"
	frozen := db.Table("nasub_settle_bill b").Where("b.status IN ? AND b.bill_date >= ? AND b.bill_date < ?",
		[]int{models.BillSettled, models.BillUnsettled}, dates.start.Format(time.DateOnly), dates.end.Format(time.DateOnly))
	face := "b.face_usd"
	liveKey := "l.supply_id"
	live := db.Table("nasub_request_log l").
		Joins("JOIN nasub_supply s ON s.id = l.supply_id").
		Joins("JOIN nasub_pool p ON p.id = l.pool_id AND p.quota_per_unit > 0").
		Where("l.type = ? AND l.created_at >= ? AND l.created_at < ? AND l.created_at >= s.billed_at",
			models.RequestLogConsume, dates.start.Unix(), dates.end.Unix())
	if channelIDs != nil {
		key, liveKey, face = "d.channel_id", "l.channel_id", "d.face_usd"
		frozen = frozen.Joins("JOIN nasub_settle_bill_channel d ON d.bill_id = b.id").Where("d.channel_id IN (?)", channelIDs)
		live = live.Where("l.channel_id IN (?)", channelIDs)
	} else {
		frozen = frozen.Where("b.supply_id IN (?)", supplyIDs)
		live = live.Where("l.supply_id IN (?)", supplyIDs)
	}
	if total {
		key, liveKey = "0", "0"
	} else {
		frozen = frozen.Group(key)
		live = live.Group(liveKey)
	}
	frozen = frozen.Select(key + " AS bucket, COALESCE(SUM(" + face + "),0) AS usd")
	live = live.Select(liveKey + " AS bucket, COALESCE(SUM(1.0*l.quota/p.quota_per_unit),0) AS usd")
	return db.Table("(? UNION ALL ?) AS amounts", frozen, live).
		Select("bucket, SUM(usd) AS usd").Group("bucket")
}

func groupedSpend(db *gorm.DB, dates spendRange, supplyIDs, channelIDs any, total bool) (map[int]float64, error) {
	var rows []struct {
		Bucket int
		USD    float64
	}
	if err := spendQuery(db, dates, supplyIDs, channelIDs, total).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[int]float64, len(rows))
	for _, row := range rows {
		out[row.Bucket] = row.USD
	}
	return out, nil
}

// CategorySpend spans all pages and retains every filter except the category
// itself. A missing code has no consumption in the requested period.
type CategorySpend struct {
	TotalDollar float64            `json:"total_dollar"`
	ByCategory  map[string]float64 `json:"by_category"`
}

func (s *CategorySpend) amount(code string) float64 {
	if code == "" {
		return s.TotalDollar
	}
	return s.ByCategory[models.CanonicalModelCategoryCode(code)]
}

// Classify once per spending batch/channel after combining bills and live
// usage. Joining individual child channels to batch amounts would multiply
// the spend for multi-key uploads.
func spendByCategory(db *gorm.DB, dates spendRange, supplyIDs, channelIDs any) (*CategorySpend, error) {
	spend := spendQuery(db, dates, supplyIDs, channelIDs, false)
	table, captured, intake := "nasub_supply", batchSpecAttribute(db, "upload_category"), "nasub_supply.type"
	if channelIDs != nil {
		table, captured, intake = "nasub_channel", specAttribute(db, "nasub_channel.spec", "upload_category"), channelIntakeType
	}
	var rows []struct {
		Captured string
		Intake   int
		USD      float64
	}
	if err := db.Table("(?) AS spend", spend).
		Joins("JOIN " + table + " ON " + table + ".id = spend.bucket").
		Select(captured + " AS captured, " + intake + " AS intake, SUM(spend.usd) AS usd").
		Group("captured, intake").Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := &CategorySpend{ByCategory: make(map[string]float64, len(rows))}
	for _, row := range rows {
		code := classifyUpload(row.Captured, 0, row.Intake).CategoryCode
		result.ByCategory[code] += row.USD
		result.TotalDollar += row.USD
	}
	return result, nil
}

func (Service) PopulateGroupedSupplies(ctx context.Context, c Caller, q SuppliesQuery, rows []SupplyRow, start, end string) (*GroupSummary, error) {
	now := time.Now()
	period, err := parseSpendRange(start, end, now)
	if err != nil {
		return nil, err
	}
	db := runtime.Orm().WithContext(ctx)
	base, err := filteredSupplies(ctx, db, c, q)
	if err != nil {
		return nil, err
	}
	visible := base.Select("id")
	var snapshot struct {
		Count          int64
		Quota          float64
		LastSnapshotAt *int64
	}
	if err := db.Unscoped().Model(&models.Channel{}).
		Select(`COUNT(CASE WHEN deleted_at = 0 THEN 1 END) AS count,
			COALESCE(SUM(cached_used_quota),0) AS quota,
			MAX(CASE WHEN deleted_at = 0 THEN NULLIF(cached_updated_at, 0) END) AS last_snapshot_at`).
		Where("supply_id IN (?)", visible).Scan(&snapshot).Error; err != nil {
		return nil, err
	}
	allCategories := visible
	if q.CategoryCode != "" {
		unfiltered := q
		unfiltered.CategoryCode = ""
		other, err := filteredSupplies(ctx, db, c, unfiltered)
		if err != nil {
			return nil, err
		}
		allCategories = other.Select("id")
	}
	categories, err := spendByCategory(db, period, allCategories, nil)
	if err != nil {
		return nil, err
	}
	amount := categories.amount(q.CategoryCode)
	currentMonth := monthToDate(now)
	monthTotal := amount
	if period != currentMonth {
		month, err := groupedSpend(db, currentMonth, visible, nil, true)
		if err != nil {
			return nil, err
		}
		monthTotal = month[0]
	}
	summary := &GroupSummary{
		ChannelCount: snapshot.Count, TotalUsedDollar: snapshotDollar(runtime.Pools(), snapshot.Quota),
		MonthUsedDollar: monthTotal, PeriodUsedDollar: amount, CategorySpend: categories,
		LastSnapshotAt: snapshot.LastSnapshotAt, SnapshotIntervalSeconds: int64(runtime.ChannelSnapshotInterval() / time.Second),
	}
	if len(rows) == 0 {
		return summary, nil
	}
	ids := make([]int, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	if err := populateCurrentKeyCounts(db, rows, ids, now.Unix()); err != nil {
		return nil, err
	}
	spend, err := groupedSpend(db, period, ids, nil, false)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		amount := spend[rows[i].ID]
		rows[i].PeriodUsedDollar = &amount
	}
	return summary, nil
}

func (Service) PopulateChannelSpend(ctx context.Context, rows []ListItem, start, end string) error {
	period, err := parseSpendRange(start, end, time.Now())
	if err != nil || len(rows) == 0 {
		return err
	}
	ids := make([]int, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	spend, err := groupedSpend(runtime.Orm().WithContext(ctx), period, nil, ids, false)
	if err != nil {
		return err
	}
	for i := range rows {
		amount := spend[rows[i].ID]
		rows[i].PeriodUsedDollar = &amount
	}
	return nil
}
