import { expect, test, type Page } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'
import { json } from './support/crud'

const keysPath = '/nasub/admin/keys'
const categories = [
  { code: 'anthropic_claude', name: 'Anthropic 官方' },
  { code: 'openai_gpt', name: 'OpenAI' }
]
const suppliers = [
  { userId: 31, username: 'supplier-alpha', nickName: '合作供应商 A' },
  { userId: 32, username: 'supplier-beta', nickName: '合作供应商 B' }
]
const maskedKey = '••••Q8DZ'

async function mockKeyManagement(page: Page, permissions = ['nasub:channels:list', 'nasub:supplies:remark']) {
  await installApiMocks(page)
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
    ...userInfo,
    data: {
      ...userInfo.data,
      roles: permissions.includes('*:*:*') ? ['admin'] : ['ops'],
      permissions
    }
  })))
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({
    code: 200,
    data: [{
      path: '/nasub-navigation', component: 'Layout', visible: '0', menuName: 'NaSubNav', title: '渠道管理',
      children: [
        { path: keysPath, component: '/nasub/admin/keys/index', visible: '0', menuName: 'NaSubAdminKeys', title: '密钥管理' },
        { path: '/nasub/admin/lost-channels', component: '/nasub/admin/lost-channels/index', visible: '0', menuName: 'NaSubAdminLostChannels', title: '失联渠道' },
        { path: '/nasub/users', component: '/nasub/users/index', visible: '0', menuName: 'NaSubUsers', title: '供应商管理' }
      ]
    }]
  })))

  const batches = suppliers.map((supplier, index) => ({
    id: 880 + index,
    label: `合作批次-${index + 1}`,
    remark: index === 0 ? '上月已对账' : '',
    type: index === 0 ? 14 : 1,
    category_code: categories[index].code,
    category_name: categories[index].name,
    status: 1,
    key_count: 9,
    current_key_count: 7,
    channels: 3,
    used: 10,
    period_used_dollar: 1.25,
    status_counts: { 1: 2, 2: 1 },
    latest_upload: { submitted: 9, added: 3, skipped: 1, failed: 0 },
    owner: { user_id: supplier.userId, username: supplier.username }
  }))
  const channels = batches.map((batch, index) => ({
    id: 10000 + batch.id,
    name: `channel-${batch.id}`,
    supply_id: batch.id,
    get batch_remark() { return batch.remark },
    label: batch.label,
    category_code: batch.category_code,
    category_name: batch.category_name,
    type: batch.type,
    status: batch.status,
    group: 'default',
    models: 'fixture-model',
    push_state: 'done',
    newapi_channel_id: 300 + batch.id,
    placements: [],
    owner: batch.owner,
    supplier_id: batch.owner.user_id,
    supplier_name: suppliers[index].nickName,
    sub_account_id: 91 + index,
    sub_account_name: `子账号 ${index + 1}`,
    cost_price: 0.65,
    priority_boost: false,
    admin_tag: '对账标签',
    settlement_note: '按月结算',
    base_url: 'https://upstream.example.invalid',
    priority: 4,
    cost_priority: 3,
    created_time: 1780272000,
    masked_key: maskedKey,
    period_used_dollar: 1.25 * (index + 1),
    used_dollar: 10
  }))
  const supplierQueries: URLSearchParams[] = []
  const batchQueries: URLSearchParams[] = []
  const channelQueries: URLSearchParams[] = []
  const remarkWrites: Array<{ batch: number; remark: string }> = []
  const tagWrites: unknown[] = []
  const boostWrites: unknown[] = []
  let deletes = 0
  await page.route('**/api/v1/nasub/users?*', route => {
    const params = new URL(route.request().url()).searchParams
    supplierQueries.push(params)
    const query = params.get('username')?.toLowerCase() ?? ''
    const list = suppliers.filter(item => item.username.includes(query))
    return route.fulfill(json({ code: 200, data: { list, count: list.length }}))
  })
  await page.route('**/api/v1/nasub/supplies?*', route => {
    const params = new URL(route.request().url()).searchParams
    batchQueries.push(params)
    const list = batches.filter(batch =>
      (!params.has('label') || batch.label.includes(params.get('label')!)) &&
      (!params.has('user_id') || batch.owner.user_id === Number(params.get('user_id'))) &&
      (!params.has('category_code') || batch.category_code === params.get('category_code'))
    )
    const summary = {
      channel_count: list.length * 3, total_used_dollar: list.length * 10,
      month_used_dollar: list.length * 5, period_used_dollar: list.length * 1.25,
      last_snapshot_at: 1780272000, snapshot_interval_seconds: 120
    }
    return route.fulfill(json({ code: 200, data: { list, count: list.length, summary }}))
  })
  await page.route('**/api/v1/nasub/supplies/*/remark', route => {
    expect(route.request().method()).toBe('PUT')
    const id = Number(new URL(route.request().url()).pathname.split('/').at(-2))
    const { remark } = route.request().postDataJSON()
    const batch = batches.find(item => item.id === id)!
    remarkWrites.push({ batch: id, remark })
    batch.remark = remark
    return route.fulfill(json({ code: 200, data: {}}))
  })
  await page.route('**/api/v1/nasub/channels?*', route => {
    const params = new URL(route.request().url()).searchParams
    if (params.get('key_formats') === '1') {
      return route.fulfill(json({ code: 200, data: { formats: categories }}))
    }
    channelQueries.push(params)
    const list = channels.filter(channel =>
      (!params.has('supply_id') || channel.supply_id === Number(params.get('supply_id'))) &&
      (!params.has('category_code') || channel.category_code === params.get('category_code')) &&
      (!params.has('user_id') || channel.owner.user_id === Number(params.get('user_id'))) &&
      (!params.has('name') || channel.name.includes(params.get('name')!)) &&
      (!params.has('min_spend') || channel.period_used_dollar >= Number(params.get('min_spend')))
    )
    if (params.get('sort') === 'spend_desc') list.sort((a, b) => b.period_used_dollar - a.period_used_dollar)
    const usage = {
      count: list.length, used_dollar: list.length * 10, month_used_dollar: list.length * 5,
      period_used_dollar: list.reduce((sum, channel) => sum + channel.period_used_dollar, 0),
      last_snapshot_at: 1780272000, snapshot_interval_seconds: 120
    }
    return route.fulfill(json({
      code: 200, data: { list, count: list.length, usage, labels: list.map(item => item.label), admin_tags: [...new Set(channels.map(item => item.admin_tag))] }
    }))
  })
  await page.route('**/api/v1/nasub/channels/batch-tag', route => {
    expect(route.request().method()).toBe('POST')
    const body = route.request().postDataJSON() as { ids: number[]; tag: string }
    tagWrites.push(body)
    for (const channel of channels) if (body.ids.includes(channel.id)) channel.admin_tag = body.tag
    return route.fulfill(json({ code: 200, data: { updated: body.ids.length }}))
  })
  await page.route('**/api/v1/nasub/channels/10880/boost', route => {
    expect(route.request().method()).toBe('POST')
    const body = route.request().postDataJSON() as { enabled: boolean }
    boostWrites.push(body)
    channels[0].priority_boost = body.enabled
    return route.fulfill(json({ code: 200, data: { priority_boost: body.enabled, all_synced: true }}))
  })
  await page.route('**/api/v1/nasub/key-management/10880', route => {
    deletes++
    return route.abort()
  })
  await page.route('**/api/v1/nasub/key-management/amount-sync', route => {
    expect(route.request().method()).toBe('GET')
    return route.fulfill(json({ code: 200, data: { available: false, state: 'idle' }}))
  })
  return { batchQueries, channelQueries, supplierQueries, remarkWrites, tagWrites, boostWrites, deleteCount: () => deletes }
}

test('管理端密钥管理支持批次筛选、区间统计、保存备注和下钻脱敏列表', async({ page, context }) => {
  await page.setViewportSize({ width: 1550, height: 1000 })
  await authenticate(context)
  const { batchQueries, channelQueries, supplierQueries, remarkWrites } = await mockKeyManagement(page)
  await page.goto('/#/dashboard')
  await page.locator('.sidebar-container').getByText('密钥管理', { exact: true }).click()
  await expect(page).toHaveURL(/#\/nasub\/admin\/keys$/)
  const panel = page.locator('.key-management')
  await expect(panel.getByRole('heading', { name: '密钥管理' })).toBeVisible()
  await panel.getByText('分组视图', { exact: true }).click()
  const batches = panel.locator('tr.supply-group-row')
  const first = batches.filter({ has: page.getByRole('cell', { name: '合作批次-1', exact: true }) })
  await expect(batches).toHaveCount(2)
  expect(batchQueries.at(-1)?.get('grouped')).toBe('1')
  await expect(first.locator('.key-count')).toHaveText('7')
  await expect(first).toContainText('提交 9')
  await expect(first).toContainText('实增 3')
  await expect(first).toContainText('2 启用')
  await expect(first).toContainText('1 停用')

  const filters = panel.locator('.channel-views__filters')
  await filters.getByPlaceholder('开始日期').click()
  const days = page.locator('.el-date-range-picker__content.is-left:visible td.available:not(.prev-month):not(.next-month)')
  await days.nth(4).click()
  await days.nth(6).click()
  await expect.poll(() => batchQueries.at(-1)?.get('start_date')).toMatch(/-05$/)
  await expect.poll(() => batchQueries.at(-1)?.get('end_date')).toMatch(/-07$/)
  await filters.locator('.el-select').filter({ hasText: '全部分类' }).click()
  await page.getByRole('option', { name: 'Anthropic 官方', exact: true }).click()
  await expect.poll(() => batchQueries.at(-1)?.get('category_code')).toBe('anthropic_claude')
  const supplierFilter = filters.getByRole('combobox', { name: '供应商', exact: true })
  await supplierFilter.click()
  await supplierFilter.fill('alpha')
  await expect.poll(() => supplierQueries.at(-1)?.get('username')).toBe('alpha')
  await page.getByRole('option', { name: '合作供应商 A', exact: true }).click()
  await expect.poll(() => batchQueries.at(-1)?.get('user_id')).toBe('31')
  const keyword = filters.getByRole('textbox', { name: '搜索批次标签' })
  await keyword.fill('批次-1')
  await keyword.press('Enter')
  await expect.poll(() => batchQueries.at(-1)?.get('label')).toBe('批次-1')
  await expect(batches).toHaveCount(1)
  await expect(first).toContainText('supplier-alpha')
  await expect(first).toContainText('$1.2500')
  const groupedQuery = batchQueries.at(-1)!
  await panel.getByText('金额统计', { exact: true }).click()
  const stats = panel.locator('.key-usage__stats')
  await expect(stats).toBeVisible()
  await expect(stats.getByText('区间消耗（当前筛选）')).toBeVisible()
  await expect(stats.locator('dd')).toHaveText(['3', '$10.0000', '$5.0000', '$1.2500'])

  await first.getByRole('button', { name: '批次备注 · 合作批次-1' }).click()
  const edit = page.getByRole('dialog', { name: '批次备注 · 合作批次-1' })
  const remark = edit.getByRole('textbox', { name: '批次备注' })
  await expect(remark).toHaveValue('上月已对账')
  await remark.fill('  本批完成核对  ')
  await edit.getByRole('button', { name: /保\s*存/ }).click()
  await expect(edit).toBeHidden()
  await expect(first).toContainText('本批完成核对')
  expect(remarkWrites).toEqual([{ batch: 880, remark: '本批完成核对' }])

  await first.locator('.el-table__expand-icon').click()
  await expect(panel.locator('.group-channels').getByRole('cell', { name: maskedKey, exact: true })).toBeVisible()
  expect(channelQueries.at(-1)?.get('supply_id')).toBe('880')
  await first.getByRole('button', { name: '在列表中管理' }).click()
  await expect.poll(() => channelQueries.at(-1)?.get('view')).toBe('flat')
  const flatQuery = channelQueries.at(-1)!
  expect(flatQuery.get('supply_id')).toBe('880')
  for (const filter of ['category_code', 'user_id', 'start_date', 'end_date']) {
    expect(flatQuery.get(filter)).toBe(groupedQuery.get(filter))
  }
  await expect(filters.locator('.batch-filter')).toHaveText('#880 · 合作批次-1')
  const list = panel.locator('.flat-channels')
  await expect(list.getByRole('columnheader', { name: 'Key（脱敏）' })).toBeVisible()
  await expect(list.getByRole('cell', { name: maskedKey, exact: true })).toBeVisible()
  await expect(list.getByRole('cell', { name: '本批完成核对' })).toBeVisible()
  await expect(list.getByRole('cell', { name: 'channel-881', exact: true })).toHaveCount(0)
  await panel.getByRole('button', { name: '导出', exact: true }).click()
  const downloaded = page.waitForEvent('download')
  await page.getByRole('button', { name: /确\s*定/ }).click()
  const file = await downloaded
  expect(file.suggestedFilename()).toBe('密钥管理.xlsx')
  expect(await file.failure()).toBeNull()
})

test('只读权限下小屏仍可查看批次备注，表格在页面内横向滚动', async({ page, context }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await authenticate(context)
  const { remarkWrites } = await mockKeyManagement(page, ['nasub:channels:list'])
  await page.goto('/#' + keysPath)
  const panel = page.locator('.key-management')
  await expect(panel.getByRole('heading', { name: '密钥管理' })).toBeVisible()
  await panel.getByText('分组视图', { exact: true }).click()
  await expect(panel.getByText('上月已对账', { exact: true })).toBeVisible()
  await expect(panel.getByRole('button', { name: /^批次备注 ·/ })).toHaveCount(0)
  await expect(panel.getByRole('button', { name: '同步用量', exact: true })).toHaveCount(0)
  const pageWidth = await page.evaluate(() => document.documentElement.scrollWidth)
  expect(pageWidth).toBeLessThanOrEqual(390)
  await panel.getByRole('button', { name: '在列表中管理', exact: true }).first().click()
  const flat = panel.locator('.flat-channels')
  await expect(flat.getByRole('cell', { name: maskedKey, exact: true })).toBeVisible()
  await expect(flat.getByRole('button', { name: '修改密钥', exact: true })).toHaveCount(0)
  await expect(flat.getByRole('button', { name: '批量停用', exact: true })).toHaveCount(0)
  expect(remarkWrites).toHaveLength(0)
})

test('管理员可同步用量并在脱敏列表打开换密钥弹窗', async({ page, context }) => {
  await page.setViewportSize({ width: 1550, height: 1000 })
  await authenticate(context)
  const { batchQueries } = await mockKeyManagement(page, ['*:*:*'])
  const running = {
    id: 7, state: 'running', pools: 1, pages: 2, done_pages: 0, failed_pages: 0, skipped_pages: 0,
    refreshed: 0, error: '', requested_by_name: 'e2e-admin', started_at: 1780272000, finished_at: 0
  }
  const done = { ...running, state: 'done', done_pages: 2, refreshed: 4, finished_at: 1780272110 }
  let syncStarts = 0
  let completionReads = 0
  await page.route('**/api/v1/nasub/channels/resync', route => {
    if (route.request().method() === 'POST') {
      syncStarts++
      return route.fulfill(json({ code: 200, data: { job: running }}))
    }
    expect(route.request().method()).toBe('GET')
    if (syncStarts > 0) completionReads++
    return route.fulfill(json({ code: 200, data: { job: syncStarts > 0 ? done : null }}))
  })
  const keyWrites: unknown[] = []
  await page.route('**/api/v1/nasub/channels/*/key', route => {
    expect(route.request().method()).toBe('PUT')
    expect(new URL(route.request().url()).pathname).toBe('/api/v1/nasub/channels/10881/key')
    keyWrites.push(route.request().postDataJSON())
    return route.fulfill(json({ code: 200, data: null }))
  })
  await page.goto('/#' + keysPath)
  const panel = page.locator('.key-management')
  await panel.getByText('分组视图', { exact: true }).click()
  await expect(panel.locator('.key-sync-info')).toContainText(/120\s*秒/)
  const sync = panel.getByRole('button', { name: '同步用量', exact: true })
  await sync.click()
  const confirm = page.getByRole('button', { name: '确认同步', exact: true })
  await expect(confirm).toBeVisible()
  expect(syncStarts).toBe(0)
  const initialReads = batchQueries.length
  await confirm.click()
  await expect.poll(() => completionReads, { timeout: 12000 }).toBeGreaterThan(0)
  await expect.poll(() => batchQueries.length).toBeGreaterThan(initialReads)
  await expect(sync).toBeEnabled()
  expect(syncStarts).toBe(1)

  const second = panel.locator('tr.supply-group-row').filter({ has: page.getByRole('cell', { name: '合作批次-2', exact: true }) })
  await second.getByRole('button', { name: '在列表中管理', exact: true }).click()
  const flat = panel.locator('.flat-channels')
  await expect(flat.locator('code')).toHaveText(maskedKey)
  await flat.getByRole('button', { name: '修改密钥', exact: true }).click()
  const changeKey = page.getByRole('dialog', { name: '修改密钥', exact: true })
  const key = changeKey.getByRole('textbox', { name: '新密钥', exact: true })
  await expect(key).toHaveValue('')
  await expect(changeKey).not.toContainText(maskedKey)
  await changeKey.getByRole('button', { name: /取\s*消/ }).click()
  await expect(changeKey).toBeHidden()
  expect(keyWrites).toHaveLength(0)
  await flat.getByRole('button', { name: '修改密钥', exact: true }).click()
  const save = changeKey.getByRole('button', { name: '确认替换' })
  await expect(save).toBeDisabled()
  await key.fill('fixture-replacement')
  await save.click()
  await expect(changeKey).toBeHidden()
  expect(keyWrites).toEqual([{ key: 'fixture-replacement' }])
})

test('密钥管理默认列表展示管理员字段并按筛选执行管理操作', async({ page, context }) => {
  await page.setViewportSize({ width: 2552, height: 1274 })
  await authenticate(context)
  const { channelQueries, tagWrites, boostWrites, deleteCount } = await mockKeyManagement(page, ['*:*:*'])
  const timing = { available: true, interval_seconds: 120, last_sync_at: 1780272000, next_sync_at: 1780272120, requested_at: 0, finished_at: 0 }
  let amountStarts = 0
  let amountCompletions = 0
  await page.route('**/api/v1/nasub/key-management/amount-sync', route => {
    if (route.request().method() === 'POST') {
      amountStarts++
      return route.fulfill(json({ code: 200, data: { ...timing, state: 'queued', requested_at: 1780272020 }}))
    }
    expect(route.request().method()).toBe('GET')
    if (amountStarts > 0) amountCompletions++
    const data = amountStarts > 0
      ? { ...timing, state: 'done', last_sync_at: 1780272030, requested_at: 1780272020, finished_at: 1780272030 }
      : { ...timing, state: 'idle' }
    return route.fulfill(json({ code: 200, data }))
  })
  await page.route('**/api/v1/nasub/channels/resync', route =>
    route.fulfill(json({ code: 200, data: { job: null }})))

  await page.goto('/#' + keysPath)
  const panel = page.locator('.key-management')
  const flat = panel.locator('.flat-channels')
  const first = flat.getByRole('row').filter({ has: page.getByRole('cell', { name: '10880', exact: true }) })
  await expect(first).toBeVisible()
  await expect(panel.locator('tr.supply-group-row')).toHaveCount(0)
  await expect.poll(() => channelQueries.at(-1)?.get('key_management')).toBe('1')
  await expect.poll(() => channelQueries.at(-1)?.get('view')).toBe('flat')
  for (const text of ['合作供应商 A', '子账号 1', '对账标签', '按月结算', 'https://upstream.example.invalid']) {
    await expect(first.getByText(text, { exact: true })).toBeVisible()
  }
  await expect(first.getByText(/^\$?0\.6500$/)).toBeVisible()
  await expect(flat.getByRole('columnheader', { name: '优先调度' })).toBeVisible()
  await expect(first.locator('code')).toHaveText(maskedKey)
  await expect(panel.locator('.key-sync-info')).toContainText(/每\s*2\s*分钟/)
  if (process.env.KEY_SCREENSHOT) await page.screenshot({ path: process.env.KEY_SCREENSHOT })

  await first.getByRole('checkbox').check()
  await flat.getByRole('button', { name: '批量打标签', exact: true }).click()
  const edit = page.getByRole('dialog')
  await edit.getByRole('textbox').fill('重点核对')
  await edit.getByRole('button', { name: /确\s*定/ }).click()
  await expect(first.getByText('重点核对', { exact: true })).toBeVisible()
  expect(tagWrites).toEqual([{ ids: [10880], tag: '重点核对' }])

  await first.locator('.el-switch').click()
  await page.getByRole('dialog').getByRole('button', { name: /确\s*定/ }).click()
  await expect.poll(() => boostWrites).toEqual([{ enabled: true }])
  await expect(first.getByRole('switch')).toBeChecked()
  await first.getByRole('button', { name: '删除', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: /取\s*消/ }).click()
  await expect(first).toBeVisible()
  expect(deleteCount()).toBe(0)

  const filters = panel.locator('.channel-views__filters')
  await filters.locator('.el-select').filter({ hasText: '默认排序' }).click()
  await page.getByRole('option', { name: '消费从高到低', exact: true }).click()
  await expect.poll(() => channelQueries.at(-1)?.get('sort')).toBe('spend_desc')
  await expect(flat.locator('tbody tr').first()).toContainText('channel-881')
  const min = filters.getByPlaceholder('消费门槛', { exact: false })
  await min.fill('2')
  await min.press('Enter')
  await expect.poll(() => channelQueries.at(-1)?.get('min_spend')).toBe('2')
  await expect(first).toHaveCount(0)
  const search = filters.getByPlaceholder(/搜索.*ID.*渠道名.*备注/)
  await search.fill('channel-881')
  await search.press('Enter')
  await expect.poll(() => channelQueries.at(-1)?.get('name')).toBe('channel-881')

  const reads = channelQueries.length
  await panel.getByRole('button', { name: '手动同步金额', exact: true }).click()
  expect(amountStarts).toBe(0)
  await page.getByRole('button', { name: '确认同步', exact: true }).click()
  await expect.poll(() => amountCompletions, { timeout: 12000 }).toBeGreaterThan(0)
  await expect.poll(() => channelQueries.length).toBeGreaterThan(reads)
  expect(amountStarts).toBe(1)
})

test('结算备注、优先级、重定向与停用只提交选中的密钥', async({ page, context }) => {
  await page.setViewportSize({ width: 1680, height: 970 })
  await authenticate(context)
  const { channelQueries } = await mockKeyManagement(page, ['*:*:*'])
  await page.route('**/api/v1/nasub/channels/resync', route => route.fulfill(json({ code: 200, data: { job: null }})))
  const calls: string[] = []
  for (const action of ['key-management/*/settlement-note', 'channels/*/recalculate-priority', 'key-management/*/redirects', 'channels/*/status']) {
    await page.route('**/api/v1/nasub/' + action, route => {
      expect(route.request().method()).toBe('POST')
      if (action.endsWith('status')) expect(route.request().postDataJSON()).toEqual({ status: 2 })
      if (action.endsWith('settlement-note')) expect(route.request().postDataJSON()).toEqual({ settlement_note: '每月汇总结算' })
      calls.push(new URL(route.request().url()).pathname)
      return route.fulfill(json({ code: 200, data: { all_synced: true }}))
    })
  }
  await page.goto('/#' + keysPath)
  const panel = page.locator('.key-management')
  const row = panel.getByRole('row').filter({ has: page.getByRole('cell', { name: '10880', exact: true }) })
  await expect(row.locator('.pill.blue')).toHaveText('3')
  await expect(panel.getByRole('button', { name: '批量复制密钥' })).toBeDisabled()
  await expect(panel.getByRole('button', { name: '补传到腾讯' })).toBeDisabled()
  await expect(panel.getByRole('button', { name: '孤儿治理' })).toBeVisible()
  await row.getByRole('button', { name: '更多' }).click()
  await page.getByRole('menuitem', { name: '结算备注' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByRole('textbox')).toHaveValue('按月结算')
  await dialog.getByRole('textbox').fill('每月汇总结算')
  await dialog.getByRole('button', { name: /确\s*定/ }).click()
  await expect.poll(() => calls.length).toBe(1)
  for (const action of ['重算并同步优先级', '重置并同步重定向', '批量停用']) {
    await row.getByRole('checkbox').check()
    const reads = channelQueries.length
    await panel.getByRole('button', { name: action, exact: true }).click()
    await expect(dialog).toContainText('10880')
    await expect(dialog).not.toContainText('10881')
    await dialog.getByRole('button', { name: /确\s*定/ }).click()
    await expect.poll(() => channelQueries.length).toBeGreaterThan(reads)
    await expect(row.getByRole('checkbox')).not.toBeChecked()
  }
  expect(calls).toEqual([
    '/api/v1/nasub/key-management/10880/settlement-note', '/api/v1/nasub/channels/10880/recalculate-priority',
    '/api/v1/nasub/key-management/10880/redirects', '/api/v1/nasub/channels/10880/status'
  ])
})
