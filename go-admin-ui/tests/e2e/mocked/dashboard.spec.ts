import { test, expect, type Locator } from '@playwright/test'
import { authenticate, installApiMocks } from './fixtures'
import { json } from './support/crud'

const siteControlSelectors = ['.site-select', '.sync', '.refresh-button']

async function expectHorizontalOrder(container: Locator, selectors: string[]) {
  const boxes = await Promise.all(selectors.map(async selector => {
    const item = container.locator(selector)
    await expect(item).toBeVisible()
    return item.evaluate(node => node.getBoundingClientRect().toJSON())
  }))
  for (let i = 1; i < boxes.length; i++) {
    expect(boxes[i].left).toBeGreaterThanOrEqual(boxes[i - 1].right)
  }
  expect(Math.max(...boxes.map(box => box.top))).toBeLessThan(Math.min(...boxes.map(box => box.bottom)))
}

async function dashboardBounds(board: Locator) {
  const rect = (locator: Locator) => locator.evaluate(node => node.getBoundingClientRect().toJSON())
  const [controls, metrics, chart, panel] = await Promise.all([
    rect(board.locator('.board-toolbar')),
    board.locator('.metric-spend, .operations-row').evaluateAll(nodes => nodes.map(node => node.getBoundingClientRect().toJSON())),
    rect(board.locator('.chart-card')),
    rect(board)
  ])
  expect(metrics).toHaveLength(3)
  return { controls, metrics, chart, panel }
}

/**
 * The landing page everyone sees after signing in: the platform data board.
 * Its numbers come from one cached-package endpoint the page polls (the
 * worker syncs the sites; the page never does), so what matters here is the
 * cards rendering from that package, the distribution chart drawing, and the
 * site switch staying client-side — zero extra board fetches.
 */
test.describe('the dashboard (platform board)', () => {
  let boardFetches: number

  test.beforeEach(async({ page, context }) => {
    boardFetches = 0
    await authenticate(context)
    await installApiMocks(page)
    await page.setViewportSize({ width: 1440, height: 900 })
    page.on('request', request => {
      if (request.url().includes('/nasub/board')) boardFetches++
    })
    await page.goto('/#/dashboard')
    await expect(page.locator('.board-panel')).toBeVisible({ timeout: 15000 })
  })

  test('shows spend as the only summary metric, plus average RPM and TPM', async({ page }) => {
    const board = page.locator('.board-panel')
    const cards = board.locator('.stat-card')
    await expect(cards).toHaveCount(3)
    await expect(cards).toContainText(['$131,743.48', '2,030', '6.79亿'])
    await expect(board.locator('.metric-spend').getByRole('heading')).toHaveText('消耗')
    await expect(board.getByRole('region', { name: '运行指标' }).getByRole('term')).toHaveText([
      /平均 RPM/, /平均 TPM/
    ])
    await expect(board).not.toContainText('在线账号')
    await expect(board).not.toContainText('平台数据看板')
    await expect(board).not.toContainText('汇总全平台供货账号的调用与消耗')
  })

  test('draws the spend distribution chart', async({ page }) => {
    const chart = page.locator('.chart-card')
    await expect(chart.locator('canvas')).toBeVisible({ timeout: 15000 })
    await expect(chart.getByText('模型消耗分布', { exact: true })).not.toBeVisible()
    await expect(chart).not.toContainText('总计')
  })

  test('places the toolbar and three metrics in one row above the full-width chart on desktop', async({ page }) => {
    const board = page.locator('.board-panel')
    await expectHorizontalOrder(board.locator('.board-toolbar'), siteControlSelectors)
    const { controls, metrics, chart, panel } = await dashboardBounds(board)
    for (const metric of await board.locator('.stat-card').all()) {
      await expectHorizontalOrder(metric, ['.metric-heading', '.metric-value', '.metric-period'])
    }
    const row = [controls, ...metrics]
    for (let i = 1; i < row.length; i++) {
      expect(row[i].left).toBeGreaterThanOrEqual(row[i - 1].right)
    }
    expect(Math.max(...row.map(box => box.top))).toBeLessThan(Math.min(...row.map(box => box.bottom)))
    expect(chart.top).toBeGreaterThanOrEqual(Math.max(...row.map(box => box.bottom)))
    expect(chart.left).toBeCloseTo(panel.left)
    expect(chart.right).toBeCloseTo(panel.right)
  })

  test('orders controls, metrics and chart within the phone viewport', async({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await expect(page.locator('.board-chart canvas')).toBeVisible()
    await expect.poll(() => page.locator('.board-panel').evaluate(board => {
      const bounds = board.getBoundingClientRect()
      return bounds.left >= 0 && bounds.right <= window.innerWidth && board.scrollWidth <= board.clientWidth
    })).toBe(true)
    const board = page.locator('.board-panel')
    await expectHorizontalOrder(board.locator('.board-toolbar'), siteControlSelectors)
    const { controls, metrics, chart, panel } = await dashboardBounds(board)
    expect(Math.min(...metrics.map(box => box.top))).toBeGreaterThanOrEqual(controls.bottom)
    expect(chart.top).toBeGreaterThanOrEqual(Math.max(...metrics.map(box => box.bottom)))
    expect(chart.left).toBeCloseTo(panel.left)
    expect(chart.right).toBeCloseTo(panel.right)
  })

  test('switching a site is client-side: no extra board fetch', async({ page }) => {
    const before = boardFetches
    await expect(page.locator('.metric-spend')).toContainText('$131,743.48')
    await page.locator('.site-select').click()
    await page.getByRole('option', { name: /备用站/ }).click()
    await expect(page.locator('.metric-spend')).toContainText('$0.00')
    await expect(page.locator('.site-select')).toContainText('备用站')
    expect(boardFetches).toBe(before)
  })

  test('marks the offline site in the selector', async({ page }) => {
    await page.locator('.site-select').click()
    await expect(page.getByRole('option', { name: /备用站/ })).toContainText('离线')
    await page.keyboard.press('Escape')
  })

  test('the timeline switches granularity without extra board fetches', async({ page }) => {
    // new-api 口径：小时默认近 24 小时（档位 24/36/48），切天联动近 7 天。
    // 切换纯前端聚合，board 请求仍是初始的 1 次（echarts 画在 canvas 里，
    // 轴标签进不了 DOM，所以用范围选择器的状态证粒度切换）。
    const before = boardFetches
    // el-radio-button 的原生 input 被样式 span 覆盖，点可见的 inner 文本
    const toggleLabel = (text: string) =>
      page.locator('.chart-toggles .el-radio-button__inner').filter({ hasText: text }).first()
    const rangeSelect = page.locator('.range-select input')
    await toggleLabel('天').click()
    await page.waitForTimeout(800)
    expect(boardFetches).toBe(before)
    await expect(rangeSelect).toBeEnabled()
    await toggleLabel('小时').click()
    await page.waitForTimeout(500)
    await expect(rangeSelect).toBeEnabled()
    await expect(page.locator('.range-select')).toContainText('近 24 小时')
    expect(boardFetches).toBe(before)
  })

  test('the hour view shows a 30-hour-old bucket only when the selected window includes it', async({ page }) => {
    const hourNow = Math.floor(Date.now() / 1000 / 3600) * 3600
    await page.route('**/api/v1/nasub/board*', async route => {
      await route.fulfill(json({ code: 200, msg: 'ok', data: {
        generated_at: 1, unchanged: false,
        package: {
          generated_at: 1, window_hours: 48,
          sites: [{
            pool_id: 1, name: '主站', up: true, stale: false,
            requests: 1, tokens: 1, quota_usd: 4, rpm: 0, tpm: 0, online_accounts: 0,
            series: [
              { hour: hourNow - 30 * 3600, model: 'gpt-5.1', count: 1, tokens: 1, quota_usd: 4 }
            ],
            daily: []
          }],
          totals: { requests: 1, tokens: 1, quota_usd: 4, rpm: 0, tpm: 0, online_accounts: 0 }
        }
      }}))
    })
    // beforeEach 已在同 URL 上加载过一次；goto 同地址是同文档跳转不会重新
    // 拉包，reload 才会让上面的拦截接管 board 响应。
    await page.reload()
    const chart = page.locator('.chart-card')
    await expect(chart.getByText('所选范围内暂无消耗')).toBeVisible()
    await chart.locator('.range-select').click()
    await page.getByRole('option', { name: '近 36 小时' }).click()
    await expect(chart.locator('canvas')).toBeVisible({ timeout: 15000 })
  })
})
