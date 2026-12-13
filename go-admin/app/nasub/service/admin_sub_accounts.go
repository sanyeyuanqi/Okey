package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	coreservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

type AdminSubAccounts struct{ coreservice.Service }

func adminSubAccountCaller(c channels.Caller) error {
	if c.UserID <= 0 || c.Supplier {
		return ValidationError{errors.New("仅后台账号可以管理子账户")}
	}
	return nil
}

// A child's parent is sys_user.create_by. Scope follows the parent supplier's
// creator, not the child row's creator (which is the supplier, not the admin).
func adminSubAccountsBase(tx *gorm.DB, c channels.Caller) *gorm.DB {
	db := tx.Table("sys_user child").
		Joins("JOIN nasub_portal_profile cp ON cp.user_id = child.user_id AND cp.level = ?", models.LevelSub).
		Joins("JOIN sys_user parent ON parent.user_id = child.create_by AND parent.deleted_at = 0").
		Joins("JOIN nasub_portal_profile pp ON pp.user_id = parent.user_id AND pp.level = ?", models.LevelMaster).
		Where("child.deleted_at = 0")
	if !c.AllData {
		db = db.Where("parent.create_by = ?", c.UserID)
	}
	return db
}

func (e *AdminSubAccounts) List(ctx context.Context, c channels.Caller, q dto.AdminSubAccountsGetPageReq, list *[]dto.AdminSubAccountView, count *int64) error {
	if err := adminSubAccountCaller(c); err != nil {
		return err
	}
	if q.Status != "" && q.Status != "1" && q.Status != "2" {
		return ValidationError{errors.New("状态无效")}
	}
	if q.ParentID < 0 {
		return ValidationError{errors.New("所属供应商无效")}
	}
	base := func() *gorm.DB {
		db := adminSubAccountsBase(e.Orm.WithContext(ctx), c)
		if value := strings.TrimSpace(q.Username); value != "" {
			db = db.Where("child.username LIKE ?", "%"+value+"%")
		}
		if value := strings.TrimSpace(q.NickName); value != "" {
			db = db.Where("child.nick_name LIKE ?", "%"+value+"%")
		}
		if q.ParentID > 0 {
			db = db.Where("parent.user_id = ?", q.ParentID)
		}
		if q.Status != "" {
			db = db.Where("child.status = ?", q.Status)
		}
		return db
	}
	if err := base().Count(count).Error; err != nil {
		return err
	}
	var rows []struct {
		UserID, ParentID                                           int
		Username, NickName, Status, ParentUsername, ParentNickName string
		MadeAt                                                     time.Time
	}
	if err := base().Select("child.user_id AS user_id, child.username, child.nick_name, child.status, parent.user_id AS parent_id, parent.username AS parent_username, parent.nick_name AS parent_nick_name, cp.created_at AS made_at").
		Order("child.user_id DESC").Limit(q.GetPageSize()).Offset((q.GetPageIndex() - 1) * q.GetPageSize()).Scan(&rows).Error; err != nil {
		return err
	}
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.UserID)
	}
	type aggregate struct {
		OwnerUserID             int
		Channels, Cached, Total int64
		UsedQuota               float64
	}
	aggregates := make(map[int]aggregate, len(ids))
	if len(ids) > 0 {
		var values []aggregate
		if err := e.Orm.WithContext(ctx).Table("nasub_channel").Where("owner_user_id IN ?", ids).
			Select("owner_user_id, SUM(CASE WHEN deleted_at = 0 THEN 1 ELSE 0 END) AS channels, COUNT(cached_used_quota) AS cached, COUNT(*) AS total, COALESCE(SUM(cached_used_quota),0) AS used_quota").Group("owner_user_id").Scan(&values).Error; err != nil {
			return err
		}
		for _, value := range values {
			aggregates[value.OwnerUserID] = value
		}
	}
	unit := homeUnitUsd()
	*list = make([]dto.AdminSubAccountView, 0, len(rows))
	for _, row := range rows {
		value := aggregates[row.UserID]
		item := dto.AdminSubAccountView{UserID: row.UserID, Username: row.Username, NickName: row.NickName, Status: row.Status,
			ParentID: row.ParentID, ParentUsername: row.ParentUsername, ParentNickName: row.ParentNickName, Channels: value.Channels}
		if !row.MadeAt.IsZero() {
			item.MadeAt = row.MadeAt.Unix()
		}
		if unit > 0 && value.Cached == value.Total {
			usd := value.UsedQuota * unit
			if !math.IsInf(usd, 0) && !math.IsNaN(usd) {
				item.UsedUSD = &usd
			}
		}
		*list = append(*list, item)
	}
	return nil
}

func adminSubAccountParent(tx *gorm.DB, c channels.Caller, parentID int, enabled bool) (adminmodels.SysUser, error) {
	var parent adminmodels.SysUser
	query := tx.Model(&adminmodels.SysUser{}).Joins("JOIN nasub_portal_profile pp ON pp.user_id = sys_user.user_id AND pp.level = ?", models.LevelMaster).
		Where("sys_user.user_id = ?", parentID)
	if !c.AllData {
		query = query.Where("sys_user.create_by = ?", c.UserID)
	}
	if enabled {
		query = query.Where("sys_user.status = ?", "2")
	}
	err := query.Clauses(clause.Locking{Strength: "UPDATE"}).First(&parent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return parent, ValidationError{errors.New("所属供应商不存在、已停用或无权管理")}
	}
	return parent, err
}

func (e *AdminSubAccounts) Create(ctx context.Context, c channels.Caller, req dto.AdminSubAccountCreateReq) (int, error) {
	if err := adminSubAccountCaller(c); err != nil {
		return 0, err
	}
	if req.ParentID <= 0 {
		return 0, ValidationError{errors.New("请选择所属供应商")}
	}
	username, nickName := strings.TrimSpace(req.Username), strings.TrimSpace(req.NickName)
	if err := supplierFormChecks(username, nickName); err != nil {
		return 0, err
	}
	id := 0
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var role adminmodels.SysRole
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("role_key = ? AND status = ?", models.RoleKeyPortalSub, "2").First(&role).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ValidationError{errors.New("子账户角色未配置或已停用")}
			}
			return err
		}
		var grants int64
		if err := tx.Table("sys_role_menu").Where("role_id = ?", role.RoleId).Count(&grants).Error; err != nil {
			return err
		}
		if grants == 0 {
			return ValidationError{errors.New("子账户角色尚未配置菜单权限")}
		}
		parent, err := adminSubAccountParent(tx, c, req.ParentID, true)
		if err != nil {
			return err
		}
		var taken int64
		if err := tx.Unscoped().Model(&adminmodels.SysUser{}).Where("username = ?", username).Count(&taken).Error; err != nil {
			return err
		}
		if taken > 0 {
			return ValidationError{errors.New("用户名已存在")}
		}
		// Reuse the account/profile transaction and fixed default credential.
		supplier := Suppliers{Service: e.Service}
		supplier.Orm = tx
		id, err = supplier.createSupplierAccount(ctx, username, nickName, role.RoleId, models.LevelSub, parent.UserId)
		return err
	})
	if err != nil {
		return 0, err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: int(c.UserID), ActorName: c.Username, Action: "user.admin_create_sub_account", Target: "user", TargetID: fmt.Sprint(id), Success: true,
		Detail: audit.Detail{"username": username, "parent_id": req.ParentID, "target_role": models.RoleKeyPortalSub}})
	return id, nil
}

func (e *AdminSubAccounts) Update(ctx context.Context, c channels.Caller, req dto.AdminSubAccountUpdateReq) error {
	if err := adminSubAccountCaller(c); err != nil {
		return err
	}
	if req.ID <= 0 {
		return ValidationError{errors.New("子账户不存在或无权管理")}
	}
	nickName := strings.TrimSpace(req.NickName)
	if nickName == "" || len([]rune(nickName)) > 128 {
		return ValidationError{errors.New("昵称必填且不超过128个字符")}
	}
	if req.Password != "" && (len(req.Password) < 6 || len(req.Password) > 128) {
		return ValidationError{errors.New("密码须为6至128个字符")}
	}
	if req.Status != "" && req.Status != "1" && req.Status != "2" {
		return ValidationError{errors.New("状态无效")}
	}
	err := e.Orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The full child/parent scope is checked before locking the user row;
		// changing a nickname/status never changes its role or ownership chain.
		var target struct{ UserID, ParentID int }
		if err := adminSubAccountsBase(tx, c).Where("child.user_id = ?", req.ID).
			Select("child.user_id AS user_id,parent.user_id AS parent_id").Take(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ValidationError{errors.New("子账户不存在或无权管理")}
			}
			return err
		}
		if _, err := adminSubAccountParent(tx, c, target.ParentID, false); err != nil {
			var invalid ValidationError
			if errors.As(err, &invalid) {
				return ValidationError{errors.New("子账户不存在或无权管理")}
			}
			return err
		}
		var child adminmodels.SysUser
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&child, req.ID).Error; err != nil {
			return err
		}
		if child.CreateBy != target.ParentID {
			return ValidationError{errors.New("子账户不存在或无权管理")}
		}
		fields := map[string]any{"nick_name": nickName, "update_by": int(c.UserID)}
		if req.Status != "" {
			fields["status"] = req.Status
		}
		if req.Password != "" {
			u := adminmodels.SysUser{Password: req.Password}
			if err := u.Encrypt(); err != nil {
				return err
			}
			fields["password"] = u.Password
		}
		return tx.Model(&adminmodels.SysUser{}).Where("user_id = ? AND create_by = ?", req.ID, target.ParentID).Updates(fields).Error
	})
	if err != nil {
		return err
	}
	detail := audit.Detail{"nick_name": nickName}
	if req.Status != "" {
		detail["status"] = req.Status
	}
	if req.Password != "" {
		detail["password"] = "changed"
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: int(c.UserID), ActorName: c.Username, Action: "user.admin_update_sub_account", Target: "user", TargetID: fmt.Sprint(req.ID), Success: true, Detail: detail})
	return nil
}
