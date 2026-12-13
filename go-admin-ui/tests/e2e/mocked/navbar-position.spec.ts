import { expect, test, type Page } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'
import { json } from './support/crud'

test.use({ launchOptions: { ignoreDefaultArgs: ['--hide-scrollbars'] }})

async function offsets(page: Page) {
  return page.locator('.navbar').evaluate(nav => {
    const tools = nav.querySelector('.navbar-tools')!.getBoundingClientRect()
    const account = nav.querySelector('.avatar-wrapper')!.getBoundingClientRect()
    return [tools.left, account.left, account.right].map(edge => Math.round(window.innerWidth - edge))
  })
}

async function accountGeometry(page: Page) {
  return page.locator('.avatar-wrapper').evaluate(button => {
    const arrow = button.querySelector('.ri-arrow-down-s-line')!.getBoundingClientRect()
    const labels = Array.from(button.querySelectorAll('.account-name, .account-role'))
    const textEnds = labels.map(label => {
      const range = document.createRange()
      range.selectNodeContents(label)
      return Math.min(range.getBoundingClientRect().right, label.getBoundingClientRect().right)
    })
    const contentEnd = textEnds.length ? Math.max(...textEnds) : button.querySelector('.user-avatar')!.getBoundingClientRect().right
    return { gap: arrow.left - contentEnd, width: button.getBoundingClientRect().width }
  })
}

test('fits short and long account names and keeps the arrow next to the visible identity', async({ page, context }) => {
  await authenticate(context)
  await installApiMocks(page)
  let name = 'Wu'
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({ ...userInfo, data: { ...userInfo.data, name }})))
  await page.setViewportSize({ width: 1600, height: 900 })
  await page.goto('/#/admin/sys-role')
  await expect(page.locator('.account-name')).toHaveText(name)
  const short = await accountGeometry(page)
  const shortEdges = await offsets(page)
  name = 'support-operations-team-supervisor-42'
  await page.reload()
  await expect(page.locator('.account-name')).toHaveText(name)
  await expect(page.locator('.account-name')).toHaveAttribute('title', name)
  const long = await accountGeometry(page)
  expect(long.width).toBeGreaterThan(short.width)
  expect((await offsets(page))[2]).toBe(shortEdges[2])
  for (const { gap } of [short, long]) {
    expect(gap).toBeGreaterThanOrEqual(0)
    expect(gap).toBeLessThanOrEqual(12)
  }
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.locator('.account-identity')).toHaveCount(0)
  const mobile = await accountGeometry(page)
  expect(mobile.width).toBeLessThan(short.width)
  expect(mobile.gap).toBeGreaterThanOrEqual(0)
  expect(mobile.gap).toBeLessThanOrEqual(12)
})

for (const classicScrollbar of [false, true]) {
  test.describe(classicScrollbar ? 'classic scrollbars' : 'overlay scrollbars', () => {
    test('navbar tools stay anchored across page heights, dialogs and sidebar states', async({ page, context }) => {
      await authenticate(context)
      await installApiMocks(page)
      await page.setViewportSize({ width: 1600, height: 1200 })
      await page.goto('/#/admin/sys-role')
      await expect(page.locator('.role-card')).toHaveCount(4)
      // Chromium honors custom scrollbar widths even on hosts using overlay scrollbars.
      await page.addStyleTag({ content: `html::-webkit-scrollbar { width: ${classicScrollbar ? 17 : 0}px; }` })
      const baseline = await offsets(page)
      const desktop: number[][] = []
      const shortPage = await page.evaluate(() => document.documentElement.scrollHeight <= window.innerHeight + 1)
      expect(shortPage).toBe(true)
      for (const [language, role] of [['English', 'Super Administrator'], ['简体中文', '超级管理员']]) {
        await page.locator('#lang-select').click()
        await page.getByRole('menuitem', { name: language, exact: true }).click()
        await expect(page.locator('.account-role')).toHaveText(role)
        // The translated role can grow the button to the left; its right edge stays anchored.
        expect((await offsets(page))[2]).toEqual(baseline[2])
      }
      await page.locator('#hamburger-container').click()
      await expect(page.locator('.app-wrapper')).toHaveClass(/hideSidebar/)
      desktop.push(await offsets(page))
      const checkDialog = async() => {
        await page.getByRole('button', { name: '新建角色', exact: true }).click()
        const dialog = page.getByRole('dialog')
        await expect(dialog).toBeVisible()
        const open = await offsets(page)
        await dialog.getByRole('button', { name: /取\s*消/ }).click()
        await expect(dialog).toBeHidden()
        await expect(page.locator('body')).not.toHaveClass(/el-popup-parent--hidden/)
        return [open, await offsets(page)]
      }
      desktop.push(...await checkDialog())
      await page.addStyleTag({ content: '.app-main { min-height: 160vh !important; }' })
      await page.evaluate(() => window.scrollTo(0, 150))
      await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(0)
      desktop.push(await offsets(page))
      await page.evaluate(() => window.scrollTo(0, 0))
      desktop.push(await offsets(page))
      desktop.push(...await checkDialog())
      await page.goto('/#/nasub/admin/auditlogs')
      await expect(page.locator('.app-breadcrumb')).toContainText('操作日志')
      desktop.push(await offsets(page))
      await page.goto('/#/admin/sys-role')
      await page.setViewportSize({ width: 390, height: 844 })
      await expect(page.locator('.app-wrapper')).toHaveClass(/mobile/)
      const mobile = await offsets(page)
      const mobileDialog = await checkDialog()
      await test.info().attach('navbar-offsets', {
        contentType: 'application/json',
        body: JSON.stringify({ baseline, desktop, mobile, mobileDialog })
      })
      for (const observed of desktop) expect(observed).toEqual(baseline)
      for (const observed of mobileDialog) expect(observed).toEqual(mobile)
    })
  })
}
