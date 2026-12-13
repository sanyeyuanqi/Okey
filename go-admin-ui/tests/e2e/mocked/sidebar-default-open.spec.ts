import { test, expect } from '@playwright/test'
import { authenticate, installApiMocks } from './fixtures'

const twoRoots = {
  code: 200,
  data: [
    {
      path: '/admin',
      component: 'Layout',
      visible: '0',
      menuName: 'AdminRoot',
      title: '系统管理',
      icon: 'star',
      noCache: false,
      children: [
        {
          path: 'sys-user',
          component: '/admin/sys-user/index',
          visible: '0',
          menuName: 'SysUserManage',
          title: '用户管理',
          icon: 'user',
          noCache: false,
          children: null
        },
        {
          path: 'sys-role',
          component: '/admin/sys-role/index',
          visible: '0',
          menuName: 'SysRoleManage',
          title: '角色管理',
          icon: 'star',
          noCache: false,
          children: null
        }
      ]
    },
    {
      path: '/nasub',
      component: 'Layout',
      visible: '0',
      menuName: 'NasubRoot',
      title: '供货管理',
      icon: 'link',
      noCache: false,
      children: [
        {
          path: 'lost-channels',
          component: '/nasub/admin/lost-channels/index',
          visible: '0',
          menuName: 'NaSubAdminLostChannels',
          title: '失联渠道',
          icon: 'link',
          noCache: false,
          children: null
        },
        {
          path: 'pools',
          component: '/nasub/pools/index',
          visible: '0',
          menuName: 'NaSubPools',
          title: '站点管理',
          icon: 'star',
          noCache: false,
          children: null
        }
      ]
    }
  ]
}

/** Registered after installApiMocks, which is what makes it win: Playwright matches routes in reverse. */
const serveTwoRoots = (page: import('@playwright/test').Page) =>
  page.route('**/api/v1/menurole*', route => route.fulfill({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify(twoRoots)
  }))

test.describe('grouped sidebar navigation', () => {
  test.beforeEach(async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
    await serveTwoRoots(page)
    await page.setViewportSize({ width: 1440, height: 900 })
  })

  test('shows group headings and their links before any interaction', async({ page }) => {
    await page.goto('/#/admin/sys-user')

    const sidebar = page.locator('.sidebar-container')
    const headings = sidebar.locator('.el-menu-item-group__title')
    await expect(headings.filter({ hasText: /^系统管理$/ })).toBeVisible()
    await expect(headings.filter({ hasText: /^供货管理$/ })).toBeVisible()
    await expect(sidebar.locator('.el-sub-menu')).toHaveCount(0)
    for (const title of ['用户管理', '角色管理', '失联渠道', 'New API 实例']) {
      await expect(sidebar.locator('.el-menu-item').getByText(title, { exact: true })).toBeVisible()
    }
  })

  test('navigates directly and highlights the current link', async({ page }) => {
    await page.goto('/#/admin/sys-user')

    const sidebar = page.locator('.sidebar-container')
    const user = sidebar.locator('.el-menu-item', { hasText: /^用户管理$/ })
    const role = sidebar.locator('.el-menu-item', { hasText: /^角色管理$/ })
    await expect(user).toHaveClass(/is-active/)

    await role.click()
    await expect(page).toHaveURL(/#\/admin\/sys-role$/)
    await expect(role).toHaveClass(/is-active/)
    await expect(user).not.toHaveClass(/is-active/)
    await expect(sidebar.getByText('New API 实例', { exact: true })).toBeVisible()
  })

  test('keeps navigation available on the collapsed icon rail', async({ page }) => {
    await page.goto('/#/admin/sys-role')

    const sidebar = page.locator('.sidebar-container')
    await page.locator('#hamburger-container').click()
    const collapsed = sidebar.locator('.el-menu--collapse')
    await expect(collapsed).toBeVisible()
    await expect(collapsed.locator('.el-menu-item-group__title:visible')).toHaveCount(0)
    const user = collapsed.locator('.el-menu-item').filter({
      has: page.locator('use[href="#icon-user"]')
    })
    await expect(user.locator('svg')).toBeVisible()
    await user.click()
    await expect(page).toHaveURL(/#\/admin\/sys-user$/)

    await page.locator('#hamburger-container').click()
    await expect(sidebar.locator('.el-menu-item-group__title', { hasText: /^系统管理$/ })).toBeVisible()
    await expect(sidebar.locator('.el-menu-item', { hasText: /^用户管理$/ })).toHaveClass(/is-active/)
    await expect(sidebar.getByText('角色管理', { exact: true })).toBeVisible()
  })

  test('opens the grouped navigation in the mobile drawer and closes it after following a link', async({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto('/#/admin/sys-user')

    await expect(page.locator('.app-wrapper.mobile')).toHaveClass(/\bhideSidebar\b/)
    await page.locator('#hamburger-container').click()
    await expect(page.locator('.drawer-bg')).toBeVisible()

    const sidebar = page.locator('.sidebar-container')
    await expect(sidebar.locator('.el-menu-item-group__title', { hasText: /^系统管理$/ })).toBeVisible()
    await sidebar.getByText('角色管理', { exact: true }).click()
    await expect(page).toHaveURL(/#\/admin\/sys-role$/)
    await expect(page.locator('.drawer-bg')).toHaveCount(0)
  })
})
