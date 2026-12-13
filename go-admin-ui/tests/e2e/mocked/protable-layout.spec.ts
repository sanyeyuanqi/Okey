import { test, expect } from '@playwright/test'
import { authenticate, installApiMocks } from './fixtures'

test.describe('desktop list page layout', () => {
  test.beforeEach(async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
    await page.setViewportSize({ width: 1280, height: 720 })
  })

  test('the controls and table occupy separate cards', async({ page }) => {
    await page.goto('/#/portal/subs')
    await expect(page.locator('.el-table__row').first()).toBeVisible()

    const search = await page.locator('.pro-table__search-panel').boundingBox()
    const data = await page.locator('.pro-table__data-panel').boundingBox()
    const gap = data!.y - (search!.y + search!.height)
    expect(gap, `panels are ${gap}px apart`).toBeGreaterThan(4)

    for (const panel of ['.pro-table__search-panel', '.pro-table__data-panel']) {
      const border = await page.locator(panel).evaluate(el => {
        const style = getComputedStyle(el)
        return { width: parseFloat(style.borderTopWidth), colour: style.borderTopColor }
      })
      expect(border.width, `${panel} has an edge`).toBeGreaterThan(0)
      expect(border.colour).not.toBe('rgba(0, 0, 0, 0)')
    }
  })

  test('fits filters and page actions on one line when there is room', async({ page }) => {
    await page.goto('/#/portal/subs')
    await expect(page.locator('.el-table__row').first()).toBeVisible()

    const bar = page.locator('.pro-table__search-panel .pro-table__command-bar')
    const search = bar.locator('form.pro-table__search--compact')
    const toolbar = bar.locator('.pro-table__search-toolbar')
    const fields = search.locator('.el-form-item')
    await expect(fields).toHaveCount(2)
    await expect(search.getByRole('button')).toHaveText(['搜索', '重置'])
    await expect(toolbar.getByRole('button')).toHaveText(['创建子账户', '刷新'])
    await expect(search.locator('button[type="submit"]')).toHaveText('搜索')
    await expect(search.getByRole('button', { name: '刷新' })).toHaveCount(0)

    const barBox = (await bar.boundingBox())!
    const firstField = (await fields.first().boundingBox())!
    const lastField = (await fields.last().boundingBox())!
    const submit = (await search.getByRole('button', { name: '搜索' }).boundingBox())!
    const reset = (await search.getByRole('button', { name: '重置' }).boundingBox())!
    const add = (await toolbar.getByRole('button', { name: '创建子账户' }).boundingBox())!
    const refresh = (await toolbar.getByRole('button', { name: '刷新' }).boundingBox())!

    expect(firstField.x - barBox.x).toBeLessThan(4)
    expect(submit.x).toBeGreaterThanOrEqual(lastField.x + lastField.width)
    expect(reset.x).toBeGreaterThanOrEqual(submit.x + submit.width)
    expect(add.x).toBeGreaterThanOrEqual(reset.x + reset.width)
    expect(refresh.x).toBeGreaterThanOrEqual(add.x + add.width)
    expect(Math.abs(refresh.x + refresh.width - barBox.x - barBox.width)).toBeLessThan(4)
    for (const control of [lastField, submit, reset, add, refresh]) {
      expect(Math.abs(control.y + control.height / 2 - (firstField.y + firstField.height / 2)))
        .toBeLessThan(8)
    }
  })

  test('wraps filters at narrower desktop widths and keeps them available', async({ page }) => {
    await page.setViewportSize({ width: 800, height: 720 })
    await page.goto('/#/portal/subs')
    await expect(page.locator('.el-table__row').first()).toBeVisible()

    const bar = page.locator('.pro-table__command-bar')
    const search = bar.locator('form.pro-table__search--compact')
    const fields = search.locator('.el-form-item')
    await expect(fields).toHaveCount(2)
    for (const field of await fields.all()) await expect(field).toBeVisible()
    await expect(search.getByRole('button')).toHaveText(['搜索', '重置'])
    await expect(bar.locator('.pro-table__search-toolbar').getByRole('button')).toHaveText(['创建子账户', '刷新'])

    const barBox = (await bar.boundingBox())!
    const first = (await fields.first().boundingBox())!
    const reset = search.getByRole('button', { name: '重置' })
    expect((await reset.boundingBox())!.y).toBeGreaterThan(first.y + first.height)
    for (const control of [fields.last(), reset]) {
      const box = (await control.boundingBox())!
      expect(box.x + box.width).toBeLessThanOrEqual(barBox.x + barBox.width + 1)
    }
  })
})
