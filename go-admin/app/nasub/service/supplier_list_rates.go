package service

import (
	"context"
	"errors"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

// PopulateSupplierRates reads a page's current channel-group discounts in a
// fixed three queries. API callers must first authorize every corresponding
// GET /nasub/users/:id/rates. This layer independently retains creator scope.
// It deliberately does not read profile prices or versioned model quotes.
func (e *Suppliers) PopulateSupplierRates(ctx context.Context, caller channels.Caller, list []dto.SupplierView) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]int, 0, len(list))
	requested := make(map[int]bool, len(list))
	for _, row := range list {
		if !requested[row.UserId] {
			requested[row.UserId] = true
			ids = append(ids, row.UserId)
		}
	}
	var owners []struct {
		UserID   int
		CreateBy int
	}
	q := e.Orm.WithContext(ctx).Table("sys_user u").
		Joins("JOIN nasub_portal_profile p ON p.user_id = u.user_id").
		Where("u.user_id IN ? AND u.deleted_at = 0", ids)
	if !caller.AllData {
		q = q.Where("u.create_by = ?", caller.UserID)
	}
	if err := q.Select("u.user_id, u.create_by").Scan(&owners).Error; err != nil {
		return err
	}
	if len(owners) != len(ids) {
		return ValidationError{errors.New("供应商不存在或无权查看折扣")}
	}
	var groups []models.ChannelGroup
	if err := e.Orm.WithContext(ctx).Select("id", "name", "settle_rate").
		Where("enabled = ?", true).Order("id").Find(&groups).Error; err != nil {
		return err
	}
	parents := make(map[int]int, len(owners))
	for _, owner := range owners {
		parents[owner.UserID] = owner.CreateBy
		if owner.CreateBy > 0 && !requested[owner.CreateBy] {
			requested[owner.CreateBy] = true
			ids = append(ids, owner.CreateBy)
		}
	}
	// Only the latest approved nondeleted row matters, exactly as UserGroups'
	// ascending-id overwrite. Pending/rejected/voided rows do not change a rate.
	type rateRow struct {
		OwnerUserId    int
		ChannelGroupId int
		Rate           float64
	}
	rates := map[int]map[int]float64{}
	if len(groups) > 0 {
		groupIDs := make([]int, len(groups))
		for i, group := range groups {
			groupIDs[i] = group.Id
		}
		var approved []rateRow
		latest := e.Orm.WithContext(ctx).Model(&models.RateApply{}).
			Select("MAX(id) AS id").Where("owner_user_id IN ? AND channel_group_id IN ? AND status = ?", ids, groupIDs, models.RateApplyApproved).
			Group("owner_user_id, channel_group_id")
		if err := e.Orm.WithContext(ctx).Table("nasub_rate_apply ra").
			Joins("JOIN (?) latest ON latest.id = ra.id", latest).
			Select("ra.owner_user_id, ra.channel_group_id, ra.rate").Scan(&approved).Error; err != nil {
			return err
		}
		for _, row := range approved {
			if rates[row.OwnerUserId] == nil {
				rates[row.OwnerUserId] = map[int]float64{}
			}
			rates[row.OwnerUserId][row.ChannelGroupId] = row.Rate
		}
	}
	for i := range list {
		rows := make([]dto.SupplierRateRow, 0, len(groups))
		owner := list[i].UserId
		for _, group := range groups {
			rate := group.SettleRate
			if rate <= 0 {
				rate = 1
			}
			if parent := parents[owner]; parent > 0 && parent != owner && rates[parent][group.Id] > 0 {
				rate = rates[parent][group.Id]
			}
			if rates[owner][group.Id] > 0 {
				rate = rates[owner][group.Id]
			}
			rows = append(rows, dto.SupplierRateRow{GroupId: group.Id, GroupName: group.Name, Rate: rate})
		}
		list[i].Rates = &rows
	}
	return nil
}
