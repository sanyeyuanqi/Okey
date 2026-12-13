package service

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm/clause"

	"github.com/casbin/casbin/v3"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/admin/models"
	"go-admin/app/admin/service/dto"
	cDto "go-admin/common/dto"
)

type SysRole struct {
	service.Service
}

// GetPage 获取SysRole列表
func (e *SysRole) GetPage(c *dto.SysRoleGetPageReq, list *[]models.SysRole, count *int64) error {
	var err error
	var data models.SysRole

	err = e.Orm.Model(&data).Preload("SysMenu").
		Scopes(
			cDto.MakeCondition(c.GetNeedSearch()),
			cDto.Paginate(c.GetPageSize(), c.GetPageIndex()),
		).
		Find(list).Limit(-1).Offset(-1).
		Count(count).Error
	if err != nil {
		e.Log.Errorf("db error:%s", err)
		return err
	}
	ids := make([]int, 0, len(*list))
	for _, role := range *list {
		ids = append(ids, role.RoleId)
	}
	if len(ids) == 0 {
		return nil
	}
	var counts []struct {
		RoleId    int
		UserCount int64
	}
	if err := e.Orm.Model(&models.SysUser{}).Select("role_id, COUNT(*) AS user_count").
		Where("role_id IN ?", ids).Group("role_id").Scan(&counts).Error; err != nil {
		return err
	}
	byRole := make(map[int]int64, len(counts))
	for _, row := range counts {
		byRole[row.RoleId] = row.UserCount
	}
	for i := range *list {
		(*list)[i].UserCount = byRole[(*list)[i].RoleId]
	}
	return nil
}

// Get 获取SysRole对象
func (e *SysRole) Get(d *dto.SysRoleGetReq, model *models.SysRole) error {
	var err error
	db := e.Orm.First(model, d.GetId())
	err = db.Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		err = errors.New("查看对象不存在或无权查看")
		e.Log.Errorf("db error:%s", err)
		return err
	}
	if err != nil {
		e.Log.Errorf("db error:%s", err)
		return err
	}
	model.MenuIds, err = e.GetRoleMenuId(model.RoleId)
	if err != nil {
		e.Log.Errorf("get menuIds error, %s", err.Error())
		return err
	}
	return nil
}

// Insert creates a server-owned custom backend role without any grants.
func (e *SysRole) Insert(c *dto.SysRoleInsertReq, cb *casbin.SyncedEnforcer) error {
	return e.Orm.Transaction(func(tx *gorm.DB) error {
		if err := lockRoleCatalogue(tx); err != nil {
			return err
		}
		if err := requireRoleAdministrator(tx, c.CreateBy); err != nil {
			return err
		}
		name, err := customRoleName(tx, c.RoleName, 0)
		if err != nil {
			return err
		}
		key, err := newCustomRoleKey()
		if err != nil {
			return err
		}
		role := models.SysRole{RoleName: name, RoleKey: key, RoleSort: 5, Status: "2", DataScope: "5", Admin: false}
		role.CreateBy = c.CreateBy
		if err := tx.Create(&role).Error; err != nil {
			return err
		}
		c.RoleId, c.RoleName, c.RoleKey, c.Status, c.DataScope, c.Admin = role.RoleId, role.RoleName, role.RoleKey, "2", "5", false
		c.MenuIds, c.SysMenu, c.SysDept, c.DeptIds = nil, nil, nil, nil
		return nil
	})
}

// Update saves the metadata, menu selection and authoritative policies in one
// transaction. Role keys are immutable; only a current superadmin may manage a
// custom role, and its grants stay within the backend business/read domain.
func (e *SysRole) Update(c *dto.SysRoleUpdateReq, cb *casbin.SyncedEnforcer) error {
	var before models.SysRole
	if err := e.Orm.First(&before, c.GetId()).Error; err != nil {
		return err
	}
	if before.RoleKey == "admin" {
		return errors.New("超级管理员拥有全部权限，该预设角色不可修改")
	}
	if c.RoleKey != "" && c.RoleKey != before.RoleKey {
		return errors.New("角色的权限标识不可修改")
	}
	if cb == nil {
		return ErrRolePolicyUnavailable
	}
	var key string
	var policies [][]string
	var keepGrants bool
	err := e.Orm.Transaction(func(tx *gorm.DB) error {
		if err := lockRoleCatalogue(tx); err != nil {
			return err
		}
		var current models.SysRole
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("SysMenu").First(&current, c.GetId()).Error; err != nil {
			return err
		}
		if current.RoleKey == "admin" {
			return errors.New("超级管理员拥有全部权限，该预设角色不可修改")
		}
		custom := models.IsCustomAccountRole(current.RoleKey)
		if _, fixed := models.AccountRoleName(current.RoleKey); !fixed && !custom {
			return errors.New("该角色已停用，请使用有效角色")
		}
		if c.RoleKey != "" && c.RoleKey != current.RoleKey {
			return errors.New("角色的权限标识不可修改")
		}
		name, scope, status := current.RoleName, c.DataScope, c.Status
		if scope == "" {
			scope = current.DataScope
		}
		if status == "" {
			status = current.Status
		}
		if status != "1" && status != "2" {
			return errors.New("角色状态无效")
		}
		if custom {
			if err := requireRoleAdministrator(tx, c.UpdateBy); err != nil {
				return err
			}
			if c.RoleName != "" {
				var err error
				name, err = customRoleName(tx, c.RoleName, current.RoleId)
				if err != nil {
					return err
				}
			}
			if scope != "1" && scope != "5" {
				return ErrCustomRoleScope
			}
			if status != "2" {
				used, err := roleHasAccounts(tx, []int{current.RoleId})
				if err != nil {
					return err
				}
				if used {
					return ErrRoleInUse
				}
			}
		}
		ids := c.MenuIds
		if c.PageIds != nil {
			if c.MenuIds != nil {
				return errors.New("请仅提交页面权限")
			}
			var err error
			ids, keepGrants, err = rolePageMenuIDs(tx, current, c.PageIds)
			if err != nil {
				return err
			}
		}
		if ids == nil && current.SysMenu != nil {
			for _, menu := range *current.SysMenu {
				ids = append(ids, menu.MenuId)
			}
		}
		unique := make([]int, 0, len(ids))
		seen := make(map[int]bool)
		for _, id := range ids {
			if id <= 0 {
				return errors.New("权限菜单不存在，请刷新后重试")
			}
			if !seen[id] {
				seen[id] = true
				unique = append(unique, id)
			}
		}
		menus := make([]models.SysMenu, 0, len(unique))
		if len(unique) > 0 {
			if err := tx.Preload("SysApi").Where("menu_id IN ?", unique).Find(&menus).Error; err != nil {
				return err
			}
		}
		if len(menus) != len(unique) {
			return errors.New("权限菜单不存在，请刷新后重试")
		}
		for _, menu := range menus {
			if custom && !CanGrantMenuToCustomRole(menu) {
				return fmt.Errorf("%w：%s", ErrCustomRoleGrant, menu.Title)
			}
			if (current.RoleKey == "nasub_portal" || current.RoleKey == "nasub_portal_sub") && !workspaceRoleMenuAllowed(menu) {
				return errors.New("供应商和子账户只能配置工作台权限")
			}
		}
		fields := map[string]any{"role_name": name, "status": status, "data_scope": scope, "remark": c.Remark, "update_by": c.UpdateBy}
		if custom {
			fields["admin"] = false
		}
		if err := tx.Model(&models.SysRole{}).Where("role_id = ?", current.RoleId).Updates(fields).Error; err != nil {
			return err
		}
		if keepGrants {
			return nil
		}
		if err := replaceAccountRoleMenus(tx, current.RoleId, unique); err != nil {
			return err
		}
		key = current.RoleKey
		if c.PageIds != nil {
			includeBuiltInPageGrants(menus)
		}
		policies = accountRolePolicies(key, menus)
		return replaceAccountRolePolicies(tx, key, policies)
	})
	if err != nil || keepGrants {
		return err
	}
	return syncAccountRolePolicies(cb, key, policies)
}

// Remove protects built-ins and assigned custom roles, including disabled
// accounts. Assignment and removal share a lock on the target role row.
func (e *SysRole) Remove(c *dto.SysRoleDeleteReq, cb *casbin.SyncedEnforcer) error {
	if len(c.Ids) == 0 {
		return errors.New("请选择需要删除的角色")
	}
	var removed []models.SysRole
	err := e.Orm.Transaction(func(tx *gorm.DB) error {
		if err := lockRoleCatalogue(tx); err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("role_id IN ?", c.Ids).Order("role_id").Find(&removed).Error; err != nil {
			return err
		}
		if len(removed) == 0 {
			return errors.New("角色不存在")
		}
		for _, role := range removed {
			if _, fixed := models.AccountRoleName(role.RoleKey); fixed {
				return errors.New("系统固定角色不可删除")
			}
			if models.IsCustomAccountRole(role.RoleKey) {
				if err := requireRoleAdministrator(tx, c.ActorID); err != nil {
					return err
				}
			}
		}
		used, err := roleHasAccounts(tx, c.Ids)
		if err != nil {
			return err
		}
		if used {
			return ErrRoleInUse
		}
		if cb == nil {
			return ErrRolePolicyUnavailable
		}
		for _, role := range removed {
			if err := replaceAccountRoleMenus(tx, role.RoleId, nil); err != nil {
				return err
			}
			if err := tx.Exec("DELETE FROM sys_role_dept WHERE role_id = ?", role.RoleId).Error; err != nil {
				return err
			}
			if err := replaceAccountRolePolicies(tx, role.RoleKey, nil); err != nil {
				return err
			}
			if err := tx.Delete(&role).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, role := range removed {
		if err := syncAccountRolePolicies(cb, role.RoleKey, nil); err != nil {
			return err
		}
	}
	return nil
}

// GetRoleMenuId 获取角色对应的菜单ids
func (e *SysRole) GetRoleMenuId(roleId int) ([]int, error) {
	menuIds := make([]int, 0)
	model := models.SysRole{}
	model.RoleId = roleId
	if err := e.Orm.Model(&model).Preload("SysMenu").First(&model).Error; err != nil {
		return nil, err
	}
	l := *model.SysMenu
	for i := 0; i < len(l); i++ {
		menuIds = append(menuIds, l[i].MenuId)
	}
	return menuIds, nil
}

func (e *SysRole) UpdateDataScope(c *dto.RoleDataScopeReq) *SysRole {
	err := e.Orm.Transaction(func(tx *gorm.DB) error {
		var current models.SysRole
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, c.RoleId).Error; err != nil {
			return err
		}
		if current.RoleKey == "admin" {
			return errors.New("超级管理员的全部数据权限不可修改")
		}
		if models.IsCustomAccountRole(current.RoleKey) {
			if err := requireRoleAdministrator(tx, c.ActorID); err != nil {
				return err
			}
			if c.DataScope != "1" && c.DataScope != "5" {
				return ErrCustomRoleScope
			}
			if len(c.DeptIds) != 0 {
				return ErrCustomRoleScope
			}
		}
		var depts []models.SysDept
		if len(c.DeptIds) > 0 {
			if err := tx.Where("dept_id IN ?", c.DeptIds).Find(&depts).Error; err != nil {
				return err
			}
		}
		if err := tx.Model(&current).Association("SysDept").Replace(&depts); err != nil {
			return err
		}
		return tx.Model(&current).Update("data_scope", c.DataScope).Error
	})
	if err != nil {
		_ = e.AddError(err)
	}
	return e
}

func (e *SysRole) UpdateStatus(c *dto.UpdateStatusReq) error {
	return e.Orm.Transaction(func(tx *gorm.DB) error {
		var current models.SysRole
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, c.GetId()).Error; err != nil {
			return err
		}
		if current.RoleKey == "admin" {
			return errors.New("超级管理员角色不可停用")
		}
		if c.Status != "1" && c.Status != "2" {
			return errors.New("角色状态无效")
		}
		if models.IsCustomAccountRole(current.RoleKey) {
			if err := requireRoleAdministrator(tx, c.UpdateBy); err != nil {
				return err
			}
			if c.Status != "2" {
				used, err := roleHasAccounts(tx, []int{current.RoleId})
				if err != nil {
					return err
				}
				if used {
					return ErrRoleInUse
				}
			}
		}
		return tx.Model(&current).Updates(map[string]any{"status": c.Status, "update_by": c.UpdateBy}).Error
	})
}

// A workspace role must never acquire backend menus, even if a request bypasses
// the permission screen. Supplier identity remains the service-side boundary.
func (e *SysRole) checkWorkspaceMenus(roleKey string, menuIDs []int) error {
	if roleKey != "nasub_portal" && roleKey != "nasub_portal_sub" {
		return nil
	}
	var menus []models.SysMenu
	if len(menuIDs) > 0 {
		if err := e.Orm.Where("menu_id IN ?", menuIDs).Find(&menus).Error; err != nil {
			return err
		}
	}
	if len(menus) != len(menuIDs) {
		return errors.New("权限菜单不存在，请刷新后重试")
	}
	for _, menu := range menus {
		allowed := menu.MenuId == 9600 || menu.MenuId == 9630 || menu.MenuId == 9631
		for _, root := range []string{"/0/9600/", "/0/9630/", "/0/9631/"} {
			if strings.HasPrefix(menu.Paths, root) {
				allowed = true
			}
		}
		if !allowed {
			return errors.New("供应商和子账户只能配置工作台权限")
		}
	}
	return nil
}

// GetWithName 获取SysRole对象
func (e *SysRole) GetWithName(d *dto.SysRoleByName, model *models.SysRole) *SysRole {
	var err error
	db := e.Orm.Where("role_name = ?", d.RoleName).First(model)
	err = db.Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		err = errors.New("查看对象不存在或无权查看")
		e.Log.Errorf("db error:%s", err)
		_ = e.AddError(err)
		return e
	}
	if err != nil {
		e.Log.Errorf("db error:%s", err)
		_ = e.AddError(err)
		return e
	}
	model.MenuIds, err = e.GetRoleMenuId(model.RoleId)
	if err != nil {
		e.Log.Errorf("get menuIds error, %s", err.Error())
		_ = e.AddError(err)
		return e
	}
	return e
}

// GetById 获取SysRole对象
func (e *SysRole) GetById(roleId int) ([]string, error) {
	permissions, _, err := e.GetLoginPermissions(roleId)
	return permissions, err
}

// GetLoginPermissions reads only direct grants. A directory added by the
// sidebar to contain a granted page does not grant the dashboard itself.
func (e *SysRole) GetLoginPermissions(roleId int) ([]string, bool, error) {
	var role models.SysRole
	if err := e.Orm.Preload("SysMenu").First(&role, roleId).Error; err != nil {
		return nil, false, err
	}
	dashboardID := dashboardMenuID(role.RoleKey)
	dashboardAccess := dashboardID == 0
	permissions := make([]string, 0)
	for _, menu := range *role.SysMenu {
		if menu.MenuId == dashboardID {
			dashboardAccess = true
		}
		if menu.Permission != "" {
			permissions = append(permissions, menu.Permission)
		}
	}
	return permissions, dashboardAccess, nil
}
