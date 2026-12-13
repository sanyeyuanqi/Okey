package channels

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

func reservedBatchLabel(ctx context.Context, db *gorm.DB, identity string, owner Owner, hits []matchedHit) (string, error) {
	remarks := make([]string, len(hits))
	for i, h := range hits {
		_, remarks[i] = placementIdentity(identity, owner, h, 0)
	}
	var label string
	err := db.WithContext(ctx).Model(&models.ChannelUploadReservation{}).
		Where("remark IN ?", remarks).Limit(1).Pluck("label", &label).Error
	return label, err
}

// An interrupted POST may have a remote channel before it has a local supply.
// Pending placements already encode their owner in the remark. Keep their label
// available for recovery by the request that generated the same placement IDs.
func checkPendingUploadLabel(ctx context.Context, db *gorm.DB, owner int64, label string) error {
	marked := sourceMarkedName(label)
	var labels []string
	err := db.WithContext(ctx).Model(&models.ChannelUploadReservation{}).
		Where("(remark LIKE ? OR remark LIKE ?) AND label IN ?", fmt.Sprintf("admin:a%d:%%", owner), fmt.Sprintf("portal:u%d:%%", owner),
			[]string{marked, strings.TrimPrefix(marked, uploadSourcePrefix)}).Pluck("label", &labels).Error
	if err != nil {
		return err
	}
	for _, pending := range labels {
		if sourceMarkedName(pending) == marked {
			return uploadPrecheckErrf(400, "该标签已有待确认的上传，请填写新标签或留空自动生成")
		}
	}
	return nil
}

type uploadID struct {
	id       int
	existing bool
}

// Allocate from nasub_channel itself, so existing rows, queued uploads and
// concurrent requests share the database's normal ID sequence. The temporary
// rows are inserted and physically removed in one short transaction: no
// unfinished channel is visible to readers, even after a process restart.
func reserveUploadIDs(ctx context.Context, db *gorm.DB, remarks []string, label string) ([]uploadID, error) {
	ids := make([]uploadID, len(remarks))
	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing []models.ChannelUploadReservation
		if err := tx.Where("remark IN ?", remarks).Find(&existing).Error; err != nil {
			return err
		}
		byRemark := make(map[string]int, len(existing))
		for _, r := range existing {
			byRemark[r.Remark] = r.ChannelID
		}
		var reservations []models.ChannelUploadReservation
		var allocated []int
		for i, remark := range remarks {
			if id := byRemark[remark]; id > 0 {
				ids[i] = uploadID{id: id, existing: true}
				continue
			}
			var row models.Channel
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			ids[i].id = row.Id
			allocated = append(allocated, row.Id)
			reservations = append(reservations, models.ChannelUploadReservation{Remark: remark, ChannelID: row.Id, Label: label})
		}
		if len(allocated) == 0 {
			return nil
		}
		if err := tx.Unscoped().Where("id IN ?", allocated).Delete(&models.Channel{}).Error; err != nil {
			return err
		}
		return tx.CreateInBatches(&reservations, 200).Error
	})
	return ids, err
}

func uploadChannelName(category string, channelID int) string {
	return fmt.Sprintf("%s%s-%d", uploadSourcePrefix, category, channelID)
}

// Only for recovering an interrupted upload made by the old naming scheme.
func legacyReservedChannelName(adminID int64, category string, channelID int) string {
	return fmt.Sprintf("okey%d-%s-%d", adminID, category, channelID)
}

// Consume the reservation in the same transaction as the channel and placement.
// Older queued callers that have not written an upstream channel allocate at insert.
func insertUploadedChannel(tx *gorm.DB, row *models.Channel, c NewChannel) error {
	if c.LocalID > 0 {
		if err := affected(tx.Where("channel_id = ? AND remark = ?", c.LocalID, c.Remark).
			Delete(&models.ChannelUploadReservation{})); err != nil {
			return err
		}
		row.Id = c.LocalID
	}
	return tx.Create(row).Error
}
