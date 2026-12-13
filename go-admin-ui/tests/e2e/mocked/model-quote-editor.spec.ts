import { expect, test, type Locator, type Page } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'
import { json } from './support/crud'

interface ModelQuoteBatchCreate {
  groupIds: number[]
  channelType: number
  models: string[]
  rate: number
  priceUnit: string
  priceMode: string
  tiers: { fromAmount: number; rate: number }[]
  effectiveFrom: string
  effectiveTo: string | null
  note: string
}

type ModelQuote = Omit<ModelQuoteBatchCreate, 'groupIds' | 'models'> & {
  groupId: number
  model: string
  id: number
  updatedAt: string
  batchId: string
}

const groups = [{ id: 21, name: '北区合作组', supplierCount: 2 }, { id: 22, name: '南区合作组', supplierCount: 1 }]
const menus = [{ path: '/ops', component: 'Layout', visible: '0', menuName: 'NaSubAdminOpsDir', title: '配置与运维', children: [
  { path: '/nasub/model-quotes', component: '/nasub/model-quotes/index', visible: '0', menuName: 'NaSubModelQuotes', title: '模型折扣' }
] }]

async function setup(page: Page) {
  await authenticate(page.context())
  await installApiMocks(page)
  const quotes: ModelQuote[] = []
  const writes: ModelQuoteBatchCreate[] = []
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: menus })))
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({ ...userInfo, data: { ...userInfo.data, permissions: ['*:*:*'] }})))
  await page.route('**/api/v1/nasub/supplier-groups{,?*}', route => route.fulfill(json({ code: 200, data: groups })))
  await page.route('**/api/v1/nasub/model-quotes/options', route => route.fulfill(json({ code: 200, data: [
    { channelType: 1, models: ['*', 'demo-a', 'demo-b'] },
    { channelType: 24, models: ['gemini-demo'] }
  ] })))
  await page.route('**/api/v1/nasub/model-quotes?*', route => route.fulfill(json({ code: 200, data: quotes.filter(row => row.groupId === Number(new URL(route.request().url()).searchParams.get('groupId'))) })))
  await page.route('**/api/v1/nasub/model-quotes/history?*', route => route.fulfill(json({ code: 200, data: quotes.filter(q => q.groupId === 21).map(q => ({ ...q, quoteId: q.id, oldEndDate: null, actor: 'pricing-admin', action: 'created', createdAt: q.updatedAt })) })))
  await page.route('**/api/v1/nasub/model-quotes', route => {
    const data: ModelQuoteBatchCreate = route.request().postDataJSON()
    writes.push(data)
    const saved = data.groupIds.flatMap(groupId => data.models.map(model => ({
      groupId, model, channelType: data.channelType, rate: data.rate, priceUnit: data.priceUnit, priceMode: data.priceMode,
      tiers: data.tiers, effectiveFrom: data.effectiveFrom, effectiveTo: data.effectiveTo, note: data.note,
      updatedAt: new Date().toISOString(), batchId: `batch-${writes.length}`
    }))).map((row, i) => ({ ...row, id: quotes.length + i + 1 }))
    quotes.push(...saved)
    return route.fulfill(json({ code: 200, data: saved }))
  })
  await page.goto('/#/nasub/model-quotes?groupId=21')
  await page.getByRole('button', { name: '新增报价' }).click()
  return { dialog: page.getByRole('dialog', { name: '新增报价' }), writes }
}

async function chooseFamily(page: Page, dialog: Locator) {
  await dialog.locator('.el-select__wrapper').filter({ has: page.getByRole('combobox', { name: '模型系列' }) }).click()
  await page.getByRole('option', { name: /OpenAI\s*[(（]\s*openai_gpt\s*[)）]/i }).click()
}

async function save(page: Page, dialog: Locator) {
  await dialog.getByRole('button', { name: /^保\s*存$/ }).click()
  await page.locator('.el-message-box').getByRole('button', { name: /^确\s*定$/ }).click()
  await expect(dialog).toBeHidden()
}

test('saves one tiered discount for multiple groups and models and shows it in history', async({ page }) => {
  const { dialog, writes } = await setup(page)
  await dialog.locator('.el-select__wrapper').filter({ has: page.getByRole('combobox', { name: '供应商组' }) }).click()
  await page.getByRole('option', { name: /南区合作组/ }).click()
  await dialog.getByRole('combobox', { name: '供应商组' }).press('Escape')
  await chooseFamily(page, dialog)
  const picker = dialog.locator('.model-picker')
  await expect(picker.locator('.el-tag')).toHaveCount(0)
  const model = picker.getByRole('combobox', { name: '模型', exact: true })
  await picker.locator('.el-select__wrapper').click()
  await expect(page.getByRole('option', { name: 'demo-a', exact: true })).toBeVisible()
  await expect(page.getByRole('option')).toHaveText(['默认模型', 'demo-a', 'demo-b'])
  await model.press('Escape')
  await dialog.getByRole('button', { name: '反选' }).click()
  await expect(picker.locator('.el-tag')).toHaveText(['demo-a', 'demo-b'])
  await expect(dialog.getByRole('radio', { name: '统一价' })).toBeChecked()
  await expect(dialog.getByRole('radio', { name: '折扣', exact: true })).toBeChecked()
  await dialog.getByText('按累计金额分档', { exact: true }).first().click()
  const tiers = dialog.locator('.tier-line').filter({ has: page.getByRole('spinbutton') })
  const preview = dialog.locator('.tier-preview-segment')
  await expect(tiers).toHaveCount(2)
  const firstThreshold = tiers.first().getByRole('spinbutton').first()
  await expect(firstThreshold).toBeDisabled()
  await expect(firstThreshold).toHaveValue(/^0(?:\.0+)?$/)
  await expect(tiers.last().getByRole('spinbutton').first()).toHaveValue(/^1000(?:\.0+)?$/)
  await expect(tiers.first().locator('.tier-range-end')).toContainText('1,000')
  await expect(tiers.last().locator('.tier-range-end')).toContainText('以上')
  await expect(tiers.first().locator('.tier-remove')).toBeDisabled()
  await tiers.first().getByRole('spinbutton').last().fill('0.85')
  await tiers.last().getByRole('spinbutton').first().fill('100')
  await tiers.last().getByRole('spinbutton').last().fill('0.7')
  await dialog.locator('.tier-add').click()
  await expect(tiers).toHaveCount(3)
  await tiers.last().getByRole('spinbutton').first().fill('250')
  await tiers.last().getByRole('spinbutton').last().fill('0.6')
  await tiers.last().getByRole('spinbutton').last().press('Tab')
  await expect(tiers.nth(1).locator('.tier-range-end')).toContainText('250')
  await expect(preview).toHaveCount(3)
  await expect(preview.last().locator('.tier-preview-from')).toContainText('250')
  await expect(preview.last().locator('.tier-preview-price')).toContainText(/0\.6(?:0*)\s*×/)
  await tiers.last().locator('.tier-remove').click()
  await expect(preview).toHaveCount(2)
  await expect(tiers.first().locator('.tier-range-end')).toContainText('100')
  await expect(tiers.last().locator('.tier-range-end')).toContainText('以上')
  await save(page, dialog)
  expect(writes).toHaveLength(1)
  expect(writes[0]).toMatchObject({ groupIds: [21, 22], models: ['demo-a', 'demo-b'], priceUnit: 'discount', priceMode: 'tiered', tiers: [{ fromAmount: 0, rate: 0.85 }, { fromAmount: 100, rate: 0.7 }] })
  const card = page.locator('.series-card')
  await expect(card).toContainText('demo-a')
  await expect(card).toContainText('demo-b')
  await expect(card).toContainText('0.85')
  await page.getByRole('button', { name: '修改历史' }).click()
  await expect(page.getByRole('dialog', { name: '修改历史' })).toContainText('pricing-admin')
})

test('a narrow screen can switch from tiered CNY to flat CNY and save one price', async({ page }) => {
  await page.setViewportSize({ width: 390, height: 700 })
  const { dialog, writes } = await setup(page)
  await chooseFamily(page, dialog)
  await dialog.getByText('按累计金额分档', { exact: true }).first().click()
  await dialog.getByText('元/刀', { exact: true }).click()
  await expect(dialog.getByRole('radio', { name: '按累计金额分档' })).toBeChecked()
  const editor = dialog.locator('.tier-editor')
  await expect(editor).toBeVisible()
  const fitsWidth = await editor.evaluate(element => element.scrollWidth <= element.clientWidth + 1)
  expect(fitsWidth).toBe(true)
  await dialog.getByText('统一价', { exact: true }).click()
  await expect(dialog.locator('.tier-editor')).toHaveCount(0)
  await dialog.getByRole('spinbutton', { name: '价格' }).fill('6.25')
  await dialog.getByRole('button', { name: /^保\s*存$/ }).click()
  await expect(dialog.getByText(/请选择至少一个有效模型/)).toBeVisible()
  expect(writes).toHaveLength(0)
  const model = dialog.getByRole('combobox', { name: '模型', exact: true })
  await dialog.locator('.model-picker .el-select__wrapper').click()
  await page.getByRole('option', { name: 'demo-b', exact: true }).click()
  await model.press('Escape')
  const bounds = await dialog.boundingBox()
  expect(bounds!.x).toBeGreaterThanOrEqual(0)
  expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(391)
  const button = dialog.getByRole('button', { name: /^保\s*存$/ })
  await button.scrollIntoViewIfNeeded()
  await expect(button).toBeInViewport()
  await save(page, dialog)
  expect(writes[0]).toMatchObject({ groupIds: [21], models: ['demo-b'], rate: 6.25, priceUnit: 'cny_per_usd', priceMode: 'flat', tiers: [] })
  await expect(page.locator('.series-card')).toContainText('6.25')
})

test('shows CNY per USD on each tier in the preview, confirmation, quote and history', async({ page }) => {
  const { dialog, writes } = await setup(page)
  await chooseFamily(page, dialog)
  await dialog.getByRole('button', { name: '反选' }).click()
  await dialog.getByText('元/刀', { exact: true }).click()
  await dialog.getByText('按累计金额分档', { exact: true }).click()
  const tiers = dialog.locator('.tier-line').filter({ has: page.getByRole('spinbutton') })
  await tiers.first().getByRole('spinbutton').last().fill('12.5')
  await tiers.last().getByRole('spinbutton').last().fill('9')
  await tiers.last().getByRole('spinbutton').last().press('Tab')
  const firstPrice = /12\.50*\s*元\/刀/
  const secondPrice = /9(?:\.0+)?\s*元\/刀/
  const preview = dialog.locator('.tier-preview-price')
  await expect(preview.first()).toContainText(firstPrice)
  await expect(preview.last()).toContainText(secondPrice)
  await dialog.getByRole('button', { name: /^保\s*存$/ }).click()
  const confirmation = page.locator('.el-message-box')
  await expect(confirmation).toContainText(firstPrice)
  await expect(confirmation).toContainText(secondPrice)
  await confirmation.getByRole('button', { name: /^确\s*定$/ }).click()
  await expect(dialog).toBeHidden()
  expect(writes).toHaveLength(1)
  expect(writes[0]).toMatchObject({ priceUnit: 'cny_per_usd', priceMode: 'tiered', tiers: [{ fromAmount: 0, rate: 12.5 }, { fromAmount: 1000, rate: 9 }] })
  const card = page.locator('.series-card')
  await expect(card).toContainText(firstPrice)
  await expect(card).toContainText(secondPrice)
  await page.getByRole('button', { name: '修改历史' }).click()
  const history = page.getByRole('dialog', { name: '修改历史' })
  await expect(history).toContainText(firstPrice)
  await expect(history).toContainText(secondPrice)
})

test('finds a model family by its code and saves only models from the newly selected family', async({ page }) => {
  const { dialog, writes } = await setup(page)
  await chooseFamily(page, dialog)
  await dialog.locator('.model-picker .el-select__wrapper').click()
  await page.getByRole('option', { name: '默认模型', exact: true }).click()
  await dialog.getByRole('combobox', { name: '模型', exact: true }).press('Escape')
  await dialog.getByRole('button', { name: '反选' }).click()
  await expect(dialog.locator('.model-picker .el-tag')).toHaveText(['默认模型', 'demo-a', 'demo-b'])

  const family = dialog.getByRole('combobox', { name: '模型系列' })
  await family.click()
  await family.fill('google_as_gemini')
  const google = page.getByRole('option', { name: /(?:Google AI Studio|Gemini)\s*[(（]\s*google_as_gemini\s*[)）]/i })
  await expect(google).toBeVisible()
  await expect(page.getByRole('option', { name: /openai_gpt/i })).toBeHidden()
  await google.click()
  await expect(dialog.locator('.model-picker .el-tag')).toHaveCount(0)
  await dialog.getByRole('button', { name: '反选' }).click()
  await expect(dialog).toContainText('gemini-demo')
  await dialog.getByRole('spinbutton', { name: '价格' }).fill('0.8')
  await save(page, dialog)
  expect(writes).toHaveLength(1)
  expect(writes[0]).toMatchObject({ channelType: 24, models: ['gemini-demo'], rate: 0.8 })
})

test('saves an explicitly selected family default with specific models', async({ page }) => {
  const { dialog, writes } = await setup(page)
  await chooseFamily(page, dialog)
  const picker = dialog.locator('.model-picker')
  const model = picker.getByRole('combobox', { name: '模型', exact: true })
  await picker.locator('.el-select__wrapper').click()
  await model.fill('默认模型')
  await expect(page.getByRole('option')).toHaveText(['默认模型'])
  await page.getByRole('option', { name: '默认模型', exact: true }).click()
  await model.fill('demo-a')
  await page.getByRole('option', { name: 'demo-a', exact: true }).click()
  await model.press('Escape')
  await picker.getByRole('button', { name: '反选' }).click()
  await expect(picker.locator('.el-tag')).toHaveText(['默认模型', 'demo-b'])
  await dialog.getByRole('spinbutton', { name: '价格' }).fill('0.75')
  await dialog.getByRole('button', { name: /^保\s*存$/ }).click()
  const confirmation = page.locator('.el-message-box')
  await expect(confirmation).toContainText('默认模型')
  await expect(confirmation).toContainText('demo-b')
  await confirmation.getByRole('button', { name: /^确\s*定$/ }).click()
  await expect(dialog).toBeHidden()
  expect(writes).toHaveLength(1)
  expect(writes[0]).toMatchObject({ channelType: 1, models: ['*', 'demo-b'], rate: 0.75 })
  const card = page.locator('.series-card')
  await expect(card.locator('.series-header')).toContainText('默认折扣')
  await expect(card).toContainText('demo-b')
  await page.getByRole('button', { name: '修改历史' }).click()
  await expect(page.getByRole('dialog', { name: '修改历史' })).toContainText('默认模型')
})

test('rejects a typed wildcard and accepts a custom model name', async({ page }) => {
  const { dialog, writes } = await setup(page)
  await chooseFamily(page, dialog)
  const model = dialog.getByRole('combobox', { name: '模型', exact: true })
  await dialog.locator('.model-picker .el-select__wrapper').click()
  await expect(page.getByRole('option', { name: 'demo-a', exact: true })).toBeVisible()
  await model.fill('*')
  await expect(page.getByRole('option', { name: 'demo-a', exact: true })).toBeHidden()
  await expect(page.getByRole('option', { name: '*', exact: true })).toHaveCount(0)
  await model.press('Enter')
  await expect(dialog.locator('.model-picker .el-tag')).toHaveCount(0)
  await model.fill('vendor/Custom-Model')
  await page.getByRole('option', { name: 'vendor/Custom-Model', exact: true }).click()
  await model.press('Escape')
  await dialog.getByRole('spinbutton', { name: '价格' }).fill('0.9')
  await save(page, dialog)
  expect(writes).toHaveLength(1)
  expect(writes[0].models).toEqual(['vendor/Custom-Model'])
})
