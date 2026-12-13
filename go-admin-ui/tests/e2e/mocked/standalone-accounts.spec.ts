import { expect, test } from '@playwright/test'
import { authenticate, installApiMocks, menuTree, userInfo, userRows } from './fixtures'
import { json } from './support/crud'

const overview = {
  path: '/nasub',
  component: 'Layout',
  visible: '0',
  menuName: 'NaSubAdmin',
  title: '总览与账户',
  children: [
    {
      path: '/admin/admin-accounts',
      component: '/admin/admin-accounts/index',
      visible: '0',
      menuName: 'SysAdminAccounts',
      title: '管理员'
    },
    {
      path: '/nasub/admin/sub-accounts',
      component: '/nasub/admin/sub-accounts/index',
      visible: '0',
      menuName: 'NaSubAdminSubAccounts',
      title: '子账户管理'
    }
  ]
}

test.beforeEach(async({ context, page }) => {
  await authenticate(context)
  await installApiMocks(page)
  await page.route('**/api/v1/menurole*', async route => {
    await route.fulfill(json({ code: 200, data: [...menuTree.data, overview] }))
  })
  await page.route('**/api/v1/getinfo*', async route => {
    await route.fulfill(json({
      ...userInfo,
      data: { ...userInfo.data, permissions: [...userInfo.data.permissions, 'nasub:adminSubs:add', 'nasub:adminSubs:edit'] }
    }))
  })
})

test('opens the administrator page from the overview menu', async({ page }) => {
  await page.route('**/api/v1/sys-user/administrators?*', async route => {
    await route.fulfill(json({ code: 200, data: { list: userRows, count: userRows.length }}))
  })
  await page.goto('/#/admin/sys-user')
  await page.locator('.sidebar-container').getByText('管理员', { exact: true }).click()
  await expect(page).toHaveURL(/#\/admin\/admin-accounts$/)
  await expect(page.getByRole('heading', { name: '管理员', exact: true })).toBeVisible()
  await expect(page.locator('.el-table')).toContainText('tester')
  await page.getByRole('button', { name: '新建管理员', exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('新建管理员')
})

test('opens the subaccount page and creates an account under the chosen supplier', async({ page }) => {
  const rows = [{
    userId: 27, username: 'test-child', nickName: '子账户 A', parentId: 49,
    parentUsername: 'test-supplier', parentNickName: '供应商 A',
    channels: 4, usedUsd: 12.5, status: '2'
  }]
  await page.route('**/api/v1/nasub/users?*', async route => {
    await route.fulfill(json({ code: 200, data: { list: [{ userId: 49, username: 'test-supplier', nickName: '供应商 A', status: '2' }], count: 1 }}))
  })
  await page.route(/\/api\/v1\/nasub\/admin\/sub-accounts(?:\?|$)/, async route => {
    if (route.request().method() === 'POST') {
      const body = route.request().postDataJSON()
      expect(body).toEqual({ parentId: 49, username: 'new-child', nickName: '新子账户' })
      rows.push({ ...rows[0], ...body, userId: 28, channels: 0, usedUsd: 0 })
      await route.fulfill(json({ code: 200, data: 28 }))
      return
    }
    await route.fulfill(json({ code: 200, data: { list: rows, count: rows.length }}))
  })

  await page.goto('/#/admin/sys-user')
  await page.locator('.sidebar-container').getByText('子账户管理', { exact: true }).click()
  await expect(page).toHaveURL(/#\/nasub\/admin\/sub-accounts$/)
  await expect(page.getByRole('heading', { name: '子账户管理', exact: true })).toBeVisible()
  const row = page.getByRole('row', { name: /test-child/ })
  await expect(row).toContainText('test-supplier')
  await expect(row).toContainText('$12.5000')

  await page.getByRole('button', { name: '新增子账户', exact: true }).click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('textbox', { name: /账号$/ }).fill('new-child')
  await dialog.getByRole('textbox', { name: /名称$/ }).fill('新子账户')
  const confirm = dialog.getByRole('button', { name: /^确\s*定$/ })
  await confirm.click()
  await expect(dialog.locator('.el-form-item__error')).toContainText('请选择所属供应商')
  await dialog.locator('.el-select').click()
  await page.getByRole('option', { name: 'test-supplier · 供应商 A', exact: true }).click()
  await confirm.click()
  await expect(page.getByRole('row', { name: /new-child/ })).toBeVisible()
})
