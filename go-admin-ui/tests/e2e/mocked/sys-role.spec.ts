import { test, expect, type Page } from '@playwright/test'
import { authenticate, installApiMocks, roleRows, userInfo } from './fixtures'
import { captureBodies, json, mockCrud } from './support/crud'

const role = (page: Page, name: string) => page.locator('.role-card').filter({ has: page.getByText(name, { exact: true }) })
const panel = (page: Page) => page.locator('.permission-panel')
const option = (page: Page, id: number) => panel(page).locator(`[data-page-id="${id}"]`)
const pageEntry = (id: number, label: string, menuName: string, path: string, icon: string) => ({
  id, label, menuName, path, icon, title: label, component: `${path}/index`, menuType: 'C', visible: '0'
})
const group = (id: number, label: string, menuName: string, path: string, children: ReturnType<typeof pageEntry>[]) => ({
  id, label, menuName, path, title: label, component: 'Layout', menuType: 'M', visible: '0', children
})
const adminMenus = [
  group(9500, '总览与账户', 'NaSubAdmin', '/nasub', [
    { ...pageEntry(3, '账户管理', 'SysUserManage', '/admin/sys-user', 'user'), visible: '1' },
    pageEntry(9516, '供应商管理', 'NaSubUsers', '/nasub/users', 'supplier-store'),
    pageEntry(9701, '管理员', 'SysAdminAccounts', '/admin/admin-accounts', 'user'),
    pageEntry(52, '角色权限', 'SysRoleManage', '/admin/sys-role', 'role-shield'),
    pageEntry(9706, '子账户管理', 'NaSubAdminSubAccounts', '/nasub/admin/sub-accounts', 'account-branches')
  ]),
  group(9545, '渠道管理', 'NaSubAdminChannelDir', '/nasub-channels', [
    pageEntry(9534, '上传密钥', 'NaSubAdminUpload', '/nasub/admin/upload', 'upload'),
    pageEntry(9510, '渠道管理', 'NaSubAdminChannels', '/nasub/admin/channels', 'channel-routes'),
    pageEntry(9713, '密钥管理', 'NaSubAdminKeys', '/nasub/admin/keys', 'lock')
  ]),
  group(9547, '配置与运维', 'NaSubAdminOpsDir', '/nasub-ops', [
    pageEntry(9501, 'New API 实例', 'NaSubPools', '/nasub/pools', 'international'),
    pageEntry(9528, '模型配置', 'NaSubTypeModels', '/nasub/type-models', 'model-settings'),
    pageEntry(9710, '模型折扣', 'NaSubModelQuotes', '/nasub/model-quotes', 'discount-percent'),
    pageEntry(9540, '代理池', 'NaSubAdminProxyPool', '/nasub/admin/proxy-pool', 'proxy-nodes'),
    pageEntry(9536, '失联渠道', 'NaSubAdminLostChannels', '/nasub/admin/lost-channels', 'link-off'),
    pageEntry(9531, '操作日志', 'NaSubAdminAuditLogs', '/nasub/admin/auditlogs', 'clipboard')
  ])
]
const portalMenus = [
  group(9600, '渠道管理', 'NaSubPortal', '/portal', [
    pageEntry(9610, '添加供货', 'NaSubPortalUpload', '/portal/upload', 'upload'),
    pageEntry(9601, '我的渠道', 'NaSubPortalChannels', '/portal/channels', 'channel-routes')
  ]),
  group(9631, '总览与账户', 'NaSubPortalAccountDir', '/portal-account', [
    pageEntry(9620, '子账户管理', 'NaSubPortalSubs', '/portal/subs', 'account-branches')
  ])
]

async function installPagePermissions(page: Page) {
  await installApiMocks(page)
  const menus = [...adminMenus, ...portalMenus].map(root => ({
    ...root,
    children: root.children.map((entry, sort) => ({
      ...entry, sort,
      children: entry.id === 9510 ? [{ id: 9700, menuType: 'F', label: '渠道操作' }] : []
    })).reverse()
  }))
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: adminMenus })))
  await page.route('**/api/v1/roleMenuTreeselect/*', route => route.fulfill(json({ code: 200, data: { menus }})))
  const grants = [
    [9500, ...adminMenus.flatMap(root => root.children.map(entry => entry.id))],
    [9500, 9516, 9706, 9501, 9528, 9710, 9540, 9536, 9531, 9700],
    [9600, 9620, 9610, 9601],
    [9600, 9610, 9601]
  ]
  const rows = roleRows.map((row, index) => ({
    ...row, menuIds: grants[index],
    sysMenu: grants[index].map(menuId => ({
      menuId, menuType: [9500, 9600].includes(menuId) ? 'M' : menuId === 9700 ? 'F' : 'C',
      parentId: menuId === 9700 ? 9510 : undefined,
      visible: menuId === 3 ? '1' : '0'
    }))
  }))
  return mockCrud(page, { base: 'role', rows, idKey: 'roleId' })
}

async function selectOps(page: Page) {
  await role(page, '运营管理员').click()
  await expect(panel(page).locator('h3')).toHaveText('运营管理员')
  await expect(panel(page).locator('.permission-pages')).toBeVisible()
}
async function allData(page: Page) {
  await panel(page).locator('.el-select').click()
  await page.getByRole('option', { name: '全部数据', exact: true }).click()
}
async function save(page: Page) {
  await panel(page).getByRole('button', { name: '保存权限', exact: true }).click()
  await page.locator('.el-message-box').getByRole('button', { name: '确定', exact: true }).click()
}

test.describe('role permissions', () => {
  test.beforeEach(async({ context }) => { await authenticate(context) })

  test('a role without dashboard access opens its first page or the empty state', async({ page }) => {
    await installApiMocks(page)
    await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
      ...userInfo, data: { ...userInfo.data, roles: ['ops'], permissions: ['admin:sysRole:list'], dashboardAccess: false }
    })))
    let allowed = true
    const overview = adminMenus[0]
    await page.route('**/api/v1/menurole*', route => route.fulfill(json({
      code: 200, data: allowed ? [{ ...overview, children: overview.children.filter(entry => entry.id === 52) }] : []
    })))
    await page.goto('/#/dashboard')
    await expect(page).toHaveURL(/#\/admin\/sys-role$/)
    await expect(panel(page)).toBeVisible()
    await expect(page.locator('.sidebar-container')).not.toContainText('控制台')
    allowed = false
    await page.reload()
    await expect(page).toHaveURL(/#\/no-access$/)
    await expect(page.locator('.el-empty')).toContainText('当前账号没有可访问的页面')
  })

  test('shows four fixed roles and opens the super administrator read-only', async({ page }) => {
    const { calls } = await installApiMocks(page)
    await page.goto('/#/admin/sys-role')
    await expect(page.locator('.role-card')).toHaveCount(4)
    await expect(role(page, '超级管理员')).toHaveAttribute('aria-pressed', 'true')
    await expect(panel(page)).toContainText('超级管理员为系统固定角色')
    const granted = panel(page).getByRole('checkbox', { name: '用户管理' })
    await expect(granted).toBeChecked()
    await expect(granted).toBeDisabled()
    await expect(panel(page).getByRole('button', { name: '保存权限' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: '新建角色', exact: true })).toBeVisible()
    await expect(page.getByRole('button', { name: /删除|导出/ })).toHaveCount(0)
    expect(calls.role.update).toBe(0)
    expect(calls.role.create).toBe(0)
    expect(calls.role.remove).toBe(0)
  })

  test('creates an additional backend role and selects it for configuration', async({ page }) => {
    await installApiMocks(page)
    const rows = [...roleRows]
    await mockCrud(page, { base: 'role', rows, idKey: 'roleId' })
    await page.route(/\/api\/v1\/role(\?|$)/, async route => {
      if (route.request().method() !== 'POST') {
        await route.fallback()
        return
      }
      const { roleName } = route.request().postDataJSON()
      rows.push({
        ...roleRows[1], roleId: 5, roleKey: 'nasub_custom_finance',
        roleName, dataScope: '5', menuIds: [], userCount: 0
      })
      await route.fulfill(json({ code: 200, data: 5 }))
    })

    await page.goto('/#/admin/sys-role')
    await page.getByRole('button', { name: '新建角色', exact: true }).click()
    const dialog = page.getByRole('dialog')
    await dialog.getByRole('textbox').fill('财务审核员')
    await dialog.getByRole('button', { name: '确定', exact: true }).click()

    await expect(page.locator('.role-card')).toHaveCount(5)
    await expect(role(page, '财务审核员')).toHaveAttribute('aria-pressed', 'true')
    await expect(panel(page).locator('h3')).toHaveText('财务审核员')
  })

  test('matches the sidebar pages, grouping and order without exposing buttons or hidden redirects', async({ page }) => {
    await installPagePermissions(page)
    await page.setViewportSize({ width: 1680, height: 1050 })
    await page.goto('/#/admin/sys-role')
    await expect(panel(page).locator('.pages-title')).toContainText('已选 14 个页面')
    await expect(panel(page).locator('.page-option input:disabled:checked')).toHaveCount(14)
    await selectOps(page)
    await expect(panel(page).locator('.group-title span')).toHaveText(['总览与账户', '渠道管理', '配置与运维'])
    const ops = panel(page).getByRole('region', { name: '配置与运维' })
    await expect(ops.locator('[data-page-id="9531"] input')).toBeChecked()
    await expect(panel(page).locator('.page-option')).toHaveText([
      '控制台', '供应商管理', '管理员', '角色权限', '子账户管理',
      '上传密钥', '渠道管理', '密钥管理', 'New API 实例', '模型配置', '模型折扣', '代理池', '失联渠道',
      '操作日志'
    ])
    // A button-only legacy grant already makes the corresponding page reachable.
    await expect(option(page, 9510).locator('input')).toBeChecked()
    await expect(panel(page).locator('.pages-title')).toContainText('已选 10 个页面')
    await expect(panel(page).getByRole('button', { name: '保存权限' })).toBeDisabled()
    await expect(role(page, '运营管理员')).toContainText('10 个页面')
  })

  test('the audit log opens under operations at its existing URL', async({ page }) => {
    await installPagePermissions(page)
    await page.goto('/#/admin/sys-role')
    const sidebar = page.locator('.sidebar-container')
    const ops = sidebar.locator('.el-menu-item-group').filter({ hasText: '配置与运维' })
    await ops.getByRole('menuitem', { name: '操作日志', exact: true }).click()
    await expect(page).toHaveURL(/#\/nasub\/admin\/auditlogs$/)
    await expect(page.locator('.audit-logs')).toBeVisible()
    await expect(page.locator('.app-breadcrumb .el-breadcrumb__inner')).toHaveText(['配置与运维', '操作日志'])
    await expect(sidebar).not.toContainText('系统管理')
  })

  test('stale system pages are absent from navigation and page permissions', async({ page }) => {
    await installApiMocks(page)
    const menus = [...adminMenus, group(2, '系统管理', 'Admin', '/admin', [
      pageEntry(528, '接口管理', 'SysApiManage', '/admin/sys-api', 'api-doc'),
      pageEntry(51, '菜单管理', 'SysMenuManage', '/admin/sys-menu', 'tree-table'),
      pageEntry(9543, '同步异常', 'NaSubAdminAnomalies', '/nasub/admin/anomalies', 'warning')
    ])]
    await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: menus })))
    await page.route('**/api/v1/roleMenuTreeselect/*', route => route.fulfill(json({ code: 200, data: { menus }})))
    await page.goto('/#/admin/sys-role')
    await selectOps(page)
    for (const section of [page.locator('.sidebar-container'), panel(page)]) {
      await expect(section).toContainText('操作日志')
      await expect(section).not.toContainText(/系统管理|接口管理|菜单管理|同步异常/)
    }
    await expect(panel(page).locator('.page-option')).toHaveCount(14)
  })

  test('loads the complete role list without the old disabled-status filter', async({ page }) => {
    const { calls } = await installApiMocks(page)
    await page.goto('/#/admin/sys-role')
    await expect(page.locator('.role-card')).toHaveCount(4)
    const sent = calls.role.listQueries.at(-1) ?? ''
    expect(sent).toContain('pageIndex=1')
    expect(sent).toContain('pageSize=1000')
    expect(sent).not.toContain('status=')
    await expect(role(page, '供应商')).toContainText('2 人在用')
  })

  test('saving a changed data scope never grants a page from an ordinary directory or submits raw menu IDs', async({ page }) => {
    const { calls } = await installApiMocks(page)
    const bodies = await captureBodies(page, /\/api\/v1\/role\/\d+/, 'PUT')
    await page.goto('/#/admin/sys-role')
    await selectOps(page)
    // Parent 1 is held, child 2 is not.
    await allData(page)
    await save(page)
    await expect.poll(() => calls.role.update).toBe(1)
    expect(JSON.parse(bodies[0])).toMatchObject({ roleKey: 'ops', dataScope: '1', pageIds: [] })
    expect(JSON.parse(bodies[0])).not.toHaveProperty('menuIds')
    await expect(panel(page).getByRole('button', { name: '保存权限', exact: true })).toBeDisabled()
  })

  test('selecting search matches leaves other pages intact and the dashboard can be revoked on its own', async({ page }) => {
    const calls = await installPagePermissions(page)
    const bodies = await captureBodies(page, /\/api\/v1\/role\/\d+/, 'PUT')
    await page.goto('/#/admin/sys-role')
    await selectOps(page)
    const search = panel(page).getByPlaceholder('搜索页面')
    await search.fill('密钥')
    await expect(panel(page).locator('.page-option')).toHaveText(['上传密钥', '密钥管理'])
    await panel(page).getByText('全选匹配页', { exact: true }).click()
    await expect(panel(page).locator('.pages-title')).toContainText('已选 12 个页面')
    await search.clear()
    await expect(option(page, 9510).locator('input')).toBeChecked()
    await option(page, 9500).click()
    await expect(option(page, 9516).locator('input')).toBeChecked()
    await save(page)
    await expect.poll(() => calls.update).toBe(1)
    const sent = JSON.parse(bodies[0])
    expect(sent).not.toHaveProperty('menuIds')
    expect(sent.pageIds.sort()).toEqual([9516, 9706, 9534, 9510, 9713, 9501, 9528, 9710, 9540, 9536, 9531].sort())
    await expect(role(page, '运营管理员')).toContainText('11 个页面')
  })

  test('supplier and subaccount page lists are separate from administration and each other', async({ page }) => {
    const calls = await installPagePermissions(page)
    const bodies = await captureBodies(page, /\/api\/v1\/role\/\d+/, 'PUT')
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto('/#/admin/sys-role')
    await role(page, '供应商').click()
    await expect(panel(page).locator('h3')).toHaveText('供应商')
    await expect(panel(page).locator('.page-option')).toHaveText(['控制台', '子账户管理', '上传密钥', '我的渠道'])
    await expect(panel(page).locator('.pages-title')).toContainText('已选 4 个页面')
    await expect(panel(page).getByRole('button', { name: '保存权限', exact: true })).toBeDisabled()
    expect(await panel(page).evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
    await role(page, '子账户').click()
    await expect(panel(page).locator('.page-option')).toHaveText(['控制台', '上传密钥', '我的渠道'])
    await panel(page).getByRole('region', { name: '渠道管理' }).getByText('全选本组').click()
    await expect(option(page, 9600).locator('input')).toBeChecked()
    await expect(panel(page).locator('.pages-title')).toContainText('已选 1 个页面')
    await save(page)
    await expect.poll(() => calls.update).toBe(1)
    expect(JSON.parse(bodies[0])).toMatchObject({ roleKey: 'nasub_portal_sub', pageIds: [9600] })
  })

  test('cancelling the save confirmation leaves the server and draft unchanged', async({ page }) => {
    const { calls } = await installApiMocks(page)
    await page.goto('/#/admin/sys-role')
    await selectOps(page)
    await allData(page)
    await panel(page).getByRole('button', { name: '保存权限', exact: true }).click()
    await page.locator('.el-message-box').getByRole('button', { name: '取消', exact: true }).click()
    expect(calls.role.update).toBe(0)
    await expect(panel(page)).toContainText('有未保存的修改')
    await panel(page).getByRole('button', { name: '放弃修改', exact: true }).click()
    await expect(panel(page).getByRole('button', { name: '保存权限', exact: true })).toBeDisabled()
  })
})
