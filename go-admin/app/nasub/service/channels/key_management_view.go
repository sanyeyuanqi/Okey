package channels

import (
	"cmp"
	"context"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

type KeyManagementMetadata struct {
	SupplierID       int64    `json:"supplier_id,omitempty"`
	SupplierName     string   `json:"supplier_name,omitempty"`
	SubAccountID     int64    `json:"sub_account_id,omitempty"`
	SubAccountName   string   `json:"sub_account_name,omitempty"`
	ChannelGroupID   int      `json:"channel_group_id,omitempty"`
	ChannelGroupIDs  []int    `json:"channel_group_ids,omitempty"`
	ChannelGroupName string   `json:"channel_group_name,omitempty"`
	CostPrice        *float64 `json:"cost_price,omitempty"`
	CostPriority     *int64   `json:"cost_priority"`
	AdminTag         string   `json:"admin_tag,omitempty"`
	PriorityBoost    bool     `json:"priority_boost"`
	SettlementNote   string   `json:"settlement_note,omitempty"`
}

const (
	keySpendAmount    = "COALESCE(key_spend.usd, 0)"
	keyAccountMatches = `EXISTS (
		SELECT 1 FROM sys_user ku
		LEFT JOIN nasub_portal_profile kp ON kp.user_id = ku.user_id AND kp.level = ?
		LEFT JOIN nasub_portal_profile mp ON mp.user_id = ku.create_by AND mp.level = ?
		LEFT JOIN sys_user mu ON mp.user_id = mu.user_id AND mu.deleted_at = 0
		WHERE ku.user_id = nasub_channel.owner_user_id AND ku.deleted_at = 0
			AND (ku.username LIKE ? OR ku.nick_name LIKE ? OR
			     (kp.user_id IS NOT NULL AND (mu.username LIKE ? OR mu.nick_name LIKE ?)))
	)`
)

type keyManagementFilter struct {
	caller       Caller
	periodSpend  *gorm.DB
	minimumSpend *float64
	sortBySpend  bool
	adminTag     string
}

func validateKeyManagementQuery(c Caller, q ListQuery) error {
	if !q.KeyManagement {
		return nil
	}
	if c.Supplier || c.UserID <= 0 {
		return errf(http.StatusForbidden, "仅后台账号可使用密钥管理视图")
	}
	if !q.FlatView {
		return errf(http.StatusBadRequest, "密钥管理视图需要 view=flat")
	}
	if q.Sort != "" && q.Sort != "spend_desc" {
		return errf(http.StatusBadRequest, "不支持的密钥管理排序")
	}
	if v := q.MinSpend; v != nil && (*v < 0 || math.IsNaN(*v) || math.IsInf(*v, 0)) {
		return errf(http.StatusBadRequest, "最低消费必须是非负金额")
	}
	return nil
}

func (f *Filter) enableKeyManagement(ctx context.Context, orm *gorm.DB, c Caller, q ListQuery) error {
	period, err := parseSpendRange(q.StartDate, q.EndDate, time.Now())
	if err != nil {
		return err
	}
	f.keyView = &keyManagementFilter{caller: c, adminTag: strings.TrimSpace(q.AdminTag)}
	if q.Sort == "spend_desc" || q.MinSpend != nil {
		// The outer query reapplies label, tag and category as needed for
		// the list and each filter's available choices.
		base := *f
		base.Label = ""
		base.CategoryCode = ""
		base.keyView = &keyManagementFilter{caller: c}
		db := orm.WithContext(ctx)
		visible := base.scope(db.Model(&models.Channel{})).Select("id")
		f.keyView.periodSpend = spendQuery(db, period, nil, visible, false)
		f.keyView.minimumSpend = q.MinSpend
		f.keyView.sortBySpend = q.Sort == "spend_desc"
	}
	return nil
}

func (f keyManagementFilter) scope(db *gorm.DB) *gorm.DB {
	if f.adminTag != "" {
		db = db.Where("nasub_channel.admin_tag = ?", f.adminTag)
	}
	if f.periodSpend != nil {
		db = db.Joins("LEFT JOIN (?) AS key_spend ON key_spend.bucket = nasub_channel.id", f.periodSpend)
	}
	if f.minimumSpend != nil {
		db = db.Where(keySpendAmount+" >= ?", *f.minimumSpend)
	}
	return db
}

func (f keyManagementFilter) batchRemarkMatches(like string) (string, []any) {
	cond := "EXISTS (SELECT 1 FROM nasub_supply note WHERE note.id = nasub_channel.supply_id AND note.deleted_at = 0 AND note.remark LIKE ?"
	args := []any{like}
	if !f.caller.AllData {
		cond += " AND note.admin_id = ?"
		args = append(args, f.caller.UserID)
	}
	return cond + ")", args
}

type keyAccount struct {
	OwnerID     int64
	Name        string
	Level       int
	CostPrice   *float64
	ParentID    int64
	ParentName  string
	ParentPrice *float64
}

func keyManagementAccounts(db *gorm.DB, ownerIDs []int64) (map[int64]keyAccount, error) {
	var rows []keyAccount
	err := db.Table("nasub_portal_profile p").
		Joins("JOIN sys_user owner ON owner.user_id = p.user_id AND owner.deleted_at = 0").
		Joins("LEFT JOIN nasub_portal_profile pp ON pp.user_id = owner.create_by AND pp.level = ? AND p.level = ?", models.LevelMaster, models.LevelSub).
		Joins("LEFT JOIN sys_user parent ON parent.user_id = pp.user_id AND parent.deleted_at = 0").
		Where("p.user_id IN ?", ownerIDs).
		Select(`p.user_id AS owner_id, COALESCE(NULLIF(owner.nick_name, ''), owner.username) AS name, p.level,
			p.cost_price, COALESCE(parent.user_id, 0) AS parent_id,
			COALESCE(NULLIF(parent.nick_name, ''), parent.username, '') AS parent_name,
			pp.cost_price AS parent_price`).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	accounts := make(map[int64]keyAccount, len(rows))
	for _, row := range rows {
		accounts[row.OwnerID] = row
	}
	return accounts, nil
}

func keyManagementGroupIDs(m Mapping, cfgs map[int]*SupplyCfg, templates map[int64]templateSummary) []int {
	if cfg := cfgs[m.SupplyID]; cfg != nil && cfg.batchGroupID > 0 {
		return []int{cfg.batchGroupID}
	}
	if m.TemplateID != nil {
		return templates[*m.TemplateID].groupIDs
	}
	return nil
}

func populateKeyManagementRows(ctx context.Context, orm *gorm.DB, list []ListItem, mappings []Mapping,
	templates map[int64]templateSummary, cfgs map[int]*SupplyCfg) error {
	if len(list) == 0 {
		return nil
	}
	db := orm.WithContext(ctx)
	ownerIDs, channelIDs := make([]int64, 0, len(list)), make([]int, 0, len(list))
	var groupIDs []int
	for _, m := range mappings {
		channelIDs = append(channelIDs, m.ChannelID)
		ownerIDs = append(ownerIDs, m.OwnerUserID)
		groupIDs = append(groupIDs, keyManagementGroupIDs(m, cfgs, templates)...)
	}
	accounts, err := keyManagementAccounts(db, ownerIDs)
	if err != nil {
		return err
	}
	var groups []models.ChannelGroup
	if len(groupIDs) > 0 {
		if err := db.Select("id, name").Where("id IN ?", groupIDs).Find(&groups).Error; err != nil {
			return err
		}
	}
	groupNames := make(map[int]string, len(groups))
	for _, group := range groups {
		groupNames[group.Id] = group.Name
	}
	type channelMeta struct {
		ID             int
		AdminTag       string
		PriorityBoost  bool
		CostPriority   *int64
		SettlementNote string
	}
	var rows []channelMeta
	if err := db.Model(&models.Channel{}).Select("id, admin_tag, priority_boost, cost_priority, settlement_note").
		Where("id IN ?", channelIDs).Scan(&rows).Error; err != nil {
		return err
	}
	metaByID := make(map[int]channelMeta, len(rows))
	for _, row := range rows {
		metaByID[row.ID] = row
	}

	for i, m := range mappings {
		item := &list[i]
		cfg := metaByID[m.ChannelID]
		meta := &KeyManagementMetadata{
			AdminTag: cfg.AdminTag, PriorityBoost: cfg.PriorityBoost, CostPriority: cfg.CostPriority, SettlementNote: cfg.SettlementNote,
		}
		if account, ok := accounts[m.OwnerUserID]; ok {
			if account.Level == models.LevelSub {
				meta.SupplierID, meta.SupplierName = account.ParentID, account.ParentName
				meta.SubAccountID, meta.SubAccountName = account.OwnerID, account.Name
				if account.ParentID > 0 {
					meta.CostPrice = account.ParentPrice
				}
			} else {
				meta.SupplierID, meta.SupplierName, meta.CostPrice = account.OwnerID, account.Name, account.CostPrice
			}
		}
		var names []string
		for _, id := range keyManagementGroupIDs(m, cfgs, templates) {
			if name := groupNames[id]; name != "" && !slices.Contains(meta.ChannelGroupIDs, id) {
				meta.ChannelGroupIDs = append(meta.ChannelGroupIDs, id)
				names = append(names, name)
			}
		}
		if len(meta.ChannelGroupIDs) == 1 {
			meta.ChannelGroupID = meta.ChannelGroupIDs[0]
		}
		meta.ChannelGroupName = strings.Join(names, "、")
		item.KeyManagementMetadata = meta
		restrictKeyManagementChannel(item, m)
	}
	return nil
}

func restrictKeyManagementChannel(row *ListItem, mapping Mapping) {
	sp := ParseSpec(mapping.Spec)
	base := cmp.Or(sp.BaseURL, sp.Extra.BaseURL)
	if base == "" && row.BaseURL != nil {
		base = *row.BaseURL
	}
	row.BaseURL = keyManagementOrigin(base)
	row.OtherInfo, row.ChannelInfo = "", nil
	row.EditExtra = nil
	if row.EditSetting != nil {
		row.EditSetting.Proxy = ""
	}
	if row.SupplyCfg != nil {
		copy := *row.SupplyCfg
		copy.Proxy = ""
		row.SupplyCfg = &copy
	}
	for i := range row.Placements {
		row.Placements[i].Error = ""
	}
}

var originDomain = regexp.MustCompile(`^[a-zA-Z0-9.-]+$`)

// Only the validated origin is displayed. A provider URL may embed
// credentials in userinfo, its path, query or fragment.
func keyManagementOrigin(raw string) *string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Opaque != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil
	}
	host := u.Hostname()
	if net.ParseIP(host) == nil && !originDomain.MatchString(host) {
		return nil
	}
	origin := (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
	return &origin
}
