package version_local

import (
	"fmt"
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

const adminSubAccountsAPI = "/api/v1/nasub/admin/sub-accounts"

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("local-navigation").SetVersion(migration.GetFilename(fileName), applyLocalStandaloneAccounts)
}

type standaloneAccountMenu struct {
	menu    adminmodels.SysMenu
	apis    []adminmodels.SysApi
	actions []standaloneAccountMenu
}

func applyLocalStandaloneAccounts(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var applied int64
		if err := tx.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, appCode).Count(&applied).Error; err != nil || applied > 0 {
			return err
		}

		var overview adminmodels.SysMenu
		if err := tx.First(&overview, 9500).Error; err != nil {
			return err
		}
		var admin adminmodels.SysRole
		if err := tx.Where("role_key = ?", "admin").First(&admin).Error; err != nil {
			return err
		}

		pages := []standaloneAccountMenu{
			{
				menu: adminmodels.SysMenu{
					MenuName: "SysAdminAccounts", Title: "管理员", MenuType: "C", Icon: "user",
					Path: "/admin/admin-accounts", Component: "/admin/admin-accounts/index", Sort: 3,
					Permission: "admin:sysUser:list",
				},
				apis: []adminmodels.SysApi{
					{Path: "/api/v1/sys-user", Action: "GET", Title: "管理员列表"},
					{Path: "/api/v1/role", Action: "GET", Title: "角色列表"},
				},
				actions: []standaloneAccountMenu{
					{menu: adminmodels.SysMenu{MenuName: "SysAdminAccountsAdd", Title: "新建管理员", MenuType: "F", Sort: 1, Permission: "admin:sysUser:add"},
						apis: []adminmodels.SysApi{{Path: "/api/v1/sys-user", Action: "POST", Title: "创建用户"}}},
					{menu: adminmodels.SysMenu{MenuName: "SysAdminAccountsEdit", Title: "编辑及启停管理员", MenuType: "F", Sort: 2, Permission: "admin:sysUser:edit"},
						apis: []adminmodels.SysApi{
							{Path: "/api/v1/sys-user/:id", Action: "GET", Title: "用户详情"},
							{Path: "/api/v1/sys-user", Action: "PUT", Title: "编辑用户"},
							{Path: "/api/v1/user/status", Action: "PUT", Title: "更新用户状态"},
						}},
					{menu: adminmodels.SysMenu{MenuName: "SysAdminAccountsRemove", Title: "删除管理员", MenuType: "F", Sort: 3, Permission: "admin:sysUser:remove"},
						apis: []adminmodels.SysApi{{Path: "/api/v1/sys-user", Action: "DELETE", Title: "删除用户"}}},
					{menu: adminmodels.SysMenu{MenuName: "SysAdminAccountsReset", Title: "重置管理员密码", MenuType: "F", Sort: 4, Permission: "admin:sysUser:resetPassword"},
						apis: []adminmodels.SysApi{{Path: "/api/v1/user/pwd/reset", Action: "PUT", Title: "重置用户密码"}}},
				},
			},
			{
				menu: adminmodels.SysMenu{
					MenuName: "NaSubAdminSubAccounts", Title: "子账户管理", MenuType: "C", Icon: "peoples",
					Path: "/nasub/admin/sub-accounts", Component: "/nasub/admin/sub-accounts/index", Sort: 5,
					Permission: "nasub:adminSubs:list",
				},
				apis: []adminmodels.SysApi{{Path: adminSubAccountsAPI, Action: "GET", Title: "查询子账户"}},
				actions: []standaloneAccountMenu{
					{menu: adminmodels.SysMenu{MenuName: "NaSubAdminSubAccountsAdd", Title: "新增子账户", MenuType: "F", Sort: 1, Permission: "nasub:adminSubs:add"},
						apis: []adminmodels.SysApi{
							{Path: adminSubAccountsAPI, Action: "POST", Title: "新增子账户"},
							{Path: "/api/v1/nasub/users", Action: "GET", Title: "查询所属供应商"},
						}},
					{menu: adminmodels.SysMenu{MenuName: "NaSubAdminSubAccountsEdit", Title: "编辑及启停子账户", MenuType: "F", Sort: 2, Permission: "nasub:adminSubs:edit"},
						apis: []adminmodels.SysApi{{Path: adminSubAccountsAPI + "/:id", Action: "PUT", Title: "编辑子账户"}}},
				},
			},
		}

		if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_name = ? AND parent_id = ?", "SysRoleManage", overview.MenuId).
			Update("sort", 4).Error; err != nil {
			return err
		}
		for _, page := range pages {
			if err := addStandaloneAccountMenu(tx, overview, admin.RoleId, page); err != nil {
				return err
			}
		}
		return tx.Create(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}

func addStandaloneAccountMenu(tx *gorm.DB, parent adminmodels.SysMenu, adminID int, item standaloneAccountMenu) error {
	menu := item.menu
	menu.ParentId, menu.Visible, menu.IsFrame = parent.MenuId, "0", "1"
	if err := tx.Create(&menu).Error; err != nil {
		return err
	}
	menu.Paths = fmt.Sprintf("%s/%d", parent.Paths, menu.MenuId)
	if err := tx.Model(&menu).Update("paths", menu.Paths).Error; err != nil {
		return err
	}
	var links []adminmodels.SysApi
	for _, spec := range item.apis {
		var row adminmodels.SysApi
		if err := tx.Where("path = ? AND action = ?", spec.Path, spec.Action).
			Attrs(adminmodels.SysApi{Path: spec.Path, Action: spec.Action, Title: spec.Title, Type: "BUS"}).
			FirstOrCreate(&row).Error; err != nil {
			return err
		}
		links = append(links, row)
	}
	if err := tx.Model(&menu).Association("SysApi").Append(&links); err != nil {
		return err
	}
	if err := localAccountMenuGrant(tx, adminID, menu.MenuId); err != nil {
		return err
	}
	for _, action := range item.actions {
		if err := addStandaloneAccountMenu(tx, menu, adminID, action); err != nil {
			return err
		}
	}
	return nil
}
