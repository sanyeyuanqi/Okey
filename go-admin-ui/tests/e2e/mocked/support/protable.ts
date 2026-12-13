import type { Locator, Page } from '@playwright/test'

export async function clickOverflowAction(page: Page, row: Locator, name: string) {
  await row.getByRole('button', { name: '更多', exact: true }).click()
  await page.locator('.pro-table__actions-flyout').getByRole('button', { name, exact: true }).click()
}
