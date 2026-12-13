import { expect, test } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'
import { json } from './support/crud'

const groups = [
  { id: 11, name: '合作供应商', supplierCount: 1 },
  { id: 12, name: '储备供应商', supplierCount: 0 }
]
const supplierRole = { roleId: 3, roleKey: 'nasub_portal', roleName: '供应商' }
const menus = [
  {
    path: '/nasub', component: 'Layout', visible: '0', menuName: 'NaSubAdmin', title: '总览与账户',
    children: [
      { path: '/admin/sys-user', component: '/admin/sys-user/index', visible: '1', menuName: 'SysUserManage', title: '账户管理' },
      { path: '/nasub/users', component: '/nasub/users/index', visible: '0', menuName: 'NaSubUsers', title: '供应商管理' }
    ]
  },
  {
    path: '/nasub-ops', component: 'Layout', visible: '0', menuName: 'NaSubAdminOpsDir', title: '配置与运维',
    children: [
      { path: '/nasub/model-quotes', component: '/nasub/model-quotes/index', visible: '0', menuName: 'NaSubModelQuotes', title: '模型折扣' }
    ]
  }
]

test.beforeEach(async({ context, page }) => {
  await authenticate(context)
  await installApiMocks(page)
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: menus })))
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
    ...userInfo,
    data: { ...userInfo.data, permissions: [...userInfo.data.permissions, 'nasub:users:supplier', 'nasub:supplierGroups:edit', 'nasub:modelQuotes:edit'] }
  })))
  await page.route('**/api/v1/nasub/supplier-groups{,?*}', route => route.fulfill(json({ code: 200, data: groups })))
})

test('opens the standalone suppliers page from the former account bookmark', async({ page }) => {
  await page.setViewportSize({ width: 1600, height: 900 })
  const queries: URLSearchParams[] = []
  const supplierGroups = [...groups]
  const assignments: number[] = []
  let groupId = 0
  await page.route('**/api/v1/nasub/supplier-groups', async route => {
    if (route.request().method() === 'POST') {
      expect(route.request().postDataJSON()).toEqual({ name: '北区合作组' })
      const group = { id: 13, name: '北区合作组', supplierCount: 0 }
      supplierGroups.push(group)
      await route.fulfill(json({ code: 200, data: group }))
      return
    }
    await route.fulfill(json({ code: 200, data: supplierGroups }))
  })
  await page.route('**/api/v1/nasub/supplier-groups/members/72', async route => {
    expect(route.request().method()).toBe('PUT')
    const data = route.request().postDataJSON()
    groupId = data.groupId
    assignments.push(groupId)
    await route.fulfill(json({ code: 200, data: null }))
  })
  await page.route('**/api/v1/nasub/users?*', route => {
    queries.push(new URL(route.request().url()).searchParams)
    return route.fulfill(json({
      code: 200,
      data: { count: 1, list: [{
        userId: 72, username: 'province-a', nickName: '地区 A', ...supplierRole, level: 2, status: '2', madeAt: 1700000000,
        supplierGroupId: groupId, supplierGroupName: supplierGroups.find(group => group.id === groupId)?.name, channels: 1, channelCount: 4,
        subAccountCount: 2, frozenFaceUsd: 123.45, settledPayableUsd: 55
      }] }
    }))
  })
  await page.goto('/#/admin/sys-user')
  await expect(page).toHaveURL(/#\/nasub\/users$/)
  const title = page.getByRole('heading', { name: '供应商管理', exact: true })
  await expect(title).toBeVisible()
  await expect(page.getByRole('columnheader', { name: /^(用户名|昵称|角色)$/ })).toHaveText(['用户名', '昵称', '角色'])
  const headers = page.getByRole('columnheader', { name: /^(总消耗|已结算|状态|创建时间)$/ })
  await expect(headers).toHaveText(['总消耗', '已结算', '状态', '创建时间'])
  await expect(page.getByText('符合条件的供应商', { exact: true })).toHaveCount(0)
  const toolbar = page.locator('.suppliers-header-actions')
  await expect(toolbar.getByRole('button', { name: '页面操作' })).toHaveCount(0)
  const keyword = toolbar.getByPlaceholder('搜索 ID / 用户名 / 昵称')
  await expect(keyword).toBeVisible()
  const titleBounds = (await title.boundingBox())!
  const toolbarBounds = (await toolbar.boundingBox())!
  expect(toolbarBounds.x).toBeGreaterThan(titleBounds.x + titleBounds.width)
  expect(Math.abs(toolbarBounds.y - titleBounds.y)).toBeLessThan(5)
  const row = page.getByRole('row', { name: /province-a/ })
  await expect(row.getByRole('cell', { name: 'province-a', exact: true })).toBeVisible()
  await expect(row.getByRole('cell', { name: '地区 A', exact: true })).toBeVisible()
  await expect(row.getByRole('button', { name: '未分组', exact: true })).toBeVisible()
  await expect(row.locator('.supplier-group-link i')).toHaveCount(0)
  await expect(row.getByRole('switch')).toHaveCount(0)
  await expect(row).toContainText('123.45')
  expect(queries.at(-1)?.get('level')).toBe('2')
  expect(queries.at(-1)?.get('includeStats')).toBe('true')
  expect(queries.at(-1)?.has('includeRates')).toBe(false)
  expect(queries.at(-1)?.has('includeGroupQuoteRates')).toBe(false)
  await expect(page.getByRole('columnheader', { name: '默认折扣', exact: true })).toHaveCount(0)
  await expect(page.locator('.sidebar-container').getByText('账户管理', { exact: true })).toHaveCount(0)

  await toolbar.locator('.supplier-group-filter').click()
  await page.getByRole('option', { name: '未分组', exact: true }).click()
  await toolbar.locator('.supplier-status-filter').click()
  await page.getByRole('option', { name: '启用', exact: true }).click()
  await keyword.fill('province-a')
  await toolbar.getByRole('button', { name: '搜索', exact: true }).click()
  await expect.poll(() => queries.at(-1)?.get('keyword')).toBe('province-a')
  expect(queries.at(-1)?.get('supplierGroupId')).toBe('-1')
  expect(queries.at(-1)?.get('status')).toBe('2')
  await toolbar.getByRole('button', { name: '重置', exact: true }).click()
  await expect.poll(() => queries.at(-1)?.get('keyword')).toBeNull()

  await page.getByRole('button', { name: '分组管理', exact: true }).click()
  const manage = page.getByRole('dialog', { name: '分组管理' })
  await manage.getByPlaceholder('请输入分组名称').fill('北区合作组')
  await manage.getByRole('button', { name: '新增', exact: true }).click()
  await expect(manage.getByText('北区合作组', { exact: true })).toBeVisible()
  await manage.getByRole('button', { name: '关闭此对话框' }).click()
  const unassignedGroup = row.getByRole('button', { name: '未分组', exact: true })
  await unassignedGroup.click()
  const groupOptions = page.locator('.supplier-group-options')
  await expect(groupOptions).toHaveCSS('border-radius', '10px')
  const newGroupOption = groupOptions.getByRole('menuitem', { name: '北区合作组', exact: true })
  await expect(newGroupOption).toHaveCSS('justify-content', 'center')
  await expect(groupOptions.getByRole('menuitem', { name: '未分组', exact: true })).toHaveCount(0)
  await expect.poll(async() => {
    const menu = (await groupOptions.boundingBox())!
    const trigger = (await unassignedGroup.boundingBox())!
    return Math.abs((menu.x + menu.width / 2) - (trigger.x + trigger.width / 2))
  }).toBeLessThan(2)
  expect(assignments).toEqual([])
  await newGroupOption.click()
  const assignedGroup = row.getByRole('button', { name: '北区合作组', exact: true })
  await expect(assignedGroup).toBeEnabled()
  await assignedGroup.click()
  await expect(page.getByRole('menuitem', { name: '北区合作组', exact: true })).toHaveAttribute('aria-current', 'true')
  await groupOptions.getByRole('menuitem', { name: '合作供应商', exact: true }).click()
  await expect(row.getByRole('button', { name: '合作供应商', exact: true })).toBeEnabled()
  expect(assignments).toEqual([13, 11])

  await page.setViewportSize({ width: 375, height: 812 })
  const mobileToolbar = (await toolbar.boundingBox())!
  expect(mobileToolbar.x + mobileToolbar.width).toBeLessThanOrEqual(375)
  await expect(toolbar.getByRole('button', { name: '新建供应商' })).toBeInViewport()
  await expect(page.locator('.pro-card__badge').getByText('启用', { exact: true })).toBeVisible()
  await keyword.fill('north')
  const queriesBeforeEnter = queries.length
  await keyword.press('Enter')
  await expect.poll(() => queries.at(-1)?.get('keyword')).toBe('north')
  expect(queries.length).toBe(queriesBeforeEnter + 1)
})

test('creates a supplier with profile prices, a group and a generated password', async({ page }) => {
  await page.route('**/api/v1/nasub/users?*', route => route.fulfill(json({
    code: 200, data: { count: 0, list: [] }
  })))
  await page.route('**/api/v1/nasub/users', route => route.fulfill(json({
    code: 200, data: { id: 73 }
  })))
  await page.goto('/#/nasub/users')
  await page.getByRole('button', { name: '新建供应商' }).click()
  const dialog = page.getByRole('dialog', { name: '新建供应商' })
  await expect(dialog.locator('.supplier-create-dialog')).toHaveCSS('width', '520px')
  const groupPicker = dialog.locator('.supplier-group-picker')
  const unassigned = groupPicker.getByText('未分组', { exact: true })
  await expect(unassigned).toBeVisible()
  await dialog.getByRole('textbox', { name: '用户名' }).fill('new_supplier')
  await dialog.getByRole('textbox', { name: '显示名称' }).fill('测试供应商')
  await dialog.getByRole('spinbutton', { name: '成本价' }).fill('1.5')
  await dialog.getByRole('spinbutton', { name: '售价' }).fill('2.15')
  await groupPicker.click()
  await page.getByRole('option', { name: '合作供应商', exact: true }).click()
  await groupPicker.hover()
  await groupPicker.locator('.el-select__clear').click()
  await expect(unassigned).toBeVisible()
  await groupPicker.click()
  await page.getByRole('option', { name: '合作供应商', exact: true }).click()
  const password = dialog.locator('input[type="password"]')
  const generatedPassword = await password.inputValue()
  expect(generatedPassword).toMatch(/^[A-Za-z0-9_-]{20}$/)
  const request = page.waitForRequest(req => req.method() === 'POST' && new URL(req.url()).pathname === '/api/v1/nasub/users')
  await dialog.getByRole('button', { name: /^确\s*定$/ }).click()
  expect((await request).postDataJSON()).toEqual({
    username: 'new_supplier', nickName: '测试供应商', costPrice: 1.5, salePrice: 2.15,
    supplierGroupId: 11, password: generatedPassword, level: 2
  })
  await expect(dialog).toBeHidden()
})

test('shows current platform defaults and opens model quotes for that group', async({ page }) => {
  await page.setViewportSize({ width: 2200, height: 900 })
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
    ...userInfo,
    data: { ...userInfo.data, permissions: ['nasub:users:supplier', 'nasub:modelQuotes:list'] }
  })))
  const emptyGroup = { id: 13, name: '待报价分组', supplierCount: 1 }
  await page.route('**/api/v1/nasub/supplier-groups{,?*}', route => route.fulfill(json({ code: 200, data: [...groups, emptyGroup] })))
  const suppliers = [
    {
      userId: 71, username: 'one-rate', supplierGroupId: 11, supplierGroupName: groups[0].name,
      groupDefaultQuotes: [{ channelType: 1, priceUnit: 'discount', priceMode: 'flat', rate: 0.8 }]
    },
    {
      userId: 72, username: 'multiple-rates', supplierGroupId: 12, supplierGroupName: groups[1].name,
      groupDefaultQuotes: [
        { channelType: 1, priceUnit: 'cny_per_usd', priceMode: 'flat', rate: 5 },
        { channelType: 14, priceUnit: 'cny_per_usd', priceMode: 'tiered', rate: 3.5, tiers: [{ fromAmount: 0, rate: 3.5 }, { fromAmount: 1000, rate: 3 }] }
      ]
    },
    {
      userId: 73, username: 'pending-rates', supplierGroupId: emptyGroup.id, supplierGroupName: emptyGroup.name,
      groupQuoteRates: { minRate: 0.75, maxRate: 0.9 }, groupDefaultQuotes: []
    },
    { userId: 74, username: 'unassigned' }
  ]
  await page.route('**/api/v1/nasub/users?*', route => {
    const query = new URL(route.request().url()).searchParams
    expect(query.get('includeGroupQuoteRates')).toBe('true')
    expect(query.has('includeRates')).toBe(false)
    return route.fulfill(json({ code: 200, data: { count: suppliers.length, list: suppliers.map(s => ({ ...s, ...supplierRole, status: '2', level: 2 })) }}))
  })
  await page.route('**/api/v1/nasub/model-quotes/options', route => route.fulfill(json({ code: 200, data: [] })))
  await page.route('**/api/v1/nasub/model-quotes?*', route => route.fulfill(json({
    code: 200, data: new URL(route.request().url()).searchParams.get('groupId') === '12'
      ? [{ id: 21, groupId: 12, channelType: 1, model: 'reserve-model', rate: 0.75, effectiveFrom: '2020-01-01' }]
      : []
  })))
  await page.goto('/#/nasub/users')
  const table = page.locator('.supplier-accounts-panel .el-table').first()
  const single = table.getByRole('row', { name: /one-rate/ }).getByRole('link')
  await expect(single.locator('.supplier-default-quote')).toHaveCount(1)
  await expect(single).toContainText(/OpenAI.*0\.80×/)
  const unassigned = table.getByRole('row', { name: /unassigned/ })
  await expect(unassigned.getByRole('cell', { name: '未分组', exact: true })).toHaveCount(2)
  await expect(unassigned.getByRole('link')).toHaveCount(0)

  const defaults = table.getByRole('row', { name: /multiple-rates/ }).getByRole('link')
  const platforms = defaults.locator('.supplier-default-quote')
  await expect(platforms).toHaveCount(2)
  await expect(platforms.filter({ hasText: 'OpenAI' })).toContainText('5.00 元/刀')
  const tiered = platforms.filter({ hasText: 'Anthropic 官方' })
  await expect(tiered).toContainText('满 $0：3.50 元/刀')
  await expect(tiered).toContainText('满 $1000：3.00 元/刀')
  await tiered.click()
  await expect(page).toHaveURL(/#\/nasub\/model-quotes\?groupId=12$/)
  const reservePanel = page.getByRole('region', { name: groups[1].name })
  await expect(reservePanel.getByRole('heading', { name: '当前生效' })).toBeVisible()
  await expect(reservePanel.getByText('reserve-model', { exact: true })).toBeVisible()

  await page.goBack()
  const empty = table.getByRole('row', { name: /pending-rates/ }).getByRole('link')
  await expect(empty).toHaveText('未配置')
  await empty.click()
  await expect(page).toHaveURL(/#\/nasub\/model-quotes\?groupId=13$/)
  await expect(page.getByRole('region', { name: emptyGroup.name })).toBeVisible()
})

test('keeps supplier headings aligned during scrolling', async({ page }) => {
  await page.setViewportSize({ width: 2200, height: 900 })
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
    ...userInfo,
    data: { ...userInfo.data, permissions: ['*:*:*'] }
  })))
  await page.route('**/api/v1/nasub/users?*', route => {
    expect(new URL(route.request().url()).searchParams.get('includeGroupQuoteRates')).toBe('true')
    return route.fulfill(json({
      code: 200,
      data: { count: 1, list: [{
        userId: 72, username: 'province-a', ...supplierRole, status: '2', level: 2,
        supplierGroupId: groups[0].id, supplierGroupName: groups[0].name
      }] }
    }))
  })
  await page.goto('/#/nasub/users')
  const table = page.locator('.supplier-accounts-panel .el-table').first()
  const row = table.getByRole('row', { name: /province-a/ })
  await expect(row.getByRole('button', { name: '更多', exact: true })).toBeVisible()
  await expect(table.getByRole('columnheader', { name: /^(所属分组|默认折扣|渠道数)$/ })).toHaveText(['所属分组', '默认折扣', '渠道数'])
  for (const [heading, text] of [['角色', '供应商'], ['所属分组', groups[0].name]]) {
    await expect(table.getByRole('columnheader', { name: heading, exact: true })).toHaveCSS('text-align', 'center')
    await expect(row.getByRole('cell', { name: text, exact: true })).toHaveCSS('text-align', 'center')
  }
  await expect(table.getByRole('columnheader', { name: '状态', exact: true })).toHaveCSS('text-align', 'center')
  await expect(row.getByRole('switch', { name: '状态 · province-a' }).locator('xpath=ancestor::td')).toHaveCSS('text-align', 'center')
  await expect(table.getByRole('columnheader', { name: '操作', exact: true })).toHaveCSS('text-align', 'center')
  await expect(row.locator('.pro-table__actions-cell')).toHaveCSS('justify-content', 'center')
  const viewport = table.locator('.el-table__body-wrapper .el-scrollbar__wrap')
  await expect.poll(() => viewport.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0)

  await page.setViewportSize({ width: 1100, height: 900 })
  await expect.poll(() => viewport.evaluate(el => el.scrollWidth - el.clientWidth)).toBeGreaterThan(200)
  await viewport.evaluate(el => { el.scrollLeft = 180 })
  const header = table.locator('.el-table__header-wrapper')
  await expect.poll(() => header.evaluate(el => el.scrollLeft)).toBe(180)
  const title = table.getByRole('columnheader', { name: '所属分组' })
  const cell = row.getByRole('cell', { name: groups[0].name })
  expect(Math.abs((await title.boundingBox())!.x - (await cell.boundingBox())!.x)).toBeLessThan(1)
  await row.getByRole('button', { name: '更多', exact: true }).click()
  await expect(page.locator('.pro-table__actions-flyout').getByRole('button', { name: '调整分组' })).toBeVisible()
})

test('enables and disables a supplier using the status switch', async({ page }) => {
  await page.setViewportSize({ width: 2200, height: 900 })
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
    ...userInfo,
    data: { ...userInfo.data, permissions: ['nasub:users:update'] }
  })))
  let status = '2'
  let rejectUpdate = true
  const updates: string[] = []
  await page.route('**/api/v1/nasub/users?*', route => route.fulfill(json({
    code: 200,
    data: { count: 1, list: [{ userId: 72, username: 'province-a', ...supplierRole, status, level: 2 }] }
  })))
  await page.route('**/api/v1/nasub/users/72', route => {
    expect(route.request().method()).toBe('PUT')
    const data = route.request().postDataJSON()
    expect(data).toEqual({ status: expect.stringMatching(/^[12]$/) })
    updates.push(data.status)
    if (rejectUpdate) return route.fulfill(json({ code: 500, msg: '暂时无法更新状态' }))
    status = data.status
    return route.fulfill(json({ code: 200, data: null }))
  })
  await page.goto('/#/nasub/users')
  const row = page.getByRole('row', { name: /province-a/ })
  const control = row.locator('.el-switch')
  const toggle = row.getByRole('switch', { name: '状态 · province-a' })
  const confirm = page.locator('.el-message-box')
  await expect(toggle).toHaveAttribute('aria-checked', 'true')

  await control.click()
  await expect(confirm).toContainText('确认停用用户「province-a」？')
  await confirm.getByRole('button', { name: /^取\s*消$/ }).click()
  await expect(toggle).toBeEnabled()
  expect(updates).toEqual([])

  await control.click()
  await confirm.getByRole('button', { name: /^确\s*定$/ }).click()
  await expect(page.getByText('暂时无法更新状态', { exact: true })).toBeVisible()
  await expect(toggle).toHaveAttribute('aria-checked', 'true')
  await expect(toggle).toBeEnabled()

  rejectUpdate = false
  await control.click()
  await confirm.getByRole('button', { name: /^确\s*定$/ }).click()
  await expect(toggle).toHaveAttribute('aria-checked', 'false')
  await expect(toggle).toBeEnabled()

  await control.click()
  await expect(confirm).toContainText('确认启用用户「province-a」？')
  await confirm.getByRole('button', { name: /^确\s*定$/ }).click()
  await expect(toggle).toHaveAttribute('aria-checked', 'true')
  expect(updates).toEqual(['1', '1', '2'])
})

test('loads quotes and change history for the selected group', async({ page }) => {
  const version = {
    id: 61, groupId: 11, channelType: 1, model: 'gpt-demo', rate: 0.8,
    effectiveFrom: '2026-01-01', effectiveTo: null, note: '正式报价', updatedAt: '2026-01-01T00:00:00Z'
  }
  await page.route('**/api/v1/nasub/model-quotes/options', route => route.fulfill(json({ code: 200, data: [{ channelType: 1, models: ['gpt-demo'] }] })))
  const quotes = [version]
  const history = [{ ...version, id: 91, quoteId: 61, oldEndDate: null, action: 'created', actor: 'finance-a', createdAt: version.updatedAt }]
  await page.route('**/api/v1/nasub/model-quotes?*', route => route.fulfill(json({
    code: 200, data: new URL(route.request().url()).searchParams.get('groupId') === '11' ? quotes : []
  })))
  await page.route('**/api/v1/nasub/model-quotes/history?*', route => route.fulfill(json({
    code: 200, data: history
  })))
  await page.route('**/api/v1/nasub/model-quotes', async route => {
    expect(route.request().method()).toBe('POST')
    const body = route.request().postDataJSON()
    expect(body).toMatchObject({ groupIds: [11], channelType: 1, models: ['gpt-demo'], priceUnit: 'discount', priceMode: 'flat', rate: 0.75, effectiveTo: null })
    const current = { ...version, ...body, id: 62 }
    quotes.push(current)
    history.unshift({ ...current, id: 92, quoteId: 62, oldEndDate: null, action: 'created', actor: 'finance-b', createdAt: version.updatedAt })
    await route.fulfill(json({ code: 200, data: current }))
  })
  await page.goto('/#/nasub/model-quotes?groupId=11')
  await expect(page.locator('.app-breadcrumb')).toContainText('配置与运维')
  await expect(page.getByRole('heading', { name: '模型折扣', exact: true })).toBeVisible()
  const quotePanel = page.getByRole('region', { name: '合作供应商' })
  await expect(quotePanel.getByRole('heading', { name: '当前生效' })).toBeVisible()
  await expect(quotePanel.getByRole('heading', { name: '合作供应商' })).toBeVisible()
  await expect(page.getByText('gpt-demo', { exact: true })).toBeVisible()
  await expect(page.getByText('正式报价', { exact: true })).toBeVisible()
  await quotePanel.getByRole('button', { name: /调价$/ }).click()
  const versionDialog = page.getByRole('dialog', { name: '新增报价版本' })
  await versionDialog.getByRole('spinbutton').fill('0.75')
  await versionDialog.getByRole('spinbutton').press('Tab')
  await versionDialog.getByRole('button', { name: /^保\s*存$/ }).click()
  await page.locator('.el-message-box').getByRole('button', { name: /^确\s*定$/ }).click()
  await expect(page.getByText('0.75×', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '修改历史' }).click()
  await expect(page.getByText('finance-a', { exact: true })).toBeVisible()
  await expect(page.getByText('finance-b', { exact: true })).toBeVisible()
})
