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
	migration.Migrate.ForApp("local-navigation").SetVersion(migration.GetFilename(fileName), bindLocalAdministratorList)
}

func bindLocalAdministratorList(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var applied int64
		if err := tx.Model(&common.Migration{}).Where("version = ? AND app_code = ?", version, appCode).Count(&applied).Error; err != nil || applied > 0 {
			return err
		}
		var page adminmodels.SysMenu
		if err := tx.Preload("SysApi").Where("menu_name = ?", "SysAdminAccounts").First(&page).Error; err != nil {
			return err
		}
		var api adminmodels.SysApi
		if err := tx.Where("path = ? AND action = ?", "/api/v1/sys-user/administrators", "GET").
			Attrs(adminmodels.SysApi{Path: "/api/v1/sys-user/administrators", Action: "GET", Title: "管理员列表", Type: "BUS"}).
			FirstOrCreate(&api).Error; err != nil {
			return err
		}
		bindings := make([]adminmodels.SysApi, 0, len(page.SysApi)+1)
		for _, existing := range page.SysApi {
			if existing.Action == "GET" && (existing.Path == "/api/v1/sys-user" || existing.Path == api.Path) {
				continue
			}
			bindings = append(bindings, existing)
		}
		bindings = append(bindings, api)
		if err := tx.Model(&page).Association("SysApi").Replace(&bindings); err != nil {
			return err
		}
		return tx.Create(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
