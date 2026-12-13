import type { RoleMenuNode } from '@/api/admin/sys-role'
import type { SysRole } from '@/types/admin'
import { i18n } from '@/lang'
import { translateMenuTitle } from '@/lang/backend'
import { isRetiredManagementPage } from '@/utils/route'

export interface PermissionPage {
  id: number
  title: string
  actionIds: number[]
}

export interface PageGroup {
  id: number
  title: string
  pages: PermissionPage[]
}

const portalRoots = new Set([9600, 9630, 9631])
const rootOrder = [9500, 9631, 9545, 9600, 9546, 9630, 9547, 2]
const order = (node: RoleMenuNode) => {
  const index = rootOrder.indexOf(node.id)
  return index < 0 ? rootOrder.length : index
}
const bySort = (a: RoleMenuNode, b: RoleMenuNode) => (a.sort ?? 0) - (b.sort ?? 0)
const isPortal = (key?: string) => key === 'nasub_portal' || key === 'nasub_portal_sub'
const isVisible = (node: RoleMenuNode) => node.visible == null || node.visible === '0'
const title = (node: RoleMenuNode) => node.menuName === 'NaSubPortalUpload' || node.id === 9610
  ? i18n.global.t('nasub.upload.title')
  : translateMenuTitle(node.menuName, node.label)

// Dashboard is a static route. Its existing grant lives on the admin or
// supplier root, independently of the pages nested under that directory.
export function permissionGroups(menus: RoleMenuNode[], roleKey?: string): PageGroup[] {
  const portal = isPortal(roleKey)
  const roots = menus.filter(root => portalRoots.has(root.id) === portal &&
    !(roleKey === 'nasub_portal_sub' && root.id === 9631))
    .sort((a, b) => order(a) - order(b) || bySort(a, b))
  const groups: PageGroup[] = []
  const other: PageGroup = { id: 0, title: i18n.global.t('admin.sysRole.otherPages'), pages: [] }
  function visit(nodes: RoleMenuNode[], parent: PageGroup) {
    for (const node of nodes) {
      if (!isVisible(node) || node.menuType === 'F' || isRetiredManagementPage(node.menuName)) continue
      const children = [...(node.children ?? [])].sort(bySort)
      if (node.menuType === 'M' || (!node.menuType && children.length)) {
        const group = { id: node.id, title: title(node), pages: [] }
        groups.push(group)
        visit(children, group)
      } else {
        parent.pages.push({
          id: node.id, title: title(node),
          actionIds: children.filter(child => child.menuType === 'F').map(child => child.id)
        })
        visit(children, parent)
      }
    }
  }
  visit(roots, other)
  if (other.pages.length) groups.push(other)
  const board = roots.find(root => root.id === (portal ? 9600 : 9500) && root.menuType === 'M')
  if (board) {
    let overview = groups.find(group => group.id === (portal ? 9631 : 9500))
    if (!overview) {
      overview = { id: -1, title: i18n.global.t('admin.sysRole.overview'), pages: [] }
      groups.unshift(overview)
    }
    overview.pages.unshift({ id: board.id, title: i18n.global.t('route.dashboard'), actionIds: [] })
  }
  return groups.filter(group => group.pages.length > 0)
}

// Legacy button-only grants also generate the parent page in the sidebar.
export function grantedPages(groups: PageGroup[], role: SysRole): number[] {
  const granted = new Set(role.menuIds)
  return groups.flatMap(group => group.pages)
    .filter(page => role.roleKey === 'admin' || granted.has(page.id) || page.actionIds.some(id => granted.has(id)))
    .map(page => page.id)
}

export function pageCount(role: SysRole) {
  if (!role.sysMenu) return undefined
  const boardId = isPortal(role.roleKey) ? 9600 : 9500
  const pages = new Set<number>()
  const hidden = new Set(role.sysMenu.filter(menu => menu.visible === '1' || isRetiredManagementPage(menu.menuName))
    .map(menu => menu.menuId))
  for (const menu of role.sysMenu) {
    if (menu.menuType === 'C' && !hidden.has(menu.menuId)) pages.add(menu.menuId ?? 0)
    if (menu.menuType === 'M' && menu.menuId === boardId) pages.add(boardId)
    if (menu.menuType === 'F' && menu.parentId && !hidden.has(menu.parentId)) pages.add(menu.parentId)
  }
  return pages.size
}
