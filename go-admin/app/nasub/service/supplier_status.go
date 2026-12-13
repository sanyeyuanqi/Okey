package service

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
)

func validateSupplierStatus(id, actor, level int, status string) error {
	if status != "1" && status != "2" {
		return ValidationError{errors.New("状态仅可为启用或停用")}
	}
	if id == 1 {
		return ValidationError{errors.New("初始超级管理员不可通过供应商入口修改状态")}
	}
	if level != models.LevelSupplier && level != models.LevelMaster {
		return ValidationError{errors.New("仅可修改供应商状态，子账户请使用子账户管理")}
	}
	if id == actor && status != "2" {
		return ValidationError{errors.New("不能停用当前登录账号")}
	}
	return nil
}

// updateSupplierStatus changes account availability without touching credentials,
// role, supplier identity, parent links, channels or settlement records.
// The HTTP endpoint applies Reachable before entering this service path.
func (e *Suppliers) updateSupplierStatus(ctx context.Context, id int, status string, actor int, actorName string) error {
	var previous string
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var account adminmodels.SysUser
		if err := tx.Select("user_id", "status").Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ValidationError{errors.New("供应商不存在")}
			}
			return err
		}
		var profile models.PortalProfile
		if err := tx.First(&profile, "user_id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ValidationError{errors.New("该用户不是供应商")}
			}
			return err
		}
		if err := validateSupplierStatus(id, actor, profile.Level, status); err != nil {
			return err
		}
		previous = account.Status
		return tx.Model(&adminmodels.SysUser{}).Where("user_id = ?", id).
			Updates(map[string]any{"status": status, "update_by": actor}).Error
	})
	if err != nil {
		return err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: actor, ActorName: actorName, Action: "user.supplier_status",
		Target: "user", TargetID: fmt.Sprint(id), Success: true,
		Detail: audit.Detail{"old_status": previous, "status": status}})
	return nil
}
