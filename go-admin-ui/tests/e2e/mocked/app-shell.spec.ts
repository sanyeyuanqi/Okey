import { test, expect } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'

/**
 * Safety net for the app shell: session guard, dynamic route generation from the
 * backend menu, permission-driven buttons and keep-alive page caching.
 *
 * These are the paths the Vuex -> Pinia port (P1) and the Options API ->
 * Composition API rewrite (P4) are most likely to break, and all of them fail
 * silently rather than throwing.
 */

test.describe('app shell', () => {
  test('redirects to login when no session cookie is present', async({ page }) => {
    await installApiMocks(page)

    await page.goto('/#/admin/sys-role')

    await expect(page).toHaveURL(/#\/login/)
    await expect(page.getByRole('heading', { name: 'Okey', exact: true })).toBeVisible()
    await expect(page).toHaveTitle('Okey')
  })

  /**
   * The sprite vite-plugin-svg-icons injects, not the <use> that points at it.
   *
   * Those two fail apart: a missing sprite leaves every `<use href="#icon-x">`
   * in the DOM and every test green while the sidebar renders blank squares.
   * The plugin's sprite builder, svg-baker, is unmaintained and pulls old
   * transitive dependencies, so anything that forces those forward has to be
   * checked here rather than at the build's exit code.
   */
  test('the svg sprite is injected and carries its symbols', async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)

    await page.goto('/#/admin/sys-role')
    await page.waitForSelector('.el-menu')

    const sprite = page.locator('body > svg[id*="svg"], body > div[id*="svg"] svg').first()
    await expect(sprite).toBeAttached()

    const symbols = await page.locator('symbol[id^="icon-"]').count()
    expect(symbols).toBeGreaterThan(50)

    // And one the sidebar actually asks for
    await expect(page.locator('symbol#icon-star')).toBeAttached()
  })

  test('the Okey wordmark remains visible with old branding cached and with the rail collapsed', async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)

    await page.addInitScript(() => {
      localStorage.setItem('app_info', JSON.stringify({ sys_app_name: 'Legacy brand', sys_app_logo: '/old-logo.png' }))
    })

    await page.goto('/#/admin/sys-role')
    const header = page.locator('.sidebar-logo-container')
    await expect(header.getByRole('link', { name: 'Okey', exact: true })).toHaveText('Okey')
    await expect(header.locator('img')).toHaveCount(0)
    await expect(page).toHaveTitle('Okey')

    await page.locator('#hamburger-container').click()
    const mark = header.locator('.sidebar-title--mark')
    await expect(mark).toHaveText('O')
    await expect(mark).toBeVisible()
  })

  test('builds the sidebar from the backend menu', async({ page, context }) => {
    await authenticate(context)
    const { calls } = await installApiMocks(page)

    await page.goto('/#/admin/sys-role')
    await page.waitForSelector('.el-menu')

    // Guard order: getInfo first, then the menu that depends on its roles
    expect(calls.extra.getinfo).toBe(1)
    expect(calls.extra.menurole).toBe(1)

    const adminGroup = page.locator('.sidebar-container .el-menu-item-group').filter({
      has: page.locator('.el-menu-item-group__title', { hasText: /^Admin$/ })
    })
    await expect(adminGroup.locator('.el-menu-item-group__title')).toBeVisible()
    await expect(adminGroup.locator('.el-menu-item', { hasText: /^Role$/ })).toBeVisible()
  })

  test('opens password changes from the account menu without leaving the current page', async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
    await page.goto('/#/admin/sys-user')

    await page.getByRole('button', { name: '账户菜单', exact: true }).click()
    const menu = page.locator('.account-menu-popper')
    await expect(menu.getByRole('menuitem', { name: '个人中心', exact: true })).toHaveCount(0)
    await expect(menu.getByRole('menuitem', { name: '退出登录', exact: true })).toBeVisible()
    await menu.getByRole('menuitem', { name: '修改密码', exact: true }).click()

    const dialog = page.getByRole('dialog', { name: '修改密码', exact: true })
    await expect(dialog.locator('input[type="password"]')).toHaveCount(3)
    await expect(page).toHaveURL(/#\/admin\/sys-user$/)
  })

  test('renders the page behind a dynamically generated route', async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)

    await page.goto('/#/admin/sys-role')
    await page.waitForSelector('.role-card')

    await expect(page.locator('.role-card')).toHaveCount(4)
    await expect(page.locator('.role-list').getByText('超级管理员', { exact: true })).toBeVisible()
  })

  /**
   * The permission editor must remain read-only without the role-edit grant.
   */
  test('hides actions the user has no permission for', async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
    await page.route('**/api/v1/getinfo*', route => route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ code: 200, data: {
        ...userInfo.data,
        permissions: userInfo.data.permissions.filter(permission => permission !== 'admin:sysRole:edit')
      }})
    }))

    await page.goto('/#/admin/sys-role')
    await page.locator('.role-card').filter({ has: page.getByText('运营管理员', { exact: true }) }).click()
    await expect(page.locator('.permission-panel h3')).toHaveText('运营管理员')
    await expect(page.locator('.permission-panel .permission-pages')).toBeVisible()

    await expect(page.getByRole('button', { name: '保存权限' })).toHaveCount(0)
    await expect(page.locator('.permission-panel').getByRole('checkbox', { name: '用户管理' })).toBeDisabled()
  })

  /**
   * The keep-alive contract, end to end.
   *
   * cachedViews stores the ROUTE name while <keep-alive :include> matches the
   * COMPONENT name; loadView() reconciles the two at runtime. If that breaks --
   * for instance by migrating the page to <script setup> without
   * defineOptions({ name }) -- the page is rebuilt on every visit and re-issues
   * its list request. Counting requests is what makes the silent failure
   * observable.
   */
  test('caches a visited page instead of refetching it', async({ page, context }) => {
    await authenticate(context)
    const { calls } = await installApiMocks(page)

    await page.goto('/#/admin/sys-role')
    await page.waitForSelector('.role-card')
    expect(calls.role.list).toBe(1)

    // Navigate away to a sibling page
    await page.locator('.el-menu-item', { hasText: 'User' }).click()
    await page.waitForURL(/#\/admin\/sys-user/)
    await page.waitForSelector('.el-table')

    // Whatever the sibling page did on its own is irrelevant; what matters is
    // that returning to a cached page issues no further request.
    const beforeReturn = calls.role.list

    await page.locator('.el-menu-item', { hasText: /^Role$/ }).click()
    await page.waitForURL(/#\/admin\/sys-role/)
    // The sibling page leaves its own .el-table in the DOM, so waiting on that
    // selector would resolve before the returning page had a chance to re-fetch.
    // Give any request a window to appear instead.
    await page.waitForTimeout(600)

    // A cached page is reactivated, not recreated, so created() never re-runs
    expect(calls.role.list).toBe(beforeReturn)
  })

  /**
   * Guards loadView()'s runtime name override specifically.
   *
   * The 'Renamed' menu entry is configured with a menuName that does not match
   * the component's own name, which is what happens as soon as anyone renames a
   * menu in the admin UI. cachedViews then contains a name no component answers
   * to, and only loadView() rewriting the resolved component's name keeps the
   * page cacheable.
   *
   * Deleting that override makes this test fail while every other test here
   * still passes -- which is exactly why it exists as a separate case.
   */
  test('caches a page whose menu name differs from the component name', async({ page, context }) => {
    await authenticate(context)
    const { calls } = await installApiMocks(page)

    await page.goto('/#/admin/renamed-role')
    await page.waitForSelector('.role-card')

    await page.locator('.el-menu-item', { hasText: 'User' }).click()
    await page.waitForURL(/#\/admin\/sys-user/)
    await page.waitForSelector('.el-table')

    const beforeReturn = calls.role.list

    await page.locator('.el-menu-item', { hasText: 'Renamed' }).click()
    await page.waitForURL(/#\/admin\/renamed-role/)
    await page.waitForTimeout(600)

    expect(calls.role.list).toBe(beforeReturn)
  })

  test('keeps the header and sidebar navigation without a tab strip or its gap', async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)

    await page.goto('/#/admin/sys-role')
    await page.waitForSelector('.role-card')
    await page.locator('.el-menu-item', { hasText: 'User' }).click()
    await page.waitForURL(/#\/admin\/sys-user/)

    await expect(page.locator('#tags-view-container')).toHaveCount(0)
    await expect(page.locator('#breadcrumb-container')).toBeVisible()
    await expect(page.locator('.app-main').first()).toHaveCSS('padding-top', '50px')
  })
})
