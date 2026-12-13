package version_local

import (
	"errors"
	"fmt"
	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
)

// Direct Casbin seeds historically had no menu association. Materialize the
// live routes so saving a role can rebuild its authority from the checked
// menus, and unchecking a menu really revokes its routes. Page nodes hold
// reads; action nodes hold writes. Only exact registered method/path pairs
// are linked; no wildcard route or guessed API id is introduced.
func bindLocalAccountMenuAPIs(tx *gorm.DB) error {
	type binding struct {
		menus        []int
		method, path string
	}
	bindings := []binding{
		{[]int{9500, 9600}, "GET", "/nasub/board"},
		{[]int{9510, 9534, 9536, 9601}, "GET", "/nasub/supplies"},
		{[]int{9510, 9536, 9601}, "GET", "/nasub/channels"},
		{[]int{9536}, "GET", "/nasub/channels/lost-sync"},
		{[]int{9510, 9534, 9536, 9601, 9610}, "GET", "/nasub/channel-types"},
		{[]int{9510, 9534, 9536, 9601, 9610}, "GET", "/nasub/pool-names"},
		{[]int{9511, 9535, 9608, 9611}, "POST", "/nasub/channels"},
		{[]int{9700, 9608}, "POST", "/nasub/channels/:id/status"},
		{[]int{9700, 9608}, "POST", "/nasub/supplies/:id/status"},
		{[]int{9700, 9608}, "POST", "/nasub/channels/:id/test"},
		{[]int{9700, 9608}, "POST", "/nasub/channels/:id/test-direct"},
		{[]int{9511, 9608}, "PUT", "/nasub/channels/:id/key"},
		{[]int{9511}, "POST", "/nasub/channels/:id/placements/:pool_id/retry"},
		{[]int{9536}, "GET", "/nasub/channels/resync"},
		{[]int{9536}, "POST", "/nasub/channels/resync"},
		{[]int{9536}, "POST", "/nasub/channels/:id/adopt-remote"},
		{[]int{9536}, "POST", "/nasub/channels/:id/reassert"},
		{[]int{9516}, "GET", "/nasub/users"},
		{[]int{9517}, "POST", "/nasub/users"},
		{[]int{9517}, "POST", "/nasub/users/:id/supplier"},
		{[]int{9517}, "DELETE", "/nasub/users/:id/supplier"},
		{[]int{9519}, "PUT", "/nasub/users/:id"},
		{[]int{9516}, "GET", "/nasub/users/:id/settlements"},
		{[]int{9516}, "GET", "/nasub/users/:id/settle-items"},
		{[]int{9516, 9520}, "GET", "/nasub/users/:id/settle-items/:billId/channels"},
		{[]int{9516}, "GET", "/nasub/users/:id/statement"},
		{[]int{9518}, "POST", "/nasub/users/:id/settlements"},
		{[]int{9516}, "GET", "/nasub/users/:id/rates"},
		{[]int{9542}, "PUT", "/nasub/users/:id/rates"},
		{[]int{9542}, "DELETE", "/nasub/users/:id/rates/:groupId"},
		{[]int{9520, 9609}, "GET", "/nasub/settlements/all"},
		{[]int{9541}, "GET", "/nasub/request-logs"},
		{[]int{9615}, "GET", "/nasub/portal/request-logs"},
		{[]int{9620}, "GET", "/nasub/portal/subs"},
		{[]int{9621}, "POST", "/nasub/portal/subs"},
		{[]int{9621}, "PUT", "/nasub/portal/subs/:id"},
		{[]int{9613}, "GET", "/nasub/portal/rate-applies"},
		{[]int{9613}, "GET", "/nasub/portal/rate-applies/groups"},
		{[]int{9614}, "POST", "/nasub/portal/rate-applies"},
		{[]int{9532}, "GET", "/nasub/rate-applies"},
		{[]int{9533}, "POST", "/nasub/rate-applies/:id/review"},
		{[]int{9528}, "GET", "/nasub/type-models"},
		{[]int{9529}, "PUT", "/nasub/type-models/:channel_type"},
		{[]int{9538, 9534}, "GET", "/nasub/channel-groups"},
		{[]int{9539}, "POST", "/nasub/channel-groups"},
		{[]int{9539}, "PUT", "/nasub/channel-groups/:id"},
		{[]int{9539}, "PUT", "/nasub/channel-groups/:id/status"},
		{[]int{9539}, "DELETE", "/nasub/channel-groups/:id"},
		{[]int{9522, 9534, 9538}, "GET", "/nasub/templates"},
		{[]int{9522}, "GET", "/nasub/templates/:id"},
		{[]int{9523}, "POST", "/nasub/templates"},
		{[]int{9524}, "PUT", "/nasub/templates/:id"},
		{[]int{9524}, "PUT", "/nasub/templates/:id/status"},
		{[]int{9501}, "GET", "/nasub/pools"},
		{[]int{9501}, "GET", "/nasub/pools/:id"},
		{[]int{9501, 9522}, "GET", "/nasub/pools/:id/groups"},
		{[]int{9502}, "POST", "/nasub/pools"},
		{[]int{9503}, "PUT", "/nasub/pools/:id"},
		{[]int{9505}, "POST", "/nasub/pools/test"},
		{[]int{9540}, "GET", "/nasub/proxy-pool"},
		{[]int{9540}, "POST", "/nasub/proxy-pool"},
		{[]int{9540}, "DELETE", "/nasub/proxy-pool/:id"},
		{[]int{9531}, "GET", "/nasub/auditlogs"},
	}
	for _, b := range bindings {
		var apis []adminmodels.SysApi
		if err := tx.Where("path = ? AND action = ?", "/api/v1"+b.path, b.method).Find(&apis).Error; err != nil {
			return err
		}
		for _, menuID := range b.menus {
			var menu adminmodels.SysMenu
			err := tx.First(&menu, "menu_id = ?", menuID).Error
			if err == gorm.ErrRecordNotFound {
				continue
			}
			if err != nil {
				return err
			}
			if len(apis) > 0 {
				if err := tx.Model(&menu).Association("SysApi").Append(&apis); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func createLocalChannelOperateMenu(tx *gorm.DB) error {
	var parent adminmodels.SysMenu
	if err := tx.First(&parent, "menu_id = 9510").Error; err != nil {
		return err
	}
	var existing adminmodels.SysMenu
	err := tx.First(&existing, "menu_id = 9700").Error
	if err == nil {
		if existing.MenuName != "LocalChannelOperate" {
			return fmt.Errorf("menu id 9700 is already in use")
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	menu := adminmodels.SysMenu{MenuId: 9700, MenuName: "LocalChannelOperate", Title: "渠道操作（启停/测试）", MenuType: "F",
		ParentId: 9510, Paths: parent.Paths + "/9700", Permission: "nasub:channels:operate", Sort: 2, Visible: "0", IsFrame: "1"}
	return tx.Create(&menu).Error
}
