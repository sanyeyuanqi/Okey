package version

import (
	"runtime"
	"sort"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("nasub-operations-navigation").SetVersion(migration.GetFilename(fileName), orderNasubOperationsMenus)
}

func orderNasubOperationsMenus(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var menus []adminmodels.SysMenu
		if err := tx.Select("menu_id", "menu_name", "sort").
			Where("parent_id = ? AND menu_type IN ?", nasubAdminOpsDir, []string{"M", "C"}).
			Order("sort, menu_id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&menus).Error; err != nil {
			return err
		}
		// The sidebar inserts Site Operations at its first visible child tab.
		// Position both tabs first so roles with just one tab get the same order.
		priority := map[string]int{
			"NaSubPools":         4,
			"NaSubChannelGroups": 3,
			"NaSubTypeModels":    2,
			"NaSubModelQuotes":   1,
		}
		sort.SliceStable(menus, func(i, j int) bool {
			return priority[menus[i].MenuName] > priority[menus[j].MenuName]
		})
		for i, menu := range menus {
			position := i + 1
			if menu.Sort != position {
				if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_id = ?", menu.MenuId).
					UpdateColumn("sort", position).Error; err != nil {
					return err
				}
			}
		}
		return tx.Where("version = ? AND app_code = ?", version, appCode).
			FirstOrCreate(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}
