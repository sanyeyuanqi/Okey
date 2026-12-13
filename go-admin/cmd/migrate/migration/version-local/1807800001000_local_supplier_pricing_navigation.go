package version_local

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("local-navigation").SetVersion(migration.GetFilename(fileName), applyLocalSupplierPricingNavigation)
}

func applyLocalSupplierPricingNavigation(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var applied int64
		if err := tx.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, appCode).Count(&applied).Error; err != nil || applied > 0 {
			return err
		}
		var admin adminmodels.SysRole
		if err := tx.Where("role_key = ?", "admin").First(&admin).Error; err != nil {
			return err
		}
		if err := moveLocalNavigationMenu(tx, 9516, 9500, 2); err != nil {
			return err
		}
		if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_id = ?", 3).Update("visible", "1").Error; err != nil {
			return err
		}
		var suppliers, billing adminmodels.SysMenu
		if err := tx.First(&suppliers, 9516).Error; err != nil {
			return err
		}
		if err := tx.Model(&suppliers).Updates(map[string]any{"title": "供应商管理", "visible": "0"}).Error; err != nil {
			return err
		}
		if err := tx.Where("menu_name = ?", "NaSubAdminBillingDir").First(&billing).Error; err != nil {
			return err
		}
		groupsPath, quotesPath := "/api/v1/nasub/supplier-groups", "/api/v1/nasub/model-quotes"
		groupRead := adminmodels.SysApi{Path: groupsPath, Action: "GET", Title: "供应商归属组列表"}
		var groupListAPI adminmodels.SysApi
		if err := tx.Where("path = ? AND action = ?", groupsPath, "GET").
			Attrs(adminmodels.SysApi{Path: groupsPath, Action: "GET", Title: groupRead.Title, Type: "BUS"}).
			FirstOrCreate(&groupListAPI).Error; err != nil {
			return err
		}
		if err := tx.Model(&suppliers).Association("SysApi").Append(&groupListAPI); err != nil {
			return err
		}
		groupEdit := standaloneAccountMenu{
			menu: adminmodels.SysMenu{MenuName: "NaSubSupplierGroupsEdit", Title: "管理供应商归属组", MenuType: "F", Sort: 20, Permission: "nasub:supplierGroups:edit"},
			apis: []adminmodels.SysApi{
				{Path: groupsPath, Action: "POST", Title: "新增供应商归属组"},
				{Path: groupsPath + "/:id", Action: "PUT", Title: "修改供应商归属组"},
				{Path: groupsPath + "/members/:userId", Action: "PUT", Title: "设置供应商归属组"},
			},
		}
		if err := addStandaloneAccountMenu(tx, suppliers, admin.RoleId, groupEdit); err != nil {
			return err
		}
		quotes := standaloneAccountMenu{
			menu: adminmodels.SysMenu{
				MenuName: "NaSubModelQuotes", Title: "模型折扣", MenuType: "C", Icon: "rate",
				Path: "/nasub/model-quotes", Component: "/nasub/model-quotes/index", Sort: 4,
				Permission: "nasub:modelQuotes:list",
			},
			apis: []adminmodels.SysApi{
				groupRead,
				{Path: quotesPath, Action: "GET", Title: "查询模型报价"},
				{Path: quotesPath + "/history", Action: "GET", Title: "查询报价历史"},
				{Path: quotesPath + "/options", Action: "GET", Title: "查询报价模型选项"},
			},
			actions: []standaloneAccountMenu{{
				menu: adminmodels.SysMenu{MenuName: "NaSubModelQuotesEdit", Title: "调整模型报价", MenuType: "F", Sort: 1, Permission: "nasub:modelQuotes:edit"},
				apis: []adminmodels.SysApi{
					{Path: quotesPath, Action: "POST", Title: "新增模型报价"},
					{Path: quotesPath + "/:id/end-date", Action: "PUT", Title: "修改报价结束日"},
				},
			}},
		}
		if err := addStandaloneAccountMenu(tx, billing, admin.RoleId, quotes); err != nil {
			return err
		}
		return tx.Create(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
