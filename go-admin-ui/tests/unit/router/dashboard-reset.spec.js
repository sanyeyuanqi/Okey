import { setActivePinia, createPinia } from 'pinia'

const getRoutes = vi.fn()

vi.mock('@/layout', () => ({ default: { name: 'LayoutStub', template: '<div />' }}))
vi.mock('@/api/admin/sys-role', () => ({ getRoutes: (...args) => getRoutes(...args) }))

const { default: router, resetRouter, constantRoutes } = await import('@/router')
const { usePermissionStore } = await import('@/stores/permission')

const backendMenu = (name, path, children = []) => ({
  menuName: name, path, component: 'Layout', title: name, visible: '0', children
})

describe('dashboard route reset between accounts', () => {
  beforeEach(() => {
    getRoutes.mockReset()
    setActivePinia(createPinia())
    resetRouter()
  })
  afterEach(() => resetRouter())

  it('restores the static hierarchy when the next account has no overview directory', async() => {
    const store = usePermissionStore()
    getRoutes.mockResolvedValueOnce({
      code: 200,
      data: [backendMenu('NaSubAdmin', '/nasub', [backendMenu('SysUserManage', '/admin/sys-user')])]
    })
    const overviewRoutes = await store.generateRoutes()
    resetRouter()
    overviewRoutes.forEach(route => router.addRoute(route))
    expect(router.resolve('/dashboard').matched.map(route => route.name)).toEqual(['NaSubAdmin', 'Dashboard'])

    getRoutes.mockResolvedValueOnce({ code: 200, data: [backendMenu('Admin', '/admin')] })
    const nextRoutes = await store.generateRoutes()
    resetRouter()
    nextRoutes.forEach(route => router.addRoute(route))

    const resolved = router.resolve('/dashboard')
    expect(resolved.matched.map(route => route.name)).toEqual([undefined, 'Dashboard'])
    expect(resolved.meta.affix).toBe(true)
    expect(router.getRoutes().filter(route => route.name === 'Dashboard')).toHaveLength(1)
    expect(router.hasRoute('NaSubAdmin')).toBe(false)
    expect(router.resolve('/').matched[0].redirect).toBe('/dashboard')
    const staticDashboard = constantRoutes.find(route => route.path === '/').children[0]
    expect(staticDashboard.path).toBe('dashboard')
    expect(staticDashboard.meta.affix).toBe(true)
  })
})
