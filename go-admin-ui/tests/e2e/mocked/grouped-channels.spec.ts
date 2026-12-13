import { expect, test, type Locator, type Page } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'
import { json } from './support/crud'
import { mockUploadTasks } from './support/uploadTasks'

const admin = { path: '/nasub/admin/channels', component: '/nasub/admin/channels/index', menuName: 'NaSubAdminChannels', title: '渠道管理' }
const portal = { path: '/portal/channels', component: '/nasub/portal/channels/index', menuName: 'NaSubPortalChannels', title: '我的渠道' }
const formats = [
  { category_code: 'azure_claude', category_name: 'Azure Claude', platform_code: 'azure', platform_name: 'Azure' },
  { category_code: 'azure_gpt', category_name: 'Azure GPT', category_display_name: 'Azure GPT（内部）', platform_code: 'azure', platform_name: 'Azure' }
]
const selectedModels = [
  'international-partner/claude-sonnet-extended-context-version-20261211',
  'claude-haiku', 'claude-opus', 'claude-sonnet'
]
const modelScopes = [
  {},
  { model_scope: 'all', deployment_regions: ['westus'], synced_models: 'live-a,live-b' },
  { model_scope: 'selected', selected_models: selectedModels, supply_config: { models: 'batch-model' }, synced_models: 'live-model' },
  { model_scope: 'selected', supply_config: { models: 'only-this-model' }}
]

async function expectCenteredInCell(items: Locator, asGroup = false) {
  const offsets = await items.evaluateAll((nodes, group) => {
    if (!nodes.length) return []
    const cell = nodes[0].closest('td')!.getBoundingClientRect()
    const bounds = nodes.map(node => node.getBoundingClientRect())
    const middle = cell.left + cell.width / 2
    if (group) return [(bounds[0].left + bounds[bounds.length - 1].right) / 2 - middle]
    return bounds.map(box => (box.left + box.right) / 2 - middle)
  }, asGroup)
  expect(offsets.length).toBeGreaterThan(0)
  for (const offset of offsets) expect(Math.abs(offset)).toBeLessThan(1)
}

async function mockGroups(page: Page, menu: typeof admin, role = menu === portal ? 'nasub_portal' : 'admin') {
  await installApiMocks(page)
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: [{
    path: '/nasub-navigation', component: 'Layout', menuName: 'NaSubNav', title: '渠道', visible: '0',
    children: [{ ...menu, visible: '0' }]
  }] })))
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
    ...userInfo, data: { ...userInfo.data, roles: [role], permissions: ['nasub:channels:list'] }
  })))
  const batches = [881, 882].map((id, i) => ({
    ...formats[i],
    id, label: 'shared-group-label', type: 1, status: 1, key_count: 11, current_key_count: 11, channels: 11, used: 85, period_used_dollar: 3.7,
    models: `test-model-${id}`, status_counts: { 1: 9, 2: 1, 3: 1 }, latest_upload: { submitted: 14, added: 11, skipped: 2, failed: 1 }
  }))
  const supplyQueries: URLSearchParams[] = []
  const channelQueries: URLSearchParams[] = []
  const rows = batches.flatMap(batch => Array.from({ length: 11 }, (_, i) => ({
    id: (batch.id === 882 ? 10001 : 20001) + i, newapi_channel_id: 4321 + i,
    name: `channel-${batch.id}-${i + 1}`, supply_id: batch.id, label: batch.label,
    category_code: batch.category_code, category_name: batch.category_name, category_display_name: batch.category_display_name,
    platform_name: batch.platform_name, platform_code: batch.platform_code,
    type: 1, status: i < 9 ? 1 : i === 9 ? 2 : 3, push_state: 'done', group: 'upstream-vip', created_time: 1780272000,
    owner: { user_id: 45, username: 'supplier-demo' }, placements: [], masked_key: '••••ABCD',
    used_dollar: i === 0 ? 35 : 5, period_used_dollar: 0.1234, edit_setting: { rpm_limit: 60 },
    ...modelScopes[i],
    ...(batch.id === 882 && i === 0 ? {
      priority: 12, deployment_regions: ['eastus', 'westus'], synced_models: 'test-model-live',
      platform_managed: true, other_info: JSON.stringify({ supplier_publication: { state: 'config_invalid' }})
    } : {})
  })))
  await page.route('**/api/v1/nasub/supplies?*', route => {
    const params = new URL(route.request().url()).searchParams
    supplyQueries.push(params)
    const items = batches.filter(row =>
      (!params.has('supply_id') || row.id === Number(params.get('supply_id'))) &&
      (!params.has('category_code') || row.category_code === params.get('category_code'))
    )
    const summary = {
      channel_count: items.length * 11, total_used_dollar: items.length * 85, month_used_dollar: items.length * 40,
      category_spend: { total_dollar: 12.3456, by_category: { azure_claude: 10, azure_gpt: 2.3456 }}
    }
    return route.fulfill(json({ code: 200, data: { list: items, count: items.length, summary }}))
  })
  await page.route('**/api/v1/nasub/channels?*', route => {
    const params = new URL(route.request().url()).searchParams
    if (params.get('key_formats') === '1') {
      const options = formats.map(format => ({ code: format.category_code, name: format.category_name, display_name: format.category_display_name }))
      return route.fulfill(json({ code: 200, data: { formats: options }}))
    }
    channelQueries.push(params)
    const keyword = params.get('name') || ''
    const filtered = rows.filter(row =>
      (!params.has('supply_id') || row.supply_id === Number(params.get('supply_id'))) &&
      (!params.has('category_code') || row.category_code === params.get('category_code')) &&
      (!params.has('status') || row.status === Number(params.get('status'))) &&
      (!params.has('label') || row.label === params.get('label')) &&
      (!keyword || String(row.id) === keyword || row.name.includes(keyword) || row.label.includes(keyword))
    )
    const pageSize = Number(params.get('pageSize')) || 10
    const start = ((Number(params.get('pageIndex')) || 1) - 1) * pageSize
    const usage = {
      count: filtered.length, used_dollar: filtered.reduce((sum, row) => sum + row.used_dollar, 0), month_used_dollar: filtered.length,
      category_spend: params.get('start_date')?.endsWith('-05')
        ? { total_dollar: 3.9001, by_category: { azure_claude: 0.789, azure_gpt: 0.1111, retired: 3 }}
        : { total_dollar: 4.5, by_category: { azure_claude: 4.5 }}
    }
    return route.fulfill(json({ code: 200, data: { list: filtered.slice(start, start + pageSize), count: filtered.length, usage, labels: ['shared-group-label'] }}))
  })
  return { supplyQueries, channelQueries, rows }
}

for (const menu of [admin, portal]) {
  test(`${menu.title} 切换官方直测后按指定模型和内容发送，分别显示不可检测和成功耗时`, async({ page, context }) => {
    await authenticate(context)
    const { rows } = await mockGroups(page, menu)
    Object.assign(rows.find(row => row.id === 10001)!, { models: 'model-a,model-b' })

    const newApiCalls: unknown[] = []
    const directCalls: unknown[] = []
    await page.route('**/api/v1/nasub/channels/10001/test', route => {
      newApiCalls.push(route.request().postDataJSON())
      return route.fulfill(json({ code: 200, data: { success: true, message: '', time: 0.45 }}))
    })
    const noProxy = '此渠道没有可用代理'
    await page.route('**/api/v1/nasub/channels/10001/test-direct', route => {
      directCalls.push(route.request().postDataJSON())
      const result = directCalls.length === 1
        ? { status: 'unavailable', ok: false, secs: 0, msg: noProxy }
        : { status: 'success', ok: true, secs: 1.25 }
      return route.fulfill(json({ code: 200, data: { results: [{ ...result, model: 'model-b' }] }}))
    })

    await page.goto('/#' + menu.path + '?keyword=10001')
    const channel = page.getByRole('row').filter({ has: page.getByRole('cell', { name: '10001', exact: true }) })
    await channel.getByRole('button', { name: '测试', exact: true }).click()
    const dialog = page.getByRole('dialog')
    await expect(dialog.getByRole('radio', { name: /经 New API/ })).toBeChecked()
    const modelRow = dialog.getByRole('row').filter({ has: page.getByRole('cell', { name: 'model-a', exact: true }) })
    await modelRow.getByRole('button', { name: '测试', exact: true }).click()
    await expect(modelRow).toContainText('450ms')
    expect(newApiCalls).toEqual([{ model: 'model-a' }])

    await dialog.getByText('直接测官方（经代理）', { exact: true }).click()
    await expect(dialog.getByRole('radio', { name: /直接测官方/ })).toBeChecked()
    const direct = dialog.locator('.direct-test')
    await direct.getByRole('combobox', { name: '渠道模型' }).click()
    await page.getByRole('option', { name: 'model-b', exact: true }).click()
    const message = '你好，请简短回复。'
    await direct.getByRole('textbox', { name: '自定义发送内容' }).fill(message)
    expect(directCalls).toHaveLength(0)

    const send = direct.getByRole('button', { name: '测试该模型' })
    const status = direct.getByRole('status')
    await send.click()
    await expect(status).toContainText('暂时无法检测')
    await expect(status).toContainText(noProxy)
    const payload = { mode: 'channel', model: 'model-b', content: message }
    expect(directCalls).toEqual([payload])
    await send.click()
    await expect(status).toContainText('成功')
    await expect(status).toContainText('1.25s')
    expect(directCalls).toEqual([payload, payload])
    expect(newApiCalls).toHaveLength(1)
  })

  test(`${menu.title} AWS 批次操作只显示在列表中管理，普通上传独立打开`, async({ page, context }) => {
    await authenticate(context)
    await mockGroups(page, menu)
    const isPortal = menu === portal
    const uploadPath = isPortal ? '/portal/upload' : '/nasub/admin/upload'
    const upload = {
      path: uploadPath, menuName: isPortal ? 'NaSubPortalUpload' : 'NaSubAdminUpload', title: '上传密钥',
      component: isPortal ? '/nasub/portal/upload/index' : '/nasub/admin/upload/index', visible: '0'
    }
    await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: [{
      path: '/nasub-navigation', component: 'Layout', menuName: 'NaSubNav', title: '渠道', visible: '0',
      children: [{ ...menu, visible: '0' }, upload]
    }] })))
    await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
      ...userInfo, data: { ...userInfo.data, roles: [isPortal ? 'nasub_portal' : 'admin'], permissions: ['nasub:channels:list', 'nasub:channels:add'] }
    })))
    const batches = [701, 702].map((id, index) => ({
      id, label: `bedrock-${id}`, type: 33, category_code: 'aws_bedrock', mode: index === 0 ? 'single' : 'multi_to_single', models: 'original-model', channels: 1
    }))
    await page.route('**/api/v1/nasub/supplies?*', route => route.fulfill(json({ code: 200, data: { list: batches, count: 2 }})))
    await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({ code: 200, data: [{
      id: 2, code: 'aws', name: 'AWS', categories: [{ code: 'aws_bedrock', name: 'Bedrock', channel_type: 33, upload_supported: true }]
    }] })))
    await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({ code: 200, data: [{ type: 33, models: 'original-model' }] })))
    const { uploads } = await mockUploadTasks(page)
    await page.goto('/#' + menu.path)
    const key = page.getByLabel('密钥列表（每行一个）', { exact: true })
    const submit = page.locator('.submit-row .el-button--primary')
    for (const batch of batches) {
      const actions = page.getByRole('row').filter({ hasText: batch.label }).getByRole('cell').last()
      await expect(actions.getByRole('button')).toHaveText(['在列表中管理'])
    }
    await page.getByRole('button', { name: '上传密钥', exact: true }).click()
    await expect(page.locator('.retry-banner')).toHaveCount(0)
    await expect(key).toHaveValue('')
    await key.fill('example-access|example-secret')
    await submit.click()
    await expect.poll(() => uploads.length).toBe(1)
    expect(uploads[0]).not.toHaveProperty('retry_of_supply')
    expect(uploads[0]).toMatchObject({ category_code: 'aws_bedrock', mode: 'batch' })
  })

  test(`${menu.title} 展开指定批次并在列表中管理同名批次`, async({ page, context }) => {
    await authenticate(context)
    const { supplyQueries, channelQueries } = await mockGroups(page, menu)
    await page.goto('/#' + menu.path)
    await page.getByText('分组视图', { exact: true }).click()
    const sameLabelBatches = page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'shared-group-label', exact: true }) })
    await expect(sameLabelBatches).toHaveCount(2)
    const batch = sameLabelBatches.nth(1)
    await expect(page.locator('.channel-views__stats dd')).toHaveText(['22', '$170.0000', '$80.0000'])
    await expect(batch).toContainText('9 启用')
    await expect(batch).toContainText('2 停用')
    await expect(batch).toContainText('$3.7000')
    expect(channelQueries).toHaveLength(0)
    await batch.locator('.el-table__expand-icon').click()
    const details = page.locator('.group-channels')
    await expect(details.getByRole('cell', { name: '10001', exact: true })).toBeVisible()
    const firstDetail = details.getByRole('row').filter({ has: page.getByRole('cell', { name: '10001', exact: true }) })
    const groupedName = firstDetail.getByRole('cell', { name: 'channel-882-1', exact: true })
    await expect(groupedName.locator('button, a, [role="button"]')).toHaveCount(0)
    await firstDetail.getByText('channel-882-1', { exact: true }).click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(firstDetail.getByRole('cell', { name: 'Azure GPT（内部）', exact: true })).toBeVisible()
    await expect(firstDetail.getByRole('cell', { name: formats[1].platform_name, exact: true })).toBeVisible()
    await expect(details.getByRole('cell', { name: '$0.1234', exact: true }).first()).toBeVisible()
    await expect(details.getByRole('cell', { name: '••••ABCD', exact: true }).first()).toBeVisible()
    await details.locator('.btn-next').click()
    await expect(details.getByRole('cell', { name: '10011', exact: true })).toBeVisible()
    expect(channelQueries.at(-1)?.get('supply_id')).toBe('882')
    expect(channelQueries.at(-1)?.get('start_date')).toBe(supplyQueries.at(-1)?.get('start_date'))
    await batch.getByRole('button', { name: '在列表中管理' }).click()
    await expect.poll(() => channelQueries.at(-1)?.get('view')).toBe('flat')
    expect(channelQueries.at(-1)?.get('supply_id')).toBe('882')
    expect(channelQueries.at(-1)?.get('pageIndex')).toBe('1')
    await expect(page.locator('.group-table')).toHaveCount(0)
    const firstRow = page.getByRole('row').filter({ has: page.getByRole('cell', { name: '10001', exact: true }) })
    await expect(firstRow).toContainText('channel-882-1')
    await expect(firstRow.getByRole('cell', { name: 'Azure GPT（内部）', exact: true })).toBeVisible()
    await expect(firstRow.getByRole('cell', { name: formats[1].platform_name, exact: true })).toBeVisible()
    await expect(firstRow).not.toContainText('upstream-vip')
    for (const label of ['优先级', '状态', '上线区域 / 模型', '操作']) {
      await expect(page.getByRole('columnheader', { name: label, exact: true })).toHaveCSS('text-align', 'center')
    }
    await expect(firstRow.getByRole('cell', { name: '12', exact: true })).toHaveCSS('text-align', 'center')
    const statusTags = firstRow.locator('.status-col .el-tag')
    await expect(statusTags).toHaveText(['已启用', '平台管控', '上架配置不完整'])
    const boxes = await statusTags.evaluateAll(tags => tags.map(tag => tag.getBoundingClientRect().toJSON()))
    for (let i = 1; i < boxes.length; i++) {
      expect(boxes[i].top).toBeGreaterThanOrEqual(boxes[i - 1].bottom)
    }
    await expectCenteredInCell(statusTags)
    await expectCenteredInCell(firstRow.locator('.actions-col button'), true)
    const deployment = firstRow.getByRole('cell').filter({ hasText: 'eastus, westus' })
    await expect(deployment).toContainText('test-model-live')
    await expect(page.getByText('channel-881-1', { exact: true })).toHaveCount(0)
    await expect(page.locator('.channel-views__stats dd')).toHaveText(['11', '$85.0000', '$11.0000'])
    const channelReads = channelQueries.length
    const batchReads = supplyQueries.length
    for (const text of ['10001', 'channel-882-1', 'shared-group-label']) {
      const cell = firstRow.getByRole('cell', { name: text, exact: true })
      await expect(cell.locator('button, a, [role="button"]')).toHaveCount(0)
      await firstRow.getByText(text, { exact: true }).click()
      await expect(page.getByRole('dialog')).toHaveCount(0)
    }
    expect(channelQueries).toHaveLength(channelReads)
    expect(supplyQueries).toHaveLength(batchReads)
  })

  test(`${menu.title} 全量模型显示 ALL，指定模型可逐项查看`, async({ page, context }) => {
    await authenticate(context)
    const { rows } = await mockGroups(page, menu)
    Object.assign(rows.find(row => row.id === 10006)!, {
      type: 33, category_code: 'aws_bedrock', category_name: 'Bedrock', category_display_name: '',
      platform_code: 'aws', platform_name: 'AWS',
      aws_verified_models_by_bucket: { eu: ['eu-model'], us: ['model-a', 'model-b'] }
    })
    await page.goto('/#' + menu.path + '?keyword=channel-882')
    const modelsOf = (id: string) => page.getByRole('row')
      .filter({ has: page.getByRole('cell', { name: id, exact: true }) }).locator('.deployment')

    const all = modelsOf('10002')
    await expect(all.getByText('ALL', { exact: true })).toBeVisible()
    await expect(all).toContainText('westus')
    await expectCenteredInCell(all.locator('.regions, .model-all'))
    await expect(all).not.toContainText('live-a')
    await expect(all.getByRole('button')).toHaveCount(0)

    const selected = modelsOf('10003')
    const chips = selected.getByRole('listitem')
    const toggle = selected.getByRole('button')
    await expect(chips).toHaveText(selectedModels.slice(0, 2))
    await expect(toggle).toHaveText('+2')
    await expect(toggle).toHaveAttribute('aria-expanded', 'false')
    await toggle.focus()
    await toggle.press('Enter')
    await expect(toggle).toHaveAttribute('aria-expanded', 'true')
    await expect(chips).toHaveText(selectedModels)
    await expectCenteredInCell(chips)
    await expectCenteredInCell(toggle)
    const longNameFits = await chips.first().evaluate(chip => chip.scrollWidth <= chip.clientWidth + 1)
    expect(longNameFits).toBe(true)
    await expect(selected.locator('[title]')).toHaveCount(0)
    await toggle.click()
    await expect(chips).toHaveText(selectedModels.slice(0, 2))
    await expect(modelsOf('10004').getByRole('listitem')).toHaveText(['only-this-model'])
    await expect(modelsOf('10004').getByRole('button')).toHaveCount(0)
    await expect(modelsOf('10005')).toHaveText('—')
    const verified = modelsOf('10006')
    const buckets = verified.getByRole('button')
    await expect(buckets).toHaveText(['us(2)', 'eu(1)'])
    const boxes = await buckets.evaluateAll(buttons => buttons.map(button => button.getBoundingClientRect().top))
    expect(boxes[0]).toBe(boxes[1])
    await buckets.first().press('Enter')
    await expect(verified.getByRole('listitem')).toHaveText(['model-a', 'model-b'])
    await buckets.last().press('Space')
    await expect(verified.getByRole('listitem')).toHaveText(['eu-model'])
    await buckets.last().press('Space')
    await expect(verified.getByRole('listitem')).toHaveCount(0)
  })
}

test('分类下拉框可对比全部分类的区间消耗，切换视图或日期后更新金额', async({ page, context }) => {
  await authenticate(context)
  const { supplyQueries, channelQueries } = await mockGroups(page, admin)
  await page.goto('/#' + admin.path)
  const filters = page.locator('.channel-views__filters')
  const option = (label: string) => page.getByRole('option').filter({ hasText: label })
  const checkSpend = async(total: string, claude: string, gpt: string) => {
    await filters.locator('.el-select').first().click()
    await expect(option('全部分类').locator('.category-row > span:last-child')).toHaveText(total)
    await expect(option('Azure Claude').locator('.category-row > span:last-child')).toHaveText(claude)
    await expect(option('Azure GPT（内部）').locator('.category-row > span:last-child')).toHaveText(gpt)
  }

  await checkSpend('$12.35', '$10.00', '$2.35')
  await option('Azure GPT（内部）').click()
  await expect.poll(() => supplyQueries.at(-1)?.get('category_code')).toBe('azure_gpt')
  await expect(page.locator('tr.supply-group-row')).toHaveCount(1)
  await checkSpend('$12.35', '$10.00', '$2.35')
  await option('全部分类').click()
  await expect.poll(() => supplyQueries.at(-1)?.has('category_code')).toBe(false)
  await expect(page.locator('tr.supply-group-row')).toHaveCount(2)

  await page.getByText('列表视图', { exact: true }).click()
  await expect.poll(() => channelQueries.at(-1)?.get('view')).toBe('flat')
  await checkSpend('$4.50', '$4.50', '$0.00')
  await page.keyboard.press('Escape')
  await filters.getByPlaceholder('开始日期').click()
  const days = page.locator('.el-date-range-picker__content.is-left:visible td.available:not(.prev-month):not(.next-month)')
  await days.nth(4).click()
  await days.nth(6).click()
  await expect.poll(() => channelQueries.at(-1)?.get('end_date')).toMatch(/-07$/)
  await checkSpend('$3.90', '$0.79', '$0.11')
  await expect(page.locator('.el-select-dropdown__footer').filter({ hasText: '其他分类' }).locator('.category-row > span:last-child')).toHaveText('$3.00')
})

test('分类和日期范围更新批次查询，展开后使用同一区间', async({ page, context }) => {
  await authenticate(context)
  const { supplyQueries, channelQueries } = await mockGroups(page, admin)
  await page.goto('/#' + admin.path)
  const filters = page.locator('.channel-views__filters')
  await filters.locator('.el-select').click()
  await page.getByRole('option', { name: 'Azure GPT（内部）' }).click()
  await expect.poll(() => supplyQueries.at(-1)?.get('category_code')).toBe(formats[1].category_code)
  await expect(page.locator('.channel-views__stats dd')).toHaveText(['11', '$85.0000', '$40.0000'])
  await expect(page.locator('tr.supply-group-row')).toHaveCount(1)
  await filters.getByPlaceholder('开始日期').click()
  const calendar = page.locator('.el-date-range-picker__content.is-left:visible .el-date-table')
  const dates = calendar.locator('td.available:not(.prev-month):not(.next-month)')
  await dates.nth(4).click()
  await dates.nth(6).click()
  await expect.poll(() => supplyQueries.at(-1)?.get('start_date')).toMatch(/-05$/)
  await expect.poll(() => supplyQueries.at(-1)?.get('end_date')).toMatch(/-07$/)
  await page.getByRole('row').filter({ has: page.getByRole('cell', { name: 'shared-group-label', exact: true }) }).locator('.el-table__expand-icon').click()
  await expect.poll(() => channelQueries.at(-1)?.get('supply_id')).toBe('882')
  await expect.poll(() => channelQueries.at(-1)?.get('start_date')).toBe(supplyQueries.at(-1)?.get('start_date'))
  await expect.poll(() => channelQueries.at(-1)?.get('end_date')).toBe(supplyQueries.at(-1)?.get('end_date'))
  await page.getByText('列表视图', { exact: true }).click()
  await expect.poll(() => channelQueries.at(-1)?.get('view')).toBe('flat')
  expect(channelQueries.at(-1)?.get('category_code')).toBe(formats[1].category_code)
  await expect(page.locator('.channel-views__stats dd')).toHaveText(['11', '$85.0000', '$11.0000'])
  await filters.locator('.el-select').filter({ hasText: 'Azure GPT（内部）' }).click()
  await page.getByRole('option', { name: formats[0].category_name }).click()
  await expect.poll(() => channelQueries.at(-1)?.get('category_code')).toBe(formats[0].category_code)
  const claude = page.getByRole('row').filter({ has: page.getByRole('cell', { name: '20001', exact: true }) })
  await expect(claude.getByRole('cell', { name: formats[0].category_name, exact: true })).toBeVisible()
  await expect(claude.getByRole('cell', { name: formats[0].platform_name, exact: true })).toBeVisible()
  await expect(claude).not.toContainText('upstream-vip')
})

test('渠道列表按分类、状态、标签和本系统 ID 联合筛选，日期随查询传递', async({ page, context }) => {
  await authenticate(context)
  const { channelQueries } = await mockGroups(page, portal)
  await page.goto('/#' + portal.path)
  await page.getByText('列表视图', { exact: true }).click()
  const filters = page.locator('.channel-views__filters')
  await expect(page.locator('.channel-views__stats dd')).toHaveText(['22', '$170.0000', '$22.0000'])
  await filters.getByPlaceholder('开始日期').click()
  const days = page.locator('.el-date-range-picker__content.is-left:visible td.available:not(.prev-month):not(.next-month)')
  await days.nth(4).click()
  await days.nth(6).click()
  await filters.locator('.el-select').filter({ hasText: '全部分类' }).click()
  await page.getByRole('option', { name: 'Azure GPT（内部）' }).click()
  await filters.locator('.el-select').filter({ hasText: '全部状态' }).click()
  await page.getByRole('option', { name: /^(已停用|停用|已禁用)$/ }).click()
  await filters.locator('.el-select').filter({ hasText: '全部标签' }).click()
  await page.getByRole('option', { name: 'shared-group-label', exact: true }).click()
  const search = filters.getByPlaceholder(/搜索.*ID/)
  await search.fill('10010')
  await search.press('Enter')
  await expect(page.locator('.channel-views__stats dd')).toHaveText(['1', '$5.0000', '$1.0000'])
  const query = channelQueries.at(-1)!
  expect(Object.fromEntries(query)).toMatchObject({ view: 'flat', category_code: formats[1].category_code, status: '2', label: 'shared-group-label', name: '10010', pageIndex: '1' })
  expect(query.get('start_date')).toMatch(/-05$/)
  expect(query.get('end_date')).toMatch(/-07$/)
  const result = page.getByRole('row').filter({ hasText: 'channel-882-10' })
  await expect(result).toHaveCount(1)
  await expect(result).toContainText('••••ABCD')
  await expect(result).toContainText('$0.1234')
})

test('窄屏通过关键词直达渠道列表，只读角色可以查看消耗', async({ page, context }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await authenticate(context)
  const { channelQueries } = await mockGroups(page, admin, 'nasub_auditor')
  await page.goto('/#' + admin.path + '?keyword=10001')
  await expect.poll(() => channelQueries.at(-1)?.get('name')).toBe('10001')
  await expect(page.locator('.channel-views__stats dd')).toHaveText(['1', '$35.0000', '$1.0000'])
  await expect(page.getByText('channel-882-1', { exact: true }).first()).toBeAttached()
  await expect(page.getByRole('button', { name: /^(测试|启用|停用)$/ })).toHaveCount(0)
  const overflows = await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth + 1)
  expect(overflows).toBe(false)
})

test('管理端批量停用只提交选中且已启用的本地渠道', async({ page, context }) => {
  await authenticate(context)
  const { channelQueries } = await mockGroups(page, admin)
  const updates: { id: number; status: number }[] = []
  await page.route('**/api/v1/nasub/channels/*/status', route => {
    const { status } = route.request().postDataJSON()
    const id = Number(new URL(route.request().url()).pathname.split('/').at(-2))
    updates.push({ id, status })
    return route.fulfill(json({ code: 200, data: {}}))
  })
  await page.goto('/#' + admin.path)
  await page.getByText('列表视图', { exact: true }).click()
  const disable = page.getByRole('button', { name: '批量停用' })
  const selectAll = page.getByRole('checkbox', { name: '全选', exact: true })
  const checkedChannels = page.getByRole('checkbox', { name: /^选择渠道 \d+$/, checked: true })
  await expect(disable).toBeDisabled()
  await page.getByRole('checkbox', { name: '选择渠道 20001', exact: true }).press('Space')
  await expect(selectAll).toBeChecked({ indeterminate: true })
  await expect(checkedChannels).toHaveCount(1)
  await selectAll.press('Space')
  await expect(selectAll).toBeChecked()
  await expect(checkedChannels).toHaveCount(10)
  await selectAll.press('Space')
  await expect(selectAll).not.toBeChecked()
  await expect(checkedChannels).toHaveCount(0)
  await expect(disable).toBeDisabled()
  for (const id of [20001, 20010]) {
    await page.getByRole('checkbox', { name: `选择渠道 ${id}`, exact: true }).check()
  }
  const reads = channelQueries.length
  await disable.click()
  await expect.poll(() => channelQueries.length).toBeGreaterThan(reads)
  expect(updates).toEqual([{ id: 20001, status: 2 }])
  await expect(disable).toBeDisabled()
})
