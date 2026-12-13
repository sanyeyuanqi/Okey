package version_local

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/cmd/migrate/migration"
	common "go-admin/common/models"
)

func init() {
	_, fileName, _, _ := runtime.Caller(0)
	migration.Migrate.ForApp("local-navigation").SetVersion(migration.GetFilename(fileName), applyLocalNavigation)
}

func applyLocalNavigation(db *gorm.DB, version, appCode string) error {
	return db.Transaction(func(tx *gorm.DB) error {
		var recorded int64
		if err := tx.Model(&common.Migration{}).Where("version = ?", version).Count(&recorded).Error; err != nil {
			return err
		}
		if recorded > 0 {
			return nil
		}
		for _, item := range []struct{ id, parent, sort int }{
			{3, 9500, 2}, {52, 9500, 3},
			{9531, 2, 40}, {9543, 2, 50},
		} {
			if err := moveLocalNavigationMenu(tx, item.id, item.parent, item.sort); err != nil {
				return err
			}
		}
		for _, item := range []struct {
			id    int
			title string
		}{{9534, "上传密钥"}, {9541, "消费日志"}, {9615, "消费日志"}} {
			var menu adminmodels.SysMenu
			if err := tx.First(&menu, item.id).Error; err != nil {
				return err
			}
			if err := tx.Model(&menu).Update("title", item.title).Error; err != nil {
				return err
			}
		}
		// All application groups occupy 111–117; keep system management last.
		if err := tx.Model(&adminmodels.SysMenu{}).Where("menu_id = ? AND parent_id = ?", 2, 0).Update("sort", 118).Error; err != nil {
			return err
		}
		return tx.Create(&common.Migration{Version: version, AppCode: appCode}).Error
	})
}

func moveLocalNavigationMenu(tx *gorm.DB, id, parentID, sort int) error {
	var menu, parent adminmodels.SysMenu
	if err := tx.First(&menu, id).Error; err != nil {
		return err
	}
	if err := tx.First(&parent, parentID).Error; err != nil {
		return err
	}
	oldPath := menu.Paths
	if oldPath == "" || parent.Paths == "" {
		return fmt.Errorf("menu %d or parent %d has no ancestor path", id, parentID)
	}
	var descendants []adminmodels.SysMenu
	if err := tx.Where("paths LIKE ?", oldPath+"/%").Find(&descendants).Error; err != nil {
		return err
	}
	newPath := parent.Paths + "/" + strconv.Itoa(id)
	if err := tx.Model(&menu).Updates(map[string]interface{}{
		"parent_id": parentID, "paths": newPath, "sort": sort,
	}).Error; err != nil {
		return err
	}
	for _, child := range descendants {
		if err := tx.Model(&child).Update("paths", newPath+strings.TrimPrefix(child.Paths, oldPath)).Error; err != nil {
			return err
		}
	}
	return nil
}
