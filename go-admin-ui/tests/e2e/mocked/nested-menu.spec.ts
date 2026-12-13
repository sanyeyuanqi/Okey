import { test, expect } from '@playwright/test'
import { authenticate, installApiMocks } from './fixtures'

/**
 * A directory nested inside another directory: Layout > container > leaf.
 *
 * The shared menuTree in fixtures.ts is one level deep -- every page hangs
 * straight off the Layout -- so nothing else here renders two stacked
 * RouterViewKeepAlive components. Here the nested leaves carry absolute
 * paths while their parent points at the
 * /parent/index pass-through. That shape is the one that broke, so it is
 * spelled out here rather than folded into the shared tree, which half the
 * suite counts sidebar entries against.
 */
const nestedMenu = {
  code: 200,
  data: [
    {
      path: '/admin',
      component: 'Layout',
      visible: '0',
      menuName: 'Admin',
      title: '系统管理',
      icon: 'api-server',
      noCache: false,
      children: [
        {
          path: '/admin/sys-user',
          component: '/admin/sys-user/index',
          visible: '0',
          menuName: 'SysUserManage',
          title: '用户管理',
          icon: 'user',
          noCache: false,
          children: null
        },
        {
          path: '/maint',
          component: '/parent/index',
          visible: '0',
          menuName: 'Maintenance',
          title: '维护目录',
          icon: 'log',
          noCache: false,
          children: [
            {
              path: '/admin/sys-role',
              component: '/admin/sys-role/index',
              visible: '0',
              menuName: 'SysRoleManage',
              title: '角色管理',
              icon: 'peoples',
              noCache: false,
              children: null
            },
            {
              path: '/nasub/admin/auditlogs',
              component: '/nasub/admin/auditlogs/index',
              visible: '0',
              menuName: 'NaSubAdminAuditLogs',
              title: '操作日志',
              icon: 'skill',
              noCache: false,
              children: null
            }
          ]
        }
      ]
    }
  ]
}

/** Registered after installApiMocks, which is what makes it win: Playwright matches routes in reverse. */
const serveNestedMenu = (page: import('@playwright/test').Page) =>
  page.route('**/api/v1/menurole*', route => route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify(nestedMenu)
  }))

const auditLogs = (page: import('@playwright/test').Page) =>
  page.locator('.app-main .audit-logs .el-table__row').first()

test.describe('a menu nested two levels deep', () => {
  test.beforeEach(async({ context }) => {
    await authenticate(context)
  })

  /**
   * Both leaves share one container, so the container's key must not follow the
   * leaf's path. When it did, this navigation never completed: the url, the
   * sidebar and the breadcrumb moved on while the content area kept rendering
   * the page the user had just left, with nothing logged anywhere.
   */
  test('switching between two leaves of the same container swaps the page', async({ page }) => {
    const { calls } = await installApiMocks(page)
    await serveNestedMenu(page)

    await page.goto('/#/nasub/admin/auditlogs')
    await expect(auditLogs(page)).toBeVisible()

    await page.goto('/#/admin/sys-role')
    await expect(page.locator('.role-list')).toBeVisible()
    await expect.poll(() => calls.role.list).toBe(1)

    await page.goto('/#/nasub/admin/auditlogs')
    await expect(auditLogs(page)).toBeVisible()
  })

  test('the cached log refreshes once on return without submitting pending edits', async({ page }) => {
    const { calls } = await installApiMocks(page)
    await serveNestedMenu(page)
    const now = new Date('2026-05-01T10:10:00Z')
    await page.clock.setFixedTime(now)

    await page.goto('/#/nasub/admin/auditlogs')
    await expect(auditLogs(page)).toBeVisible()
    expect(calls.auditLogs.list).toBe(1)
    const filters = page.locator('.audit-filters')
    const username = filters.getByPlaceholder('用户名')
    await username.fill('admin')
    await filters.getByRole('button', { name: '查询' }).click()
    await expect.poll(() => calls.auditLogs.list).toBe(2)
    await username.fill('pending')

    await page.goto('/#/admin/sys-role')
    await expect(page.locator('.role-list')).toBeVisible()

    const end = now.getTime() / 1000 + 60
    await page.clock.setFixedTime(end * 1000)
    await page.goto('/#/nasub/admin/auditlogs')
    await expect(auditLogs(page)).toBeVisible()
    await expect(username).toHaveValue('pending')
    await expect.poll(() => calls.auditLogs.list).toBe(3)
    expect(Object.fromEntries(new URLSearchParams(calls.auditLogs.listQueries[2]))).toMatchObject({
      actor_name: 'admin', start: String(end - 86400), end: String(end)
    })
  })

  /**
   * The direction #307 missed: leaving a nested leaf for a page outside its
   * container. The url and the sidebar moved on while the content area stayed
   * on the nested page, and stayed there on every navigation after it until a
   * reload. Found and first diagnosed in #309.
   *
   * The page is checked to be gone, not only the new one to be present: the
   * failure left the old page's DOM behind after its components had unmounted,
   * and a check for the new page alone would pass with both on screen.
   */
  test('leaving a nested leaf for a page outside the container swaps the page', async({ page }) => {
    await installApiMocks(page)
    await serveNestedMenu(page)

    await page.goto('/#/nasub/admin/auditlogs')
    await expect(auditLogs(page)).toBeVisible()

    await page.goto('/#/admin/sys-user')
    await expect(page.locator('.accounts-page')).toBeVisible()
    await expect(auditLogs(page)).toHaveCount(0)

    // And it keeps working: back in, and out again.
    await page.goto('/#/admin/sys-role')
    await expect(page.locator('.role-list')).toBeVisible()
    await page.goto('/#/admin/sys-user')
    await expect(page.locator('.accounts-page')).toBeVisible()
  })

  /** The same exit through the sidebar, the way #309 reported it. */
  test('clicking out of a nested leaf in the sidebar swaps the page', async({ page }) => {
    await installApiMocks(page)
    await serveNestedMenu(page)

    await page.goto('/#/nasub/admin/auditlogs')
    await expect(auditLogs(page)).toBeVisible()

    await page.locator('.sidebar-container').getByText('用户管理', { exact: true }).click()
    await expect(page).toHaveURL(/#\/admin\/sys-user/)
    await expect(page.locator('.accounts-page')).toBeVisible()
  })

  /**
   * A nested leaf's breadcrumb names both directories above it. Flattening the
   * route table to avoid the container level (the approach in #309) drops
   * them, since the breadcrumb reads route.matched.
   */
  test('the breadcrumb on a nested leaf names both directories', async({ page }) => {
    await installApiMocks(page)
    await serveNestedMenu(page)

    await page.goto('/#/nasub/admin/auditlogs')
    await expect(auditLogs(page)).toBeVisible()
    await expect(page.locator('.app-breadcrumb .el-breadcrumb__item')).toContainText(['系统管理', '维护目录', '操作日志'])
  })

  /** Entering the section from outside it was never broken; it is here so a fix that trades one for the other is caught. */
  test('reaching a nested leaf from a page outside the container', async({ page }) => {
    const { calls } = await installApiMocks(page)
    await serveNestedMenu(page)

    await page.goto('/#/admin/sys-user')
    await expect(page.locator('.accounts-page')).toBeVisible()
    // The accounts page fetches its own role options when it mounts.
    await expect.poll(() => calls.role.list).toBe(1)
    const roleListBefore = calls.role.list

    await page.goto('/#/admin/sys-role')
    await expect(page.locator('.role-list')).toBeVisible()
    await expect.poll(() => calls.role.list).toBe(roleListBefore + 1)
  })
})
