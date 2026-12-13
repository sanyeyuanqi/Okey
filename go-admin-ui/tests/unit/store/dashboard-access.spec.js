import { createPinia, setActivePinia } from 'pinia'
import { mount } from '@vue/test-utils'

const getRoutes = vi.fn()
const getInfo = vi.fn()
vi.mock('@/api/admin/sys-role', () => ({ getRoutes: () => getRoutes() }))
vi.mock('@/api/user', () => ({ getInfo: () => getInfo() }))
vi.mock('@/utils/auth', () => ({ getToken: () => 'session', removeToken: vi.fn() }))
vi.mock('@/layout', () => ({ default: { name: 'LayoutStub', template: '<div />' }}))
vi.mock('@/views/admin/sys-role/index.vue', () => ({ default: { name: 'RolePage', template: '<div />' }}))
vi.mock('@/views/dashboard/index.vue', () => ({ default: { name: 'Dashboard', template: '<div />' }}))
vi.mock('nprogress', () => ({ default: { configure: vi.fn(), start: vi.fn(), done: vi.fn() }}))

const { default: router, resetRouter } = await import('@/router')
const { usePermissionStore } = await import('@/stores/permission')
const { useUserStore } = await import('@/stores/user')
const { useTagsViewStore } = await import('@/stores/tagsView')
await import('@/permission.js')

const page = { path: 'roles', menuName: 'SysRoleManage', component: '/admin/sys-role/index', visible: '0', title: 'Roles' }
const overview = { path: '/nasub', menuName: 'NaSubAdmin', component: 'Layout', visible: '0', title: 'Overview' }
const profile = { roles: ['ops'], name: 'Ops', permissions: [] }

describe('Dashboard page access in the sign-in guard', () => {
  beforeEach(() => {
    vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
    setActivePinia(createPinia())
    resetRouter()
    getInfo.mockReset().mockResolvedValue({ data: { ...profile, dashboardAccess: false }})
    getRoutes.mockReset()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    sessionStorage.clear()
    resetRouter()
  })

  it('skips hidden, empty and external entries and restores the dashboard for a legacy profile', async() => {
    const dashboard = { name: 'Dashboard', path: '/dashboard', meta: { affix: true }}
    const keep = { name: 'SysRoleManage', path: '/nasub/roles' }
    useTagsViewStore().addView(dashboard)
    sessionStorage.setItem('tabViews', JSON.stringify([dashboard, keep]))
    getRoutes.mockResolvedValue({ code: 200, data: [{ ...overview, children: [
      { ...page, menuName: 'Hidden', path: '/hidden', visible: '1' },
      { ...overview, menuName: 'Empty', path: '/empty' },
      { ...page, menuName: 'External', path: 'https://example.com' },
      page
    ] }] })
    await router.push('/dashboard')
    expect(router.currentRoute.value.path).toBe('/nasub/roles')
    expect(router.hasRoute('Dashboard')).toBe(false)
    expect(useTagsViewStore().visitedViews).toEqual([])
    expect(useTagsViewStore().cachedViews).toEqual([])
    expect(JSON.parse(sessionStorage.getItem('tabViews'))).toEqual([keep])
    const permission = usePermissionStore()
    for (const tree of [permission.sidebarRouters, permission.defaultRoutes, permission.topbarRouters, permission.routes]) {
      expect(tree.some(route => route.path === '/')).toBe(false)
      expect(tree.find(route => route.name === 'NaSubAdmin').children.some(route => route.name === 'Dashboard')).toBe(false)
    }
    await router.push('/')
    expect(router.currentRoute.value.name).toBe('SysRoleManage')
    expect(getInfo).toHaveBeenCalledTimes(1)

    useUserStore().resetToken()
    resetRouter()
    getInfo.mockResolvedValue({ data: profile })
    await router.push('/dashboard')
    expect(router.currentRoute.value.name).toBe('Dashboard')
    expect(router.currentRoute.value.meta.affix).toBe(true)
  })

  it('shows an empty state without the dashboard when no page is available', async() => {
    getRoutes.mockResolvedValue({ code: 200, data: [overview] })
    await router.push('/')
    expect(router.hasRoute('Dashboard')).toBe(false)
    expect(router.currentRoute.value.name).toBe('NoPageAccess')
    const empty = router.currentRoute.value.matched.at(-1).components.default
    const view = mount(empty)
    expect(view.text()).toContain('当前账号没有可访问的页面')
    view.unmount()
    await router.push('/unknown-page')
    expect(router.currentRoute.value.name).toBe('NoPageAccess')
    expect(getInfo).toHaveBeenCalledTimes(1)
  })
})
