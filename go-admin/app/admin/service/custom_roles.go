package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/casbin/casbin/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/admin/models"
)

var (
	ErrRoleForbidden         = errors.New("只有超级管理员可以管理角色")
	ErrRoleName              = errors.New("角色名称须为1至40个字符")
	ErrRoleNameTaken         = errors.New("角色名称已存在，请使用其他名称")
	ErrRoleInUse             = errors.New("该角色仍有账号使用，请先调整账号角色")
	ErrCustomRoleGrant       = errors.New("自定义角色不能授予账户、安全或系统配置的管理操作")
	ErrCustomRoleScope       = errors.New("自定义角色的数据范围只能是全部数据或本人数据")
	ErrRolePolicyUnavailable = errors.New("权限服务暂不可用，请稍后重试")
)

func (e *SysRole) RequireRoleAdministrator(actorID int) error {
	return requireRoleAdministrator(e.Orm, actorID)
}

func requireRoleAdministrator(tx *gorm.DB, actorID int) error {
	if actorID <= 0 {
		return ErrRoleForbidden
	}
	var count int64
	if err := tx.Model(&models.SysUser{}).Where("user_id = ? AND status = ?", actorID, "2").
		Where("role_id IN (?)", tx.Model(&models.SysRole{}).Select("role_id").Where("role_key = ? AND status = ?", "admin", "2")).Count(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return ErrRoleForbidden
	}
	return nil
}

// The stable admin row serializes name checks on production SQL engines. Keys
// additionally use 128 random bits and the existing unique role_key index.
func lockRoleCatalogue(tx *gorm.DB) error {
	var admin models.SysRole
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("role_key = ?", "admin").First(&admin).Error
}

func customRoleName(tx *gorm.DB, name string, exceptID int) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 40 {
		return "", ErrRoleName
	}
	for _, key := range []string{"admin", "ops", "nasub_portal", "nasub_portal_sub"} {
		reserved, _ := models.AccountRoleName(key)
		if strings.EqualFold(name, reserved) {
			return "", ErrRoleNameTaken
		}
	}
	var count int64
	if err := tx.Model(&models.SysRole{}).Where("role_name = ? AND role_id <> ?", name, exceptID).Count(&count).Error; err != nil {
		return "", err
	}
	if count > 0 {
		return "", ErrRoleNameTaken
	}
	return name, nil
}

func newCustomRoleKey() (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return models.CustomAccountRolePrefix + hex.EncodeToString(random[:]), nil
}

func roleHasAccounts(tx *gorm.DB, roleIDs []int) (bool, error) {
	var count int64
	err := tx.Model(&models.SysUser{}).Where("role_id IN ?", roleIDs).Count(&count).Error
	return count > 0, err
}

type accountRolePolicyRow struct{ Ptype, V0, V1, V2, V3, V4, V5 string }

func (accountRolePolicyRow) TableName() string { return "casbin_rule" }

type accountRoleMenuRow struct {
	RoleID int `gorm:"column:role_id"`
	MenuID int `gorm:"column:menu_id"`
}

func (accountRoleMenuRow) TableName() string { return "sys_role_menu" }

func replaceAccountRoleMenus(tx *gorm.DB, roleID int, menuIDs []int) error {
	if err := tx.Where("role_id = ?", roleID).Delete(&accountRoleMenuRow{}).Error; err != nil {
		return err
	}
	rows := make([]accountRoleMenuRow, 0, len(menuIDs))
	for _, id := range menuIDs {
		rows = append(rows, accountRoleMenuRow{RoleID: roleID, MenuID: id})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
}

func workspaceRoleMenuAllowed(menu models.SysMenu) bool {
	if menu.MenuId == 9600 || menu.MenuId == 9630 || menu.MenuId == 9631 {
		return true
	}
	for _, prefix := range []string{"/0/9600/", "/0/9630/", "/0/9631/"} {
		if strings.HasPrefix(menu.Paths, prefix) {
			return true
		}
	}
	return false
}

func replaceAccountRolePolicies(tx *gorm.DB, key string, policies [][]string) error {
	if err := tx.Where("ptype = ? AND v0 = ?", "p", key).Delete(&accountRolePolicyRow{}).Error; err != nil {
		return err
	}
	rows := make([]accountRolePolicyRow, 0, len(policies))
	for _, p := range policies {
		rows = append(rows, accountRolePolicyRow{Ptype: "p", V0: p[0], V1: p[1], V2: p[2]})
	}
	if len(rows) == 0 {
		return nil
	}
	return tx.Create(&rows).Error
}

// Persistent policies and role/menu metadata commit together. Reload only
// after commit; if it fails, discard cached grants instead of using stale ones.
func syncAccountRolePolicies(cb *casbin.SyncedEnforcer, key string, policies [][]string) error {
	if cb == nil {
		return ErrRolePolicyUnavailable
	}
	if cb.GetAdapter() != nil {
		if err := cb.LoadPolicy(); err != nil {
			cb.ClearPolicy()
			return fmt.Errorf("%w: %v", ErrRolePolicyUnavailable, err)
		}
		return nil
	}
	// Isolated in-memory enforcers have no adapter to reload, as used in unit
	// tests. Their policy view still follows the committed database selection.
	if _, err := cb.RemoveFilteredPolicy(0, key); err != nil {
		return err
	}
	if len(policies) > 0 {
		_, err := cb.AddNamedPolicies("p", policies)
		return err
	}
	return nil
}
