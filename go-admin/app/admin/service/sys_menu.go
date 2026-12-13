package service

import (
	"fmt"
	"slices"
	"sort"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"github.com/pkg/errors"
	"gorm.io/gorm"

	"go-admin/app/admin/models"
	"go-admin/app/admin/service/dto"
	cModels "go-admin/common/models"
)

type SysMenu struct {
	service.Service
}

// SetLabel 修改角色中 设置菜单基础数据
func (e *SysMenu) SetLabel(customRole bool) (m []dto.MenuLabel, err error) {
	var list []models.SysMenu
	if customRole {
		if err := e.Orm.Preload("SysApi").Find(&list).Error; err != nil {
			return nil, err
		}
		list = slices.DeleteFunc(list, func(menu models.SysMenu) bool {
			return !CanGrantMenuToCustomRole(menu)
		})
	} else if err := e.Orm.Find(&list).Error; err != nil {
		return nil, err
	}

	m = make([]dto.MenuLabel, 0)
	for i := 0; i < len(list); i++ {
		if list[i].ParentId != 0 {
			continue
		}
		m = append(m, menuLabelCall(list, &list[i]))
	}
	return
}

// menuLabelCall keeps the same display and permission metadata at every level.
func menuLabelCall(list []models.SysMenu, menu *models.SysMenu) dto.MenuLabel {
	node := dto.MenuLabel{
		Id: menu.MenuId, Label: menu.Title, MenuType: menu.MenuType,
		MenuName: menu.MenuName, Visible: menu.Visible, Sort: menu.Sort,
	}
	if menu.MenuType != cModels.Button {
		for i := range list {
			if list[i].ParentId == menu.MenuId {
				node.Children = append(node.Children, menuLabelCall(list, &list[i]))
			}
		}
	}
	return node
}

// menuCall 构建菜单树
func menuCall(menuList *[]models.SysMenu, menu models.SysMenu) models.SysMenu {
	list := *menuList

	min := make([]models.SysMenu, 0)
	for j := 0; j < len(list); j++ {

		if menu.MenuId != list[j].ParentId {
			continue
		}
		mi := models.SysMenu{}
		mi.MenuId = list[j].MenuId
		mi.MenuName = list[j].MenuName
		mi.Title = list[j].Title
		mi.Icon = list[j].Icon
		mi.Path = list[j].Path
		mi.MenuType = list[j].MenuType
		mi.Action = list[j].Action
		mi.Permission = list[j].Permission
		mi.ParentId = list[j].ParentId
		mi.NoCache = list[j].NoCache
		mi.Breadcrumb = list[j].Breadcrumb
		mi.Component = list[j].Component
		mi.Sort = list[j].Sort
		mi.Visible = list[j].Visible
		mi.CreatedAt = list[j].CreatedAt
		mi.SysApi = list[j].SysApi
		mi.Children = []models.SysMenu{}

		if mi.MenuType != cModels.Button {
			ms := menuCall(menuList, mi)
			min = append(min, ms)
		} else {
			min = append(min, mi)
		}
	}
	menu.Children = min
	return menu
}

func menuDistinct(menuList []models.SysMenu) (result []models.SysMenu) {
	distinctMap := make(map[int]struct{}, len(menuList))
	for _, menu := range menuList {
		if _, ok := distinctMap[menu.MenuId]; !ok {
			distinctMap[menu.MenuId] = struct{}{}
			result = append(result, menu)
		}
	}
	return result
}

func recursiveSetMenu(orm *gorm.DB, mIds []int, menus *[]models.SysMenu) error {
	if len(mIds) == 0 || menus == nil {
		return nil
	}
	var subMenus []models.SysMenu
	err := orm.Where(fmt.Sprintf(" menu_type in ('%s', '%s', '%s') and menu_id in ?",
		cModels.Directory, cModels.Menu, cModels.Button), mIds).Order("sort").Find(&subMenus).Error
	if err != nil {
		return err
	}

	subIds := make([]int, 0)
	for _, menu := range subMenus {
		if menu.ParentId != 0 {
			subIds = append(subIds, menu.ParentId)
		}
		if menu.MenuType != cModels.Button {
			*menus = append(*menus, menu)
		}
	}
	return recursiveSetMenu(orm, subIds, menus)
}

// SetMenuRole 获取左侧菜单树使用
func (e *SysMenu) SetMenuRole(roleName string) (m []models.SysMenu, err error) {
	menus, err := e.getByRoleName(roleName)
	m = make([]models.SysMenu, 0)
	for i := 0; i < len(menus); i++ {
		if menus[i].ParentId != 0 {
			continue
		}
		menusInfo := menuCall(&menus, menus[i])
		m = append(m, menusInfo)
	}
	return
}

func (e *SysMenu) getByRoleName(roleName string) ([]models.SysMenu, error) {
	var role models.SysRole
	var err error
	data := make([]models.SysMenu, 0)

	// admin 不再有「全量菜单」旁路：左侧菜单一律由 sys_role_menu 配置决定
	// （初始授权见 1800700000000 迁移——系统管理 + 供货管理，不含供应商
	// 工作台）。增减 admin 的菜单在「角色管理」里配，与普通角色同源。
	role.RoleKey = roleName
	err = e.Orm.Model(&role).Where("role_key = ? ", roleName).Preload("SysMenu").First(&role).Error
	if err != nil {
		return nil, errors.WithStack(err)
	}

	// The soft-delete condition is GORM's to add: it appends one for the
	// model's DeletedAt field on every query. Writing it by hand duplicates
	// that and hard-codes what "deleted" looks like — a column that stops
	// being nullable turns this clause into one that matches nothing.
	if role.SysMenu != nil {
		mIds := make([]int, 0)
		for _, menu := range *role.SysMenu {
			mIds = append(mIds, menu.MenuId)
		}
		if err := recursiveSetMenu(e.Orm, mIds, &data); err != nil {
			return nil, err
		}

		data = menuDistinct(data)
	}

	sort.Sort(models.SysMenuSlice(data))
	return data, err
}
