import { expect, test } from '@playwright/test'
import { authenticate, installApiMocks } from './fixtures'
import { mockCrud } from './support/crud'

const auditPath = '/#/nasub/admin/auditlogs'
test.use({ timezoneId: 'Asia/Shanghai' })

test.beforeEach(async({ context }) => {
  await authenticate(context)
})

test('renders UTC writes in Shanghai time, requests Unix seconds and expands inline', async({ page }) => {
  const { calls } = await installApiMocks(page)
  const now = new Date('2026-05-01T10:10:00Z')
  await page.clock.setFixedTime(now)
  await page.goto(auditPath)

  const table = page.locator('.audit-logs .el-table')
  await expect(table.locator('thead th .cell').filter({ hasText: /\S/ }))
    .toHaveText(['时间', '账号', '角色标识符', 'IP', '方法', '接口', '状态'])
  const row = table.locator('.el-table__row')
  await expect(row.locator('td:not(:first-child) .cell'))
    .toHaveText(['2026/05/01 18:00:00', 'admin', '超级管理员', '192.0.2.10', 'POST', /上传密钥\s*\/api\/v1\/nasub\/channels/, '201'])
  const end = now.getTime() / 1000
  expect(Object.fromEntries(new URLSearchParams(calls.auditLogs.listQueries[0]))).toMatchObject({
    start: String(end - 86400), end: String(end), writes_only: '1', pageIndex: '1', pageSize: '20'
  })

  const expand = row.locator('.el-table__expand-icon')
  const detail = table.locator('.audit-detail')
  await expand.click()
  await expect(detail).toContainText('region=west')
  await expand.click()
  await expect(detail).toBeHidden()
})

test('shows only the role tag for each account, including custom and legacy roles', async({ page }) => {
  await installApiMocks(page)
  const custom = 'nasub_custom_0123456789abcdef0123456789abcdef'
  const keys = ['ops', 'nasub_portal', 'nasub_portal_sub', 'nasub_portal_master', custom, 'anonymous']
  await mockCrud(page, {
    base: 'nasub/auditlogs', idKey: 'id',
    rows: keys.map((role, i) => ({
      id: i + 1, action: 'channel.status', actor_id: i + 1, actor_name: 'actor-' + i,
      created_at: '2026-05-01T10:00:00Z', success: true,
      role_name: role === custom ? '账单审核员' : undefined,
      detail: { role }
    }))
  })
  await page.goto(auditPath)
  const roles = page.locator('.audit-logs .cell:has(.el-tag.role-cell)')
  await expect(roles).toHaveText(['运营管理员', '供应商', '子账户', '供应商', '账单审核员', '未认证'])
  expect(await roles.evaluateAll(cells => cells.every(cell => cell.scrollWidth <= cell.clientWidth))).toBe(true)
})

test('distinguishes submission, replay and completion on the same endpoint', async({ page }) => {
  await installApiMocks(page)
  const request = {
    actor_id: 1, actor_name: 'admin', created_at: '2026-05-01T10:00:00Z', success: true,
    target: 'upload_job', target_id: '42'
  }
  const detail = { job_id: 42, http_route: '/api/v1/nasub/channels', http_method: 'POST', http_status: 200 }
  await mockCrud(page, {
    base: 'nasub/auditlogs', idKey: 'id',
    rows: [
      { ...request, id: 1, action: 'channel.upload_submit', detail: { ...detail, key_count: 3, retry: true }},
      { ...request, id: 2, action: 'channel.upload_replay', detail },
      { ...request, id: 3, action: 'channel.create', target: 'channel', detail },
      { ...request, id: 4, action: 'http.post', target: 'route', detail }
    ]
  })
  await page.goto(auditPath)
  const rows = page.locator('.audit-logs .el-table__row')
  await expect(rows.locator('.route-action')).toHaveText(['提交上传任务', '复用上传回执', '上传结果'])
  await expect(rows.locator('code')).toHaveText(Array(4).fill(detail.http_route))
  await expect(rows.last()).not.toContainText('http.post')
  await rows.first().locator('.el-table__expand-icon').click()
  const expanded = page.locator('.audit-detail')
  await expect(expanded).toContainText('上传任务 #42')
  await expect(expanded.locator('.el-descriptions__label')).toContainText(['任务 ID', '密钥数量', '是否重试'])
})

test('summarizes scheduled writes without attributing them to an HTTP request', async({ page }) => {
  await installApiMocks(page)
  const system = { actor_id: 0, actor_name: 'system', success: true, created_at: '2026-05-01T10:00:00Z' }
  await mockCrud(page, {
    base: 'nasub/auditlogs', idKey: 'id',
    rows: [
      { ...system, id: 1, action: 'request_log.import', target: 'pool', target_id: '8', detail: { rows_imported: 45 }},
      { ...system, id: 2, action: 'proxy_pool.status', target: 'proxy', target_id: '5', detail: { from_status: 1, to_status: 2 }},
      { ...system, id: 3, action: 'bill.freeze', target: 'settle_bill', detail: { bills_frozen: 4 }},
      { ...system, id: 4, action: 'audit.purge', target: 'audit_log', detail: { rows_deleted: 10 }},
      { ...system, id: 5, action: 'request_log.purge', target: 'request_log', detail: { partitions_dropped: 1 }}
    ]
  })
  await page.goto(auditPath)
  const rows = page.locator('.audit-logs .el-table__row')
  await expect(rows.locator('td:nth-child(7) .cell'))
    .toHaveText(['导入请求日志', '代理状态变更', '冻结每日账单', '清理过期操作日志', '清理过期请求日志'])
  await rows.first().locator('.el-table__expand-icon').click()
  await expect(page.locator('.audit-detail')).toContainText(/新增记录数\s*45/)
})

test('shows recorded outcomes and distinguishes historical references from request snapshots', async({ page }) => {
  await installApiMocks(page)
  await mockCrud(page, {
    base: 'nasub/auditlogs', idKey: 'id',
    rows: [{
      id: 2, actor_id: 7, actor_name: 'vendor', action: 'channel.create',
      target: 'channel', target_id: '5', success: false, created_at: '2026-05-01T08:27:00+08:00',
      detail: { role: 'nasub_portal', type: 1 },
      reference_method: 'POST', reference_route: '/api/v1/nasub/channels'
    }, {
      id: 1, actor_id: 1, actor_name: 'admin', action: 'pool.update',
      target: 'pool', target_id: '1', success: true, created_at: '2026-05-01T08:26:00+08:00',
      detail: null, current_role: 'admin', reference_method: 'PUT', reference_route: '/api/v1/nasub/pools/:id'
    }, {
      id: 3, actor_id: 0, actor_name: 'system', action: 'channel.sync',
      target: 'channel', target_id: '1', success: true, created_at: '2026-05-01T08:25:00+08:00',
      detail: null
    }]
  })
  await page.goto(auditPath)
  const row = page.locator('.audit-logs .el-table__row')
  await expect(page.locator('.audit-hint')).toContainText('按操作匹配')
  await expect(row.nth(0).locator('td:not(:first-child) .cell'))
    .toHaveText(['2026/05/01 08:27:00', 'vendor', '供应商', '未记录', 'POST', /上传密钥\s*参考\s*\/api\/v1\/nasub\/channels/, '失败'])
  await expect(row.nth(1).locator('td:not(:first-child) .cell'))
    .toHaveText(['2026/05/01 08:26:00', 'admin', '超级管理员', '未记录', 'PUT', /站点修改\s*参考\s*\/api\/v1\/nasub\/pools\/:id/, '成功'])
  await expect(row.nth(2).locator('td:not(:first-child) .cell'))
    .toHaveText(['2026/05/01 08:25:00', 'system', '系统任务', '不适用', '不适用', '渠道同步', '成功'])
  await row.first().locator('.el-table__expand-icon').click()
  await expect(page.locator('.audit-detail')).toContainText('失败')
  await expect(page.locator('.audit-detail')).not.toContainText('/api/v1/nasub/channels')
})

test('submits filters, clears old results and refreshes the last submitted query', async({ page }) => {
  await installApiMocks(page)
  const now = new Date('2026-05-01T10:10:00Z')
  await page.clock.setFixedTime(now)
  await page.goto(auditPath)
  const panel = page.locator('.audit-logs')
  const filters = panel.locator('.audit-filters')
  const rows = panel.locator('.el-table__row')
  await expect(rows).toHaveCount(1)
  const calls = await mockCrud<{ id: number }>(page, { base: 'nasub/auditlogs', rows: [], idKey: 'id' })

  const username = filters.getByPlaceholder('用户名')
  await username.fill('tester')
  await filters.getByPlaceholder('接口地址关键词').fill('channels')
  await filters.locator('.el-select').click()
  await page.getByRole('option', { name: 'POST', exact: true }).click()
  const status = filters.getByPlaceholder('状态码')
  const search = filters.getByRole('button', { name: '查询' })
  await status.fill('600')
  await search.click()
  await expect(page.locator('.el-message')).toContainText('HTTP 状态码')
  expect(calls.list).toBe(0)
  const queryEnd = now.getTime() / 1000 + 30
  await page.clock.setFixedTime(queryEnd * 1000)
  await status.fill('403')
  await search.click()
  await expect(panel.getByText('暂无数据', { exact: true })).toBeVisible()
  await expect(rows).toHaveCount(0)
  const submitted = Object.fromEntries(new URLSearchParams(calls.listQueries[0]))
  expect(submitted).toMatchObject({
    start: String(queryEnd - 86400), end: String(queryEnd),
    actor_name: 'tester', route: 'channels', method: 'POST', status: '403', writes_only: '1', pageIndex: '1', pageSize: '20'
  })
  await expect(filters.locator('.el-range-input').last()).toHaveValue('2026-05-01 18:10:30')

  await username.fill('unsaved')
  const end = now.getTime() / 1000 + 60
  await page.clock.setFixedTime(end * 1000)
  await panel.getByRole('button', { name: '刷新' }).click()
  await expect.poll(() => calls.list).toBe(2)
  expect(Object.fromEntries(new URLSearchParams(calls.listQueries[1]))).toEqual({
    ...submitted, start: String(end - 86400), end: String(end)
  })
})

test('returning to the audit log preserves a manual range and the current page', async({ page }) => {
  await installApiMocks(page)
  await page.clock.setFixedTime(new Date('2026-05-15T10:00:00Z'))
  const calls = await mockCrud(page, {
    base: 'nasub/auditlogs', idKey: 'id',
    rows: Array.from({ length: 21 }, (_, id) => ({
      id: id + 1, actor_name: 'admin', created_at: '2026-05-06T00:27:00Z', detail: null
    }))
  })
  await page.goto(auditPath)
  const panel = page.locator('.audit-logs')
  await expect(panel.locator('.el-table__row').first()).toContainText('2026/05/06 08:27:00')
  await panel.locator('.el-range-input').first().click()
  const days = page.locator('.el-date-range-picker__content.is-left:visible td.available:not(.prev-month):not(.next-month)')
  await days.nth(4).click()
  await days.nth(6).click()
  await page.locator('.el-picker-panel__footer:visible').getByRole('button', { name: '确定' }).click()
  await panel.getByRole('button', { name: '查询' }).click()
  await expect.poll(() => calls.list).toBe(2)
  await panel.locator('.btn-next').click()
  await expect.poll(() => calls.list).toBe(3)
  const submitted = new URLSearchParams(calls.listQueries[2])
  expect(submitted.get('pageIndex')).toBe('2')
  expect(Number(submitted.get('end')) - Number(submitted.get('start'))).toBe(2 * 86400)

  await page.goto('/#/admin/sys-role')
  await expect(page.locator('.role-list')).toBeVisible()
  await page.clock.setFixedTime(new Date('2026-05-16T10:00:00Z'))
  await page.goto(auditPath)
  await expect.poll(() => calls.list).toBe(4)
  expect(calls.listQueries[3]).toBe(calls.listQueries[2])
  await expect(panel.locator('.el-range-input').first()).toHaveValue(/^2026-05-05 /)
})

test('keeps the audit table within the page on a phone', async({ page }) => {
  await installApiMocks(page)
  await page.setViewportSize({ width: 375, height: 667 })
  await page.goto(auditPath)
  await expect(page.locator('.audit-logs .el-table__row')).toBeVisible()
  const pager = page.locator('.audit-logs .el-pagination')
  await expect(pager.locator('.btn-prev')).toBeInViewport({ ratio: 1 })
  await expect(pager.locator('.btn-next')).toBeInViewport({ ratio: 1 })
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
  expect(overflow).toBeLessThanOrEqual(0)
})
