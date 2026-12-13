package version

import (
	"runtime"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	// 新库按版本字符串排序。local-navigation 还需先将旧页面移入系统管理。
	_, file, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-retire-anomalies").SetVersion(migration.GetFilename(file), retireChannelAnomaliesPage)
}

// 仅撤下同步异常查询页。同步任务继续读写 nasub_channel_anomaly。
func retireChannelAnomaliesPage(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		// 识别页面本身，避免误删复用了原菜单 ID 的本地页面。兼容已软删除
		// 的菜单仍有关联权限，以及页面仍在旧的配置与运维目录下的情况。
		pages := tx.Unscoped().Model(&adminmodels.SysMenu{}).Select("menu_id").
			Where("menu_type = 'C' AND (menu_name = ? OR path = ? OR component = ?)",
				"NaSubAdminAnomalies", "/nasub/admin/anomalies", "/nasub/admin/anomalies/index")
		var ids []int
		if err := tx.Unscoped().Model(&adminmodels.SysMenu{}).
			Where("menu_id IN (?) OR (menu_type = 'F' AND parent_id IN (?))", pages, pages).
			Pluck("menu_id", &ids).Error; err != nil {
			return err
		}
		if err := removeUploadMenuEntries(tx, ids); err != nil {
			return err
		}

		const path = "/api/v1/nasub/channel-anomalies"
		if err := tx.Exec("DELETE FROM sys_menu_api_rule WHERE sys_api_id IN (SELECT id FROM sys_api WHERE path = ? AND action = 'GET')", path).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM casbin_rule WHERE ptype = 'p' AND v1 = ? AND v2 = 'GET'", path).Error; err != nil {
			return err
		}
		if err := tx.Where("path = ? AND action = 'GET'", path).Delete(&adminmodels.SysApi{}).Error; err != nil {
			return err
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
