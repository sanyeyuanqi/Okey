import { expect, test } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'
import { json } from './support/crud'

const menus = [{
  path: '/nasub-ops', component: 'Layout', visible: '0', menuName: 'NaSubAdminOpsDir', title: '配置与运维',
  children: [{ path: '/nasub/pools', component: '/nasub/pools/index', visible: '0', menuName: 'NaSubPools', title: '站点管理' }]
}]

test('creates a token instance and edits a saved password instance with only the selected credentials', async({ page, context }) => {
  await authenticate(context)
  await installApiMocks(page)
  const saved = {
    id: 17, name: '密码站点', base_url: 'https://legacy.example', dialect: 'newapi',
    login_mode: true, pat_set: true, accept_new: true, version: 1
  }
  const bearer = { ...saved, id: 19, name: '备用令牌站', base_url: 'https://backup.example', login_mode: false, auth_mode: 'bearer' }
  const writes: Record<string, unknown>[] = []
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({ ...userInfo, data: { ...userInfo.data, permissions: ['*:*:*'] }})))
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: menus })))
  await page.route(/\/api\/v1\/nasub\/pools(?:\/17)?(?:\?.*)?$/, async route => {
    if (route.request().method() === 'GET') {
      const data = new URL(route.request().url()).pathname.endsWith('/17') ? saved : { list: [saved, bearer], count: 2 }
      await route.fulfill(json({ code: 200, data }))
      return
    }
    writes.push(route.request().postDataJSON())
    await route.fulfill(json({ code: 200, data: { id: 18 }}))
  })

  await page.goto('/#/nasub/pools')
  const addressHeader = page.getByRole('columnheader', { name: '地址与认证方式', exact: true })
  await expect(addressHeader.locator('xpath=preceding-sibling::th[1]')).toHaveText('站点')
  const addressIndex = await addressHeader.evaluate(header => (header as HTMLTableCellElement).cellIndex)
  for (const [site, auth] of [[saved, 'New API（账号密码登录）'], [bearer, '标准 New API（Bearer Token）']] as const) {
    const cells = page.getByRole('row').filter({ hasText: site.name }).getByRole('cell')
    await expect(cells.nth(addressIndex - 1)).toHaveText(site.name)
    await expect(cells.nth(addressIndex).getByText(site.base_url, { exact: true })).toBeVisible()
    await expect(cells.nth(addressIndex).getByText(auth, { exact: true })).toBeVisible()
  }
  const instance = page.getByRole('row').filter({ hasText: saved.name })
  const edit = async() => {
    await instance.getByRole('button', { name: '更多操作' }).click()
    await page.getByRole('menuitem', { name: '修改' }).click()
  }
  await expect(instance.getByRole('button', { name: '更多操作' })).toBeVisible()
  await expect(instance.getByRole('button', { name: /测试连接|渠道模板/ })).toHaveCount(0)
  await page.getByRole('button', { name: /^新增/ }).click()
  const dialog = page.getByRole('dialog')
  const save = dialog.getByRole('button', { name: /^(?:确\s*定|保\s*存)$/ })
  const token = dialog.getByLabel(/访问令牌/)
  const userId = dialog.getByRole('spinbutton', { name: /New-API-User/i })
  const password = dialog.getByLabel('登录密码', { exact: true })
  const checkWidths = async() => {
    const panel = dialog.locator('.el-dialog')
    for (const [width, height] of [[390, 844], [2552, 1274]]) {
      await page.setViewportSize({ width, height })
      await expect.poll(async() => Math.round((await panel.boundingBox())?.width ?? 0))
        .toBe(Math.round(Math.min(520, width * 0.92)))
      expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
      await expect(save).toBeInViewport({ ratio: 1 })
    }
  }
  await checkWidths()
  await dialog.getByLabel('登录用户名', { exact: true }).fill('discarded-user')
  await password.fill('discarded-password')
  await dialog.getByText('New API（账号密码登录）', { exact: true }).click()
  await page.getByRole('option', { name: /Bearer Token/i }).click()
  await expect(password).toHaveCount(0)
  await expect(token).toBeVisible()
  await expect(userId).toHaveValue('1')
  await checkWidths()
  await dialog.getByLabel('名称', { exact: true }).fill('令牌站点')
  await dialog.getByLabel(/地址/).fill('https://standard.example')
  await token.fill('example-test-token')
  await userId.fill('42')
  await save.click()
  await expect(dialog).toBeHidden()
  expect(writes[0]).toMatchObject({ auth_mode: 'bearer', pat: 'example-test-token', new_api_user: 42 })
  expect(JSON.stringify(writes[0])).not.toContain('discarded-')

  await edit()
  await expect(password).toHaveValue('')
  await expect(token).toHaveCount(0)
  await dialog.getByLabel('名称', { exact: true }).fill('旧站点重命名')
  await save.click()
  await expect(dialog).toBeHidden()
  expect(writes[1]).toMatchObject({ name: '旧站点重命名', pat: '' })
  expect(writes[1]).not.toHaveProperty('new_api_user')

  await edit()
  await dialog.getByRole('combobox', { name: '平台类型' }).press('Enter')
  await page.getByRole('option', { name: /Bearer Token/i }).click()
  await save.click()
  await expect(dialog.locator('.el-form-item.is-error').filter({ hasText: '访问令牌' })).toBeVisible()
  expect(writes).toHaveLength(2)
  await token.fill('new-test-token')
  await save.click()
  await expect(dialog).toBeHidden()
  expect(writes[2]).toMatchObject({ auth_mode: 'bearer', pat: 'new-test-token', new_api_user: 1 })
})
