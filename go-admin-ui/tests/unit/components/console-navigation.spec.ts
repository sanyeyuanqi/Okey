import { describe, it, expect, vi } from 'vitest'
import { createRouter, createMemoryHistory } from 'vue-router'
import Breadcrumb from '@/components/Breadcrumb/index.vue'
import TopNav from '@/components/TopNav/index.vue'
import TagsView from '@/layout/components/TagsView/index.vue'

const overview = { path: '/nasub', name: 'NaSubAdmin', meta: { title: 'Overview and Accounts' }}
const dashboard = { path: '/dashboard', name: 'Dashboard', meta: { title: 'Console', titleKey: 'route.dashboard' }}

describe('console navigation', () => {
  it('shows the overview and console breadcrumb once', () => {
    const context = {
      $route: { matched: [overview, dashboard] },
      levelList: []
    }

    Breadcrumb.methods!.getBreadcrumb.call(context)

    expect(context.levelList).toEqual([overview, dashboard])
  })

  it('shows the overview group and role permissions in the breadcrumb', () => {
    const layout = { path: '/', meta: {}}
    const hidden = { path: '/nasub/internal', meta: { title: 'Internal', breadcrumb: false }}
    const rolePermissions = { path: '/admin/sys-role', name: 'SysRoleManage', meta: { title: 'Role permissions' }}
    const context = {
      $route: { matched: [layout, overview, hidden, rolePermissions] },
      levelList: []
    }

    Breadcrumb.methods!.getBreadcrumb.call(context)

    expect(context.levelList).toEqual([overview, rolePermissions])
  })

  it('selects the overview top navigation group for the absolute dashboard URL', () => {
    const activeRoutes = vi.fn()
    const context = {
      routers: [{ path: '/admin', name: 'Admin' }, overview],
      $route: { path: '/dashboard', matched: [overview, dashboard] },
      activeRoutes
    }

    expect(TopNav.computed!.activeMenu.call(context)).toBe('/nasub')
    expect(activeRoutes).toHaveBeenCalledWith('/nasub')
  })

  it('uses the role-specific base when restoring the top navigation children', () => {
    const context = {
      routers: [{ ...overview, children: [dashboard] }],
      baseRoutes: [{ path: '/login', hidden: true }]
    }

    const children = TopNav.computed!.childrenMenus.call(context)

    expect(children.map(route => route.path)).toEqual(['/login', '/dashboard'])
  })

  it('refreshes stored tab metadata from its current named route after a menu rename', () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{
        path: '/nasub/admin/upload', name: 'NaSubAdminUpload',
        component: { template: '<div />' }, meta: { title: 'Upload Keys' }
      }]
    })
    const oldView = {
      path: '/nasub/admin/upload', fullPath: '/nasub/admin/upload?type=1',
      name: 'NaSubAdminUpload', query: { type: '1' },
      meta: { title: 'Old Upload Title' }, title: 'Old Upload Title'
    }

    const restored = TagsView.methods!.restoreView.call({ $router: router }, oldView)

    expect(restored.meta.title).toBe('Upload Keys')
    expect(restored.title).toBe('Upload Keys')
    expect(restored.fullPath).toBe(oldView.fullPath)
    expect(restored.query).toEqual(oldView.query)
    expect(oldView.meta.title).toBe('Old Upload Title')
    const unrelated = { ...oldView, name: 'OldPageName' }
    expect(TagsView.methods!.restoreView.call({ $router: router }, unrelated)).toBe(unrelated)
  })
})
