import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { authenticate, installApiMocks } from './fixtures'

/**
 * The colour scheme, and the two places that have to agree about it.
 *
 * The dark palette and Element Plus's dark variable sheet were both in the tree
 * for a long time with nothing to turn them on -- no code anywhere put the
 * `dark` class on <html> -- so they were maintained without ever rendering.
 * These tests exist so that cannot happen again quietly.
 *
 * The awkward part is that the decision is made twice: a snippet in index.html
 * paints before any CSS parses, and src/utils/color-scheme.ts owns it from then
 * on. They read the same key and the same rules, and the test that matters most
 * here is the one that checks they do not disagree.
 */

const luminance = (colour: string): number => {
  const [r, g, b] = colour.match(/[\d.]+/g)!.slice(0, 3).map(Number)
  const channel = (v: number) => {
    const s = v / 255
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  }
  return 0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b)
}

const surfaces = (page: Page) => page.evaluate(() => ({
  hasDarkClass: document.documentElement.classList.contains('dark'),
  body: getComputedStyle(document.body).backgroundColor,
  container: getComputedStyle(document.querySelector('.app-main') ?? document.body).backgroundColor,
  text: getComputedStyle(document.body).color
}))

const open = async(page: Page, stored?: string) => {
  await page.addInitScript(value => {
    localStorage.setItem('app_info', JSON.stringify({ sys_app_name: 'AI 供应商系统' }))
    if (value) localStorage.setItem('color-scheme', value)
  }, stored ?? '')
  await page.goto('/#/admin/sys-role')
  await page.waitForSelector('.navbar')
}

test.describe('colour scheme', () => {
  test.beforeEach(async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
  })

  test('a stored dark preference is applied before anything renders', async({ page }) => {
    await open(page, 'dark')

    const s = await surfaces(page)
    expect(s.hasDarkClass).toBe(true)
    // The point of the snippet in index.html: the class is on <html> from the
    // first parsed byte, not after the bundle boots.
    expect(luminance(s.body), `body ${s.body}`).toBeLessThan(0.1)
  })

  test('index.html and the token file agree about the page background', async({ page }) => {
    // index.html carries its own copy of the body colour, because the page needs
    // one before the stylesheet exists. A copy can drift: this one held
    // #f0f1f5 -- the previous palette's grey -- long after the tokens moved on,
    // and had no dark branch at all, so dark mode kept a light page under it.
    await open(page, 'dark')
    const dark = await page.evaluate(() => ({
      body: getComputedStyle(document.body).backgroundColor,
      token: getComputedStyle(document.documentElement).getPropertyValue('--ga-bg-body').trim()
    }))
    expect(dark.body).toBe(await page.evaluate(t => {
      const probe = document.createElement('div')
      probe.style.backgroundColor = t
      document.body.append(probe)
      const resolved = getComputedStyle(probe).backgroundColor
      probe.remove()
      return resolved
    }, dark.token))
  })

  test('a stored light preference stays light', async({ page }) => {
    await open(page, 'light')

    const s = await surfaces(page)
    expect(s.hasDarkClass).toBe(false)
    expect(luminance(s.body), `body ${s.body}`).toBeGreaterThan(0.7)
  })

  test('switches between white and pure black and remembers the choice', async({ page }) => {
    await page.emulateMedia({ colorScheme: 'light' })
    await open(page)
    const switcher = page.getByRole('switch', { name: '纯黑主题', exact: true })
    await expect(switcher).toHaveAttribute('aria-checked', 'false')
    await switcher.click()
    await expect(switcher).toHaveAttribute('aria-checked', 'true')
    await expect(page.locator('.app-main')).toHaveCSS('background-color', 'rgb(0, 0, 0)')
    await expect(page.locator('.sidebar-container')).toHaveCSS('background-color', 'rgb(0, 0, 0)')

    await page.reload()
    await expect(switcher).toHaveAttribute('aria-checked', 'true')
    await expect(page.locator('.app-main')).toHaveCSS('background-color', 'rgb(0, 0, 0)')

    await switcher.press('Space')
    await expect(switcher).toHaveAttribute('aria-checked', 'false')
    await expect(page.locator('.navbar')).toHaveCSS('background-color', 'rgb(255, 255, 255)')
    await page.emulateMedia({ colorScheme: 'dark' })
    await page.reload()
    await expect(page.locator('.navbar')).toHaveCSS('background-color', 'rgb(255, 255, 255)')
  })

  test('an unset preference follows the operating system', async({ page, browser }) => {
    await page.emulateMedia({ colorScheme: 'light' })
    await open(page)
    // Nothing stored, and this context reports a light OS
    expect((await surfaces(page)).hasDarkClass).toBe(false)
    const switcher = page.getByRole('switch', { name: '纯黑主题', exact: true })
    await expect(switcher).toHaveAttribute('aria-checked', 'false')
    await page.emulateMedia({ colorScheme: 'dark' })
    await expect(switcher).toHaveAttribute('aria-checked', 'true')

    const dark = await browser.newContext({ colorScheme: 'dark' })
    const darkPage = await dark.newPage()
    await authenticate(dark)
    await installApiMocks(darkPage)
    await darkPage.goto('/#/admin/sys-role')
    await darkPage.waitForSelector('.navbar')

    expect(await darkPage.evaluate(() =>
      document.documentElement.classList.contains('dark')
    )).toBe(true)
    await dark.close()
  })
})
