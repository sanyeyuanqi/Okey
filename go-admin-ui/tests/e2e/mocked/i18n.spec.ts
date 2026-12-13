import { test, expect, type Page } from '@playwright/test'
import { authenticate, installApiMocks } from './fixtures'

/**
 * Switching language across the sidebar, breadcrumb and dictionary labels.
 *
 * The sidebar is the easy half -- it re-renders from the menu store and any
 * implementation gets it right. What fails silently is everything holding a
 * copy of a title made at a different time: the breadcrumb reads vue-router's
 * own matcher state, and useDict hands out options resolved once when the
 * request landed. Each of
 * those keeps working, in the old language, with nothing in the console.
 */
const switchTo = async(page: Page, label: string) => {
  await page.locator('#lang-select').click()
  await page.getByRole('menuitem', { name: label, exact: true }).click()
}

const openList = async(page: Page) => {
  await page.goto('/#/admin/sys-user')
  await expect(page.locator('.el-table').first()).toBeVisible({ timeout: 15000 })
  await page.locator('#loader-wrapper').waitFor({ state: 'detached', timeout: 10000 })
    .catch(() => { /* already gone */ })
}

test.describe('switching language', () => {
  test.beforeEach(async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
  })

  test('translates the sidebar without a reload', async({ page }) => {
    let reloaded = false
    page.on('framenavigated', frame => {
      if (frame === page.mainFrame()) reloaded = true
    })

    await openList(page)
    const sidebar = page.locator('.sidebar-container')
    // The fixture's title is 'User'; the language pack's is 'Accounts'.
    // Two different strings is what makes this assertion mean anything.
    await expect(sidebar).toContainText('User')

    reloaded = false
    await switchTo(page, 'English')

    await expect(sidebar).toContainText('Accounts')
    expect(reloaded, 'the page reloaded instead of re-rendering').toBe(false)
  })

  test('translates the breadcrumb, not just the sidebar', async({ page }) => {
    // The breadcrumb reads $route.matched[].meta.title -- router state, not the
    // Pinia menu tree. Anything that translated by rewriting the store would
    // leave this in the old language while the sidebar changed.
    await openList(page)
    const items = page.locator('#breadcrumb-container .el-breadcrumb__inner')
    await expect(items).toHaveText(['Admin', 'User'])

    await switchTo(page, 'English')
    await expect(items).toHaveText(['Admin', 'Accounts'])
  })

  test('translates a validation message that is already on screen', async({ page }) => {
    // The failure this is here for: a page declares `const rules = { ... }` at
    // setup, which runs once, so every message inside it is frozen in whichever
    // language the page was opened in. Nothing reports it -- validation keeps
    // working, the dialog keeps rejecting, the sentence under the field is just
    // in the wrong language. The five admin pages pass a computed instead, and
    // el-form revalidates when its rules change (validateOnRuleChange), which
    // is what repaints a message already rendered.
    //
    // Asserting on a message triggered *after* the switch would not catch it:
    // el-form-item's error text can also be repainted by remounting, and the
    // dialog reopening is enough to make that path look green.
    await openList(page)
    await page.getByRole('button', { name: '新增' }).click()

    // Located by visibility rather than by its title, which is one of the
    // things about to change.
    const dialog = page.locator('.el-dialog:visible')
    await expect(dialog).toContainText('添加用户')
    await dialog.getByRole('button', { name: '确 定' }).click()

    const errors = dialog.locator('.el-form-item__error')
    await expect(errors.filter({ hasText: '用户名称不能为空' })).toHaveCount(1)

    // Dispatched rather than clicked, and that is the one liberty this test
    // takes: el-dialog puts .el-overlay-dialog over the whole viewport at
    // z-index 2009, so the navbar switcher is genuinely unreachable by mouse
    // while the dialog is open. The event still lands on el-dropdown's own
    // handler, so everything after this line is the real path. A user meets the
    // same frozen rules by switching first and opening the dialog after --
    // which the tail of this test also checks.
    await page.locator('#lang-select').dispatchEvent('click')
    await page.getByRole('menuitem', { name: 'English', exact: true }).click()

    await expect(errors.filter({ hasText: 'Username is required' })).toHaveCount(1)
    await expect(errors.filter({ hasText: '用户名称不能为空' })).toHaveCount(0)

    // And the route a user does take: close, reopen, fail validation again.
    // Reopening does not re-run setup, so a frozen object would still be
    // handing out Chinese here.
    await dialog.getByRole('button', { name: 'Cancel' }).click()
    await expect(dialog).toHaveCount(0)
    await page.getByRole('button', { name: 'Add', exact: true }).click()

    await expect(dialog).toContainText('Add User')
    await dialog.getByRole('button', { name: 'OK' }).click()
    await expect(errors.filter({ hasText: 'Username is required' })).toHaveCount(1)
  })

  test('keeps the language across a reload', async({ page }) => {
    await openList(page)
    await switchTo(page, 'English')
    await expect(page.locator('.sidebar-container')).toContainText('Accounts')

    await page.reload()
    await expect(page.locator('.sidebar-container')).toContainText('Accounts', { timeout: 15000 })
  })

  test('leaves a menu with no translation showing its own title', async({ page }) => {
    // The single most likely thing to happen in a real deployment: menus the
    // operator created are not in menu.ts and never will be. PRD R2 and A5 say
    // they show their stored title -- not a blank, not 'menu.RenamedInAdminUi'.
    await page.goto('/#/admin/renamed-role')
    await expect(page.locator('.role-list')).toBeVisible({ timeout: 15000 })
    await page.locator('#loader-wrapper').waitFor({ state: 'detached', timeout: 10000 })
      .catch(() => { /* already gone */ })

    await switchTo(page, 'English')

    const sidebar = page.locator('.sidebar-container')
    await expect(sidebar).toContainText('Renamed')
    await expect(sidebar).not.toContainText('menu.')
  })

  test('translates Element Plus\'s own strings too', async({ page }) => {
    // Element Plus reads its locale from an injected config rather than from
    // vue-i18n. Passing it to app.use() -- which this project did -- fixes it
    // at boot, so the app would switch language around an untouched date picker
    // and pager.
    await openList(page)
    const pager = page.locator('.pagination-container')
    await expect(pager).toContainText('条/页')

    await switchTo(page, 'English')
    await expect(pager).toContainText('/page')
  })

  test('keeps the brand-only browser title when switching languages', async({ page }) => {
    await openList(page)
    await expect(page).toHaveTitle('Okey')

    await switchTo(page, 'English')
    await expect(page).toHaveTitle('Okey')
  })

  test('says so when the language pack cannot be loaded', async({ page }) => {
    // Each language other than the default is a separate chunk, and this
    // project is deployed to intranets and offline networks where a partial
    // deploy is a real possibility. The click used to discard its promise, so a
    // failed load did nothing at all -- no change, no message, just an
    // unhandled rejection in a console nobody has open.
    await openList(page)

    // Fails the request for the English pack, whatever it is named. In dev it
    // is served from src/lang; a build names it en-US.<hash>.js.
    await page.route(/en-US/, route => route.abort())

    await switchTo(page, 'English')

    await expect(page.locator('.el-message--error')).toBeVisible()
    // And the interface is still the language it was, rather than half-switched.
    await expect(page.locator('.sidebar-container')).toContainText('User')
    await expect(page.locator('.sidebar-container')).not.toContainText('Accounts')
  })

  test('confirms permission changes in English, box and buttons included', async({ page }) => {
    await page.goto('/#/admin/sys-role')
    await page.locator('.role-card').filter({ has: page.getByText('运营管理员', { exact: true }) }).click()
    await expect(page.locator('.permission-panel h3')).toHaveText('运营管理员')
    await expect(page.locator('.permission-panel .permission-pages')).toBeVisible()
    await switchTo(page, 'English')
    await expect(page.locator('.permission-panel .pages-title')).toContainText('Page access')
    await expect(page.locator('.permission-panel').getByPlaceholder('Search pages')).toBeVisible()
    await page.locator('.permission-panel .el-select').click()
    await page.getByRole('option', { name: 'All data', exact: true }).click()
    await page.getByRole('button', { name: 'Save permissions', exact: true }).click()
    const box = page.locator('.el-message-box')
    await expect(box.locator('.el-message-box__title')).toHaveText('Notice')
    await expect(box.locator('.el-message-box__message')).toContainText('Update permissions')
    await expect(box.getByRole('button', { name: 'OK' })).toBeVisible()
    await expect(box.getByRole('button', { name: 'Cancel' })).toBeVisible()
    await box.getByRole('button', { name: 'OK' }).click()
    await expect(page.locator('.el-message--success')).toContainText('Permissions saved')
  })

  test('retitles a dialog that is already open', async({ page }) => {
    // The title moved back into useForm's `title` option in this batch. The
    // option is read on every render, so a page that passes a computed follows
    // the switch -- a page that passes a plain t(...) would sit here in the old
    // language with the rest of the dialog in the new one.
    await openList(page)
    await page.getByRole('button', { name: '新增', exact: true }).click()

    const dialog = page.locator('.el-dialog:visible')
    await expect(dialog.locator('.el-dialog__title')).toHaveText('添加用户')

    await page.locator('#lang-select').dispatchEvent('click')
    await page.getByRole('menuitem', { name: 'English', exact: true }).click()

    await expect(dialog.locator('.el-dialog__title')).toHaveText('Add User')
  })

  test('translates the fixed-role permission panel without reopening it', async({ page }) => {
    await page.goto('/#/admin/sys-role')
    await expect(page.locator('.permission-panel')).toContainText('超级管理员为系统固定角色')
    await switchTo(page, 'English')
    await expect(page.locator('.roles-header h2')).toHaveText('Role Permissions')
    await expect(page.locator('.permission-panel')).toContainText('The super administrator is a fixed system role')
    await expect(page.locator('.role-list')).toContainText('1 accounts')
  })

  test('translates scope options on an already selected role', async({ page }) => {
    await page.goto('/#/admin/sys-role')
    await page.locator('.role-card').filter({ has: page.getByText('运营管理员', { exact: true }) }).click()
    await expect(page.locator('.permission-panel')).toContainText('数据范围')
    await switchTo(page, 'English')
    await expect(page.locator('.permission-panel')).toContainText('Data scope')
    await page.locator('.permission-panel .el-select').click()
    await expect(page.getByRole('option', { name: 'All data', exact: true })).toBeVisible()
    await expect(page.getByRole('option', { name: 'Own records only', exact: true })).toBeVisible()
  })

  test('asks about an unsaved role draft in the current language', async({ page }) => {
    await page.goto('/#/admin/sys-role')
    await page.locator('.role-card').filter({ has: page.getByText('运营管理员', { exact: true }) }).click()
    await page.locator('.permission-panel .el-select').click()
    await page.getByRole('option', { name: '全部数据', exact: true }).click()
    await switchTo(page, 'English')
    await page.locator('.role-card').filter({ has: page.getByText('供应商', { exact: true }) }).click()
    const box = page.locator('.el-message-box')
    await expect(box.locator('.el-message-box__title')).toHaveText('Notice')
    await expect(box.locator('.el-message-box__message')).toHaveText('This role has unsaved permission changes. Discard them and continue?')
    await expect(box.getByRole('button', { name: 'Discard changes' })).toBeVisible()
    await box.getByRole('button', { name: 'Cancel' }).click()
    await expect(page.locator('.permission-panel h3')).toHaveText('运营管理员')
  })

  test('translates the custom role creation entry', async({ page }) => {
    await page.goto('/#/admin/sys-role')
    await expect(page.locator('.role-card')).toHaveCount(4)
    await expect(page.getByRole('button', { name: '新建角色', exact: true })).toBeVisible()
    await switchTo(page, 'English')
    await expect(page.getByRole('button', { name: 'New Role', exact: true })).toBeVisible()
  })

  test('switches back', async({ page }) => {
    // Going one way can pass on a stale-but-correct-looking first render.
    await openList(page)
    await switchTo(page, 'English')
    await expect(page.locator('.sidebar-container')).toContainText('Accounts')

    await switchTo(page, '简体中文')
    await expect(page.locator('.sidebar-container')).not.toContainText('Accounts')
    await expect(page.locator('#breadcrumb-container')).not.toContainText('Accounts')
  })
})

/**
 * Which language a visitor lands in before they have chosen one.
 *
 * playwright.config.ts pins the suite to zh-CN, because every other spec
 * describes the Chinese interface. These override it -- this is the only place
 * the detection itself is exercised, and it is not a detail: with the config
 * unpinned, Playwright's default en-US made the dictionary assertions fail,
 * which is exactly what a real user with an English-language browser would
 * have seen after upgrading.
 */
test.describe('the login page', () => {
  // No authenticate() here: this is the one screen a visitor reaches before
  // having an account, and it is the single most visited page in the analytics.
  test.beforeEach(async({ page }) => { await installApiMocks(page) })

  test('can be switched before signing in', async({ page }) => {
    // The navbar switcher lives inside the layout, which this page is not part
    // of. Without one here, someone who cannot read Chinese is stopped at the
    // first screen -- there is nothing to click past.
    await page.goto('/#/login')
    await expect(page.locator('.brand-subtitle')).toHaveText('使用管理员账号登录控制台')

    await switchTo(page, 'English')
    await expect(page.locator('.brand-subtitle')).toHaveText('Log in to the console with an administrator account')
  })

  test('keeps the switcher reachable on a phone', async({ page }) => {
    // The hero is hidden below 768px and its footer below 860px, so a switcher
    // placed in either would vanish on exactly the screens with no other way
    // out. Asserted against the viewport rather than by eye.
    await page.setViewportSize({ width: 375, height: 812 })
    await page.goto('/#/login')

    const box = (await page.locator('#lang-select').boundingBox())!
    expect(box, 'switcher is not rendered at phone width').toBeTruthy()
    expect(box.x + box.width, 'switcher runs off the right edge').toBeLessThanOrEqual(375)
    expect(box.y, 'switcher sits above the viewport').toBeGreaterThanOrEqual(0)
  })
})

test.describe('on a phone', () => {
  test.use({ viewport: { width: 375, height: 812 }})

  test.beforeEach(async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
  })

  test('the switcher is still reachable', async({ page }) => {
    // The navbar hides the theme picker below 768px. The
    // switcher deliberately sits outside that block: someone whose interface is
    // in a language they cannot read has no other way out, and hiding it on a
    // phone would strand them on the device where it is hardest to recover.
    await page.goto('/#/admin/sys-user')
    await expect(page.locator('.pro-card').first()).toBeVisible({ timeout: 15000 })
    await page.locator('#loader-wrapper').waitFor({ state: 'detached', timeout: 10000 })
      .catch(() => { /* already gone */ })

    await expect(page.locator('#lang-select')).toBeVisible()
  })
})

test.describe('a visitor who has not picked a language', () => {
  test.beforeEach(async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
  })

  test.describe('with an English browser', () => {
    test.use({ locale: 'en-GB' })

    test('lands in English without touching the switcher', async({ page }) => {
      // en-GB, not en-US: the match is on the language subtag, so every English
      // region has to reach the one English pack we ship.
      await openList(page)
      await expect(page.locator('.sidebar-container')).toContainText('Accounts')
    })
  })

  test.describe('with a browser language we do not ship', () => {
    test.use({ locale: 'ja-JP' })

    test('falls back to Chinese rather than to a blank interface', async({ page }) => {
      await openList(page)
      const sidebar = page.locator('.sidebar-container')
      await expect(sidebar).toContainText('User')
      await expect(sidebar).not.toContainText('Accounts')
    })
  })
})
