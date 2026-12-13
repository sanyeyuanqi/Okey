import { expect, test, type Locator, type Page } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'
import { json } from './support/crud'

const modelMenu = {
  path: '/nasub-ops', component: 'Layout', visible: '0', menuName: 'NaSubAdminOpsDir', title: '配置与运维',
  children: [
    { path: '/nasub/pools', component: '/nasub/pools/index', visible: '0', menuName: 'NaSubPools', title: '站点管理' },
    { path: '/nasub/type-models', component: '/nasub/type-models/index', visible: '0', menuName: 'NaSubTypeModels', title: '模型配置' },
    { path: '/nasub/channel-groups', component: '/nasub/channel-groups/index', visible: '0', menuName: 'NaSubChannelGroups', title: '渠道分组' }
  ]
}

const retiredCategoryCodes = [
  'aws_new', 'awsp', 'aws_sts', 'claude_max', 'openrouter_jev', 'openrouter_enterprise_gemini',
  'openrouter_gpt', 'openrouter_gemini'
]

interface ModelLists {
  models: string
  disabled: string
}

interface ModelRow extends ModelLists {
  channelType: number
  displayName?: string
}

interface CategoryRow extends ModelLists {
  code: string
  name: string
}

interface PlatformDetails {
  name: string
  code?: string
  categoryCodes: string[]
}

interface PlatformRow extends PlatformDetails {
  id: number
  code: string
  enabled: boolean
}

type PlatformSeed = Omit<PlatformRow, 'enabled'> & { enabled?: boolean }

interface CategoryModelMapping {
  model: string
  upstreamModel: string
}

async function mockAwsRegions(page: Page) {
  let settings = { buckets: [
    { code: 'us', enabled: true, regions: ['us-east-1', 'us-west-2'] },
    { code: 'eu', enabled: false, regions: ['eu-west-1'] },
    { code: 'global', enabled: false, regions: ['ap-northeast-1'] }
  ] }
  const writes: typeof settings[] = []
  await page.route(/\/api\/v1\/nasub\/aws-regions(?:\?.*)?$/, route => {
    if (route.request().method() === 'PUT') {
      settings = route.request().postDataJSON()
      writes.push(settings)
    } else {
      expect(route.request().method()).toBe('GET')
    }
    return route.fulfill(json({ code: 200, data: settings }))
  })
  return writes
}

async function mockCategoryModelMappings(page: Page) {
  const populated: Record<string, CategoryModelMapping[]> = {
    openai_gpt: [{ model: 'gpt-4o', upstreamModel: 'gpt-4o-2024-08-06' }],
    openrouter_claude: [
      { model: 'gpt-5', upstreamModel: 'openai/gpt-5' },
      { model: 'claude-sonnet-4.5', upstreamModel: 'anthropic/claude-sonnet-4.5' }
    ],
    azure_claude: [{ model: 'claude-sonnet', upstreamModel: 'claude-sonnet-4' }]
  }
  const categoryCodes = [
    'openai_gpt', 'azure_gpt', 'anthropic_claude', 'openrouter_claude', 'google_as_gemini', 'aws_bedrock',
    'google_vt_gemini', 'azure_claude', 'vercel_claude', 'anthropic_enterprise', 'google_vt_claude'
  ]
  const rows = categoryCodes.map(categoryCode => ({ categoryCode, mappings: populated[categoryCode] ?? [] }))
  const writes: typeof rows = []
  await page.route(/\/api\/v1\/nasub\/category-model-mappings(?:\?.*)?$/, route => {
    expect(route.request().method()).toBe('GET')
    return route.fulfill(json({ code: 200, data: rows }))
  })
  await page.route(/\/api\/v1\/nasub\/category-model-mappings\/[^/?]+(?:\?.*)?$/, route => {
    const request = route.request()
    expect(request.method()).toBe('PUT')
    const categoryCode = decodeURIComponent(new URL(request.url()).pathname.split('/').at(-1)!)
    const row = rows.find(item => item.categoryCode === categoryCode)
    if (!row) return route.fulfill(json({ code: 400, msg: 'Unknown channel category' }))
    const payload = request.postDataJSON() as Pick<typeof row, 'mappings'>
    expect(payload).toEqual({ mappings: expect.any(Array) })
    row.mappings = payload.mappings
    writes.push({ categoryCode, mappings: row.mappings })
    return route.fulfill(json({ code: 200, data: row }))
  })
  return { writes }
}

async function mockPlatforms(page: Page, initial: PlatformSeed[] = []) {
  const platforms: PlatformRow[] = initial.map(row => ({ ...row, enabled: row.enabled ?? true }))
  const creates: PlatformDetails[] = []
  const updates: PlatformRow[] = []
  const statusWrites: Pick<PlatformRow, 'id' | 'enabled'>[] = []
  const removes: number[] = []
  let nextId = Math.max(0, ...platforms.map(platform => platform.id)) + 1
  let nextStatusResult: Promise<boolean> | undefined

  function holdNextStatus() {
    let finish!: (success: boolean) => void
    nextStatusResult = new Promise(resolve => {
      finish = resolve
    })
    return finish
  }

  await page.route(/\/api\/v1\/nasub\/model-platforms(?:\?.*)?$/, route => {
    const request = route.request()
    if (request.method() === 'GET') return route.fulfill(json({ code: 200, data: platforms }))

    expect(request.method()).toBe('POST')
    const details = request.postDataJSON() as PlatformDetails
    creates.push(details)
    const id = nextId++
    const row = { ...details, id, code: details.code?.trim() || 'platform_' + id, enabled: true }
    platforms.push(row)
    return route.fulfill(json({ code: 200, data: row }))
  })

  await page.route(/\/api\/v1\/nasub\/model-platforms\/\d+(?:\?.*)?$/, route => {
    const request = route.request()
    const id = Number(new URL(request.url()).pathname.split('/').at(-1))
    const index = platforms.findIndex(row => row.id === id)
    if (index < 0) return route.fulfill(json({ code: 404, msg: 'Unknown platform' }))

    if (request.method() === 'PUT') {
      const details = request.postDataJSON() as PlatformDetails
      const row = {
        ...details, id, code: details.code?.trim() || platforms[index].code, enabled: platforms[index].enabled
      }
      updates.push(row)
      platforms[index] = row
      return route.fulfill(json({ code: 200, data: row }))
    }

    expect(request.method()).toBe('DELETE')
    removes.push(id)
    platforms.splice(index, 1)
    return route.fulfill(json({ code: 200, data: null }))
  })

  await page.route(/\/api\/v1\/nasub\/model-platforms\/\d+\/status(?:\?.*)?$/, async route => {
    const request = route.request()
    expect(request.method()).toBe('PUT')
    const id = Number(new URL(request.url()).pathname.split('/').at(-2))
    const index = platforms.findIndex(platform => platform.id === id)
    if (index < 0) return route.fulfill(json({ code: 404, msg: 'Unknown platform' }))
    const data = request.postDataJSON() as Pick<PlatformRow, 'enabled'>
    expect(data).toEqual({ enabled: expect.any(Boolean) })
    statusWrites.push({ id, enabled: data.enabled })
    const result = nextStatusResult
    nextStatusResult = undefined
    if (result && !(await result)) return route.fulfill(json({ code: 500, msg: '模拟平台状态请求失败' }))
    const row = { ...platforms[index], enabled: data.enabled }
    platforms[index] = row
    return route.fulfill(json({ code: 200, data: row }))
  })

  return { platforms, creates, updates, statusWrites, holdNextStatus, removes }
}

async function mockModelConfig(page: Page, editable = true) {
  await installApiMocks(page)
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: [modelMenu] })))
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
    ...userInfo,
    data: {
      ...userInfo.data,
      permissions: editable ? [...userInfo.data.permissions, 'nasub:type-models:edit'] : []
    }
  })))
  const rows: ModelRow[] = [
    { channelType: 1, models: 'gpt-4o,gpt-4o-mini,legacy-disabled', disabled: 'legacy-disabled' },
    { channelType: 14, models: 'claude-sonnet-4', disabled: '' }
  ]
  const categories: CategoryRow[] = [
    { code: 'azure_claude', name: 'Azure Claude', models: '', disabled: '' },
    { code: 'vercel_claude', name: 'Vercel Claude', models: '', disabled: '' },
    { code: 'anthropic_enterprise', name: 'Anthropic 企业订阅号', models: '', disabled: '' },
    { code: 'google_vt_claude', name: 'Vertex AI Claude', models: '', disabled: '' }
  ]
  const reads: URLSearchParams[] = []
  const writes: { key: number | string; data: ModelLists }[] = []
  await page.route(/\/api\/v1\/nasub\/type-models(?:\?.*)?$/, route => {
    const query = new URL(route.request().url()).searchParams
    reads.push(query)
    const data = query.get('includeCategories') === 'true'
      ? [...rows, ...categories.map(category => ({ ...category, channelType: 0 }))]
      : rows
    return route.fulfill(json({ code: 200, data }))
  })
  await page.route(/\/api\/v1\/nasub\/type-models\/[^/?]+(?:\?.*)?$/, route => {
    expect(route.request().method()).toBe('PUT')
    const segment = new URL(route.request().url()).pathname.split('/').at(-1)!
    const key = /^\d+$/.test(segment) ? Number(segment) : segment
    const data = route.request().postDataJSON() as ModelLists
    writes.push({ key, data })
    if (typeof key === 'number') {
      const row = rows.find(item => item.channelType === key)
      if (row) Object.assign(row, data)
      else rows.push({ channelType: key, ...data })
    } else {
      const category = categories.find(item => item.code === key)
      if (!category) return route.fulfill(json({ code: 400, msg: 'Unknown channel category' }))
      Object.assign(category, data)
    }
    return route.fulfill(json({ code: 200, data: null }))
  })
  await page.route('**/api/v1/nasub/channel-groups*', route => route.fulfill(json({ code: 200, data: [] })))
  return { rows, categories, reads, writes }
}

const modelModeGroup = (page: Page, name: string) => page.getByRole('group', { name: name + ' 显示方式', exact: true })
const modelCard = (page: Page, name: string) => page.locator('.model-config-card').filter({ has: modelModeGroup(page, name) })
const modelMode = (page: Page, name: string, mode: '标签' | 'TXT') => modelModeGroup(page, name)
  .getByRole('button', { name: mode, exact: true })
const modelText = (page: Page, name: string) => modelCard(page, name).getByRole('textbox', { name, exact: true })
const modelTag = (page: Page, name: string, model: string) => modelCard(page, name)
  .getByRole('list', { name: name + ' 模型标签', exact: true }).getByText(model, { exact: true })
const openAIReady = (page: Page) => modelTag(page, 'OpenAI', 'gpt-4o-mini')
const parts = (value: string) => value.split(/[\n,]/).map(name => name.trim()).filter(Boolean)
const mappingTab = (page: Page) => page.getByRole('tab', { name: '分类模型映射', exact: true })
const mappingPanel = (page: Page) => page.getByRole('tabpanel', { name: '分类模型映射', exact: true })
const redirectTab = (page: Page) => page.getByRole('tab', { name: 'AWS 模型重定向', exact: true })
const redirectPanel = (page: Page) => page.getByRole('tabpanel', { name: 'AWS 模型重定向', exact: true })
const mappingNavigation = (page: Page) => mappingPanel(page).getByRole('navigation', { name: '平台与渠道分类', exact: true })
const mappingEditor = (page: Page) => mappingPanel(page).getByRole('textbox', { name: 'JSON', exact: true })
const mappingMode = (page: Page, name: 'JSON' | '可视化') => mappingPanel(page)
  .getByRole('group', { name: '编辑模式', exact: true }).getByRole('button', { name, exact: true })
const mappingSource = (page: Page) => mappingPanel(page).getByLabel('请求模型名称', { exact: true })
const mappingTarget = (page: Page) => mappingPanel(page).getByLabel('上游模型名称', { exact: true })

async function chooseMappingCategory(page: Page, name: string) {
  const category = mappingNavigation(page).getByRole('button', { name, exact: true })
  await category.click()
  await expect(category).toHaveAttribute('aria-current', 'true')
}

async function expectMapping(editor: Locator, expected: Record<string, string>) {
  await expect.poll(async() => {
    const value = await editor.inputValue()
    try {
      return JSON.parse(value)
    } catch {
      return null
    }
  }).toEqual(expected)
}

test.beforeEach(async({ context }) => {
  await authenticate(context)
})

test('opens standalone model configuration with the model list selected', async({ page }) => {
  await page.setViewportSize({ width: 1440, height: 960 })
  const { writes } = await mockModelConfig(page)
  await page.goto('/#/nasub/type-models')

  await expect(page.getByRole('heading', { name: '模型配置', exact: true })).toBeVisible()
  await expect(page.getByRole('tab', { name: '模型列表', exact: true })).toHaveAttribute('aria-selected', 'true')
  await expect(modelMode(page, 'OpenAI', '标签')).toHaveAttribute('aria-pressed', 'true')
  await expect(openAIReady(page)).toBeVisible()
  await expect(modelTag(page, 'Anthropic 官方', 'claude-sonnet-4')).toBeVisible()
  await expect(modelText(page, 'OpenAI')).toHaveCount(0)
  await modelMode(page, 'OpenAI', 'TXT').click()
  await expect(modelMode(page, 'OpenAI', 'TXT')).toHaveAttribute('aria-pressed', 'true')
  await expect(modelText(page, 'OpenAI')).toHaveValue(/gpt-4o-mini/)
  await expect(modelMode(page, 'Anthropic 官方', '标签')).toHaveAttribute('aria-pressed', 'true')
  await expect(modelTag(page, 'Anthropic 官方', 'claude-sonnet-4')).toBeVisible()
  await expect(modelText(page, 'Anthropic 官方')).toHaveCount(0)
  await modelMode(page, 'OpenAI', '标签').click()
  await expect(openAIReady(page)).toBeVisible()
  const channelCodes = [
    ['OpenAI', 'openai_gpt'], ['Azure GPT', 'azure_gpt'], ['Anthropic 官方', 'anthropic_claude'],
    ['OpenRouter', 'openrouter_claude'], ['Gemini', 'google_as_gemini'], ['AWS', 'aws_bedrock'], ['Vertex AI', 'google_vt_gemini'],
    ['Anthropic 企业订阅号', 'anthropic_enterprise'], ['Vertex AI Claude', 'google_vt_claude']
  ]
  for (const [name, code] of channelCodes) {
    const card = modelCard(page, name)
    await expect(card).toBeVisible()
    await expect(card.getByText(`(${code})`, { exact: true })).toBeVisible()
  }
  for (const code of retiredCategoryCodes) {
    await expect(page.locator('.model-config-grid').getByText('(' + code + ')', { exact: true })).toHaveCount(0)
  }
  await expect(page.getByRole('navigation', { name: '主导航' }).getByRole('menuitem', { name: '模型配置', exact: true })).toBeVisible()
  await expect(page.locator('.site-operations-nav')).toHaveCount(0)

  const search = page.getByRole('textbox', { name: '搜索渠道名称或代码', exact: true })
  await search.fill('openai_gpt')
  await expect(modelCard(page, 'OpenAI')).toBeVisible()
  await expect(page.locator('.model-config-card')).toHaveCount(1)
  await search.fill('anthropic_enterprise')
  await expect(modelCard(page, 'Anthropic 企业订阅号')).toBeVisible()
  await expect(page.locator('.model-config-card')).toHaveCount(1)
  await search.fill('google_as_gemini')
  await expect(modelCard(page, 'Gemini')).toBeVisible()
  await expect(page.locator('.model-config-card')).toHaveCount(1)
  await search.fill('google_vt_')
  await expect(modelCard(page, 'Vertex AI')).toBeVisible()
  await expect(modelCard(page, 'Vertex AI Claude')).toBeVisible()
  await expect(page.locator('.model-config-card')).toHaveCount(2)
  await search.clear()

  await page.getByRole('button', { name: '管理模型', exact: true }).click()
  const manager = page.getByRole('dialog', { name: '管理模型', exact: true })
  await expect(manager.getByRole('columnheader', { name: '渠道类型', exact: true }).first()).toBeVisible()
  await manager.getByRole('button', { name: '关闭此对话框', exact: true }).click()
  await expect(manager).toBeHidden()
  await expect(openAIReady(page)).toBeVisible()
  expect(writes).toEqual([])
})

for (const viewport of [{ width: 1280, height: 720 }, { width: 390, height: 580 }]) {
  test(`scrolls model cards while the page controls stay in place at ${viewport.width}×${viewport.height}`, async({ page }) => {
    await page.setViewportSize(viewport)
    await mockModelConfig(page)
    await mockPlatforms(page)
    await page.goto('/#/nasub/type-models')
    await expect(openAIReady(page)).toBeVisible()

    const scroll = page.locator('.model-config-scroll')
    const cards = scroll.locator('.model-config-card')
    const fixedControls = [
      page.getByRole('heading', { name: '模型配置', exact: true }),
      page.getByRole('tablist'),
      page.locator('.model-config-toolbar'),
      page.getByRole('textbox', { name: '搜索渠道名称或代码', exact: true })
    ]
    const controlPositions = () => Promise.all(fixedControls.map(control =>
      control.evaluate(element => element.getBoundingClientRect().top)
    ))

    const cardHeader = (await cards.first().locator('.model-config-card__header').boundingBox())!
    const pointer = { x: cardHeader.x + cardHeader.width / 2, y: cardHeader.y + cardHeader.height / 2 }
    await expect.poll(() => page.evaluate(({ x, y }) =>
      !!document.elementFromPoint(x, y)?.closest('.model-config-card__header'), pointer
    )).toBe(true)
    await page.mouse.move(pointer.x, pointer.y)
    const topBefore = await controlPositions()
    const toolbar = fixedControls[2]
    const controls = [
      fixedControls[3],
      toolbar.getByRole('button', { name: '管理模型', exact: true }),
      toolbar.getByRole('button', { name: '保存', exact: true })
    ]
    for (const control of controls) {
      const bounds = (await control.boundingBox())!
      expect(bounds.x).toBeGreaterThanOrEqual(0)
      expect(bounds.x + bounds.width).toBeLessThanOrEqual(viewport.width + 1)
    }
    expect(await page.evaluate(() => window.scrollY)).toBe(0)
    const scrollAmount = await scroll.evaluate(element => element.scrollHeight - element.clientHeight)
    expect(scrollAmount).toBeGreaterThan(0)
    expect(await scroll.evaluate(element => element.scrollTop)).toBe(0)

    await page.mouse.wheel(0, scrollAmount + 100)
    await expect.poll(() => scroll.evaluate(element => element.scrollHeight - element.clientHeight - element.scrollTop))
      .toBeLessThanOrEqual(1)
    await expect(cards.last()).toBeInViewport({ ratio: 0.9 })
    expect(await page.evaluate(() => window.scrollY)).toBe(0)
    const topAfter = await controlPositions()
    topAfter.forEach((top, index) => expect(top).toBeCloseTo(topBefore[index], 0))

    const platforms = page.getByRole('tab', { name: '渠道分类', exact: true })
    await platforms.click()
    await expect(platforms).toHaveAttribute('aria-selected', 'true')
    await expect(page.getByRole('button', { name: '新增平台', exact: true })).toBeEnabled()
  })
}

test('opens each platform card as a navigable category detail', async({ page }) => {
  const { writes } = await mockModelConfig(page)
  const { creates, updates, statusWrites, removes } = await mockPlatforms(page, [
    { id: 41, name: '主用平台', code: 'primary_platform', categoryCodes: ['openai_gpt', 'anthropic_claude'] },
    { id: 42, name: '备用平台', code: 'secondary_platform', categoryCodes: ['azure_claude'] }
  ])
  const overview = '/#/nasub/type-models?tab=platforms'
  await page.goto(overview)
  const view = page.getByRole('tabpanel', { name: '渠道分类', exact: true })
  const primary = view.getByRole('article', { name: '主用平台', exact: true })
  const backup = view.getByRole('article', { name: '备用平台', exact: true })
  const detailHeading = (name: string) => view.getByRole('heading', { name, exact: true, level: 2 })

  const detailLink = primary.getByRole('link', { name: '查看主用平台的渠道分类', exact: true })
  await detailLink.press('Enter')
  await expect(page).toHaveURL(overview + '&platform=41')
  await expect(detailHeading('主用平台')).toBeVisible()
  await expect(view.getByRole('article')).toHaveCount(0)
  await expect(view.getByRole('cell', { name: 'openai_gpt', exact: true })).toBeVisible()
  await expect(view.getByRole('row', { name: /openai_gpt/ })).toContainText('gpt-4o-mini')
  await expect(view.getByRole('cell', { name: 'azure_claude', exact: true })).toHaveCount(0)

  const search = view.getByRole('textbox', { name: /搜索/ })
  const claude = view.getByRole('row', { name: /anthropic_claude/ })
  const openAI = view.getByRole('row', { name: /openai_gpt/ })
  await expect(claude).toContainText('claude-sonnet-4')
  await search.fill('Anthropic')
  await expect(claude).toBeVisible()
  await expect(openAI).toHaveCount(0)
  await search.fill('gpt-4o-mini')
  await expect(openAI).toBeVisible()
  await expect(claude).toHaveCount(0)
  await search.fill('anthropic_claude')
  await expect(claude).toBeVisible()
  await expect(openAI).toHaveCount(0)
  await search.fill('azure_claude')
  await expect(view.getByRole('cell', { name: 'azure_claude', exact: true })).toHaveCount(0)
  await expect(openAI).toHaveCount(0)
  await expect(claude).toHaveCount(0)
  await search.fill('')
  await expect(openAI).toBeVisible()
  await expect(claude).toBeVisible()

  await page.reload()
  await expect(detailHeading('主用平台')).toBeVisible()
  await page.goBack()
  await expect(page).toHaveURL(overview)
  await expect(primary).toBeVisible()

  await backup.click({ position: { x: 14, y: 65 }})
  await expect(page).toHaveURL(overview + '&platform=42')
  await expect(detailHeading('备用平台')).toBeVisible()
  await expect(view.getByRole('cell', { name: 'azure_claude', exact: true })).toBeVisible()
  await view.getByRole('link', { name: '返回平台列表', exact: true }).click()
  await expect(page).toHaveURL(overview)
  await expect(view.getByRole('article')).toHaveCount(2)
  expect([creates, updates, statusWrites, removes, writes]).toEqual([[], [], [], [], []])
})

test('renames a shared category without changing its code or model list', async({ page }) => {
  const { rows, categories, writes } = await mockModelConfig(page)
  await mockPlatforms(page, [
    { id: 41, name: '主用平台', code: 'primary_platform', categoryCodes: ['openai_gpt', 'azure_claude'] },
    { id: 42, name: '备用平台', code: 'secondary_platform', categoryCodes: ['openai_gpt', 'azure_claude'] }
  ])
  type Patch = { name: string }
  const patches: { code: string; body: Patch }[] = []
  await page.route(/\/api\/v1\/nasub\/model-categories\/(openai_gpt|azure_claude)$/, route => {
    const request = route.request()
    expect(request.method()).toBe('PATCH')
    const code = new URL(request.url()).pathname.split('/').at(-1)!
    const body = request.postDataJSON() as Patch
    expect(Object.keys(body)).toEqual(['name'])
    patches.push({ code, body })
    const extra = categories.find(row => row.code === code)
    if (extra) extra.name = body.name
    else rows.find(row => row.channelType === 1)!.displayName = body.name
    return route.fulfill(json({ code: 200, data: null }))
  })

  await page.goto('/#/nasub/type-models?tab=platforms&platform=41')
  const panel = page.getByRole('tabpanel', { name: '渠道分类', exact: true })
  const row = (code: string) => panel.getByRole('row').filter({ has: page.getByRole('cell', { name: code, exact: true }) })
  const edit = (code: string) => row(code).getByRole('button', { name: '编辑', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '编辑分类', exact: true })
  const name = dialog.getByRole('textbox', { name: '显示名', exact: true })
  const code = dialog.getByRole('textbox', { name: '分类码', exact: true })
  const save = dialog.getByRole('button', { name: '保存', exact: true })
  await edit('openai_gpt')
  await expect(code).toHaveValue('openai_gpt')
  await expect(code).not.toBeEditable()
  await expect(name).toHaveValue('OpenAI')
  await expect(dialog.getByRole('textbox', { name: /模型/ })).toHaveCount(0)
  await expect(dialog.locator('textarea')).toHaveCount(0)
  await name.fill('取消的改名')
  await dialog.getByRole('button', { name: '取消', exact: true }).click()
  await expect(dialog).toBeHidden()
  await expect(row('openai_gpt')).toContainText('OpenAI')
  expect(patches).toEqual([])

  await edit('openai_gpt')
  await name.fill('共享 GPT 服务')
  await save.click()
  await expect(dialog).toBeHidden()
  expect(patches).toEqual([{ code: 'openai_gpt', body: { name: '共享 GPT 服务' }}])
  await expect(row('openai_gpt')).toContainText('共享 GPT 服务')
  await expect(row('openai_gpt')).toContainText('gpt-4o-mini')
  await expect(row('azure_claude')).toContainText('Azure Claude')

  await panel.getByRole('link', { name: '返回平台列表', exact: true }).click()
  await panel.getByRole('link', { name: '查看备用平台的渠道分类', exact: true }).click()
  await page.reload()
  await expect(row('openai_gpt')).toContainText('共享 GPT 服务')
  await expect(row('openai_gpt')).toContainText('gpt-4o, gpt-4o-mini')
  await expect(row('openai_gpt')).not.toContainText('legacy-disabled')

  await edit('azure_claude')
  await expect(code).toHaveValue('azure_claude')
  await name.fill('区域 Claude')
  await save.click()
  await expect(dialog).toBeHidden()
  expect(patches[1]).toEqual({ code: 'azure_claude', body: { name: '区域 Claude' }})
  await expect(row('azure_claude')).toContainText('区域 Claude')
  await page.reload()
  await expect(row('azure_claude')).toContainText('区域 Claude')
  expect(writes).toEqual([])
})

test('creates a category in the selected platform and removes a binding only after confirmation', async({ page }) => {
  const { categories, writes } = await mockModelConfig(page)
  const { platforms, updates } = await mockPlatforms(page, [
    { id: 41, name: '主用平台', code: 'primary_platform', categoryCodes: ['openai_gpt'] },
    { id: 42, name: '备用平台', code: 'secondary_platform', categoryCodes: ['openai_gpt'] }
  ])
  const category = { name: '自建云服务', code: 'custom_cloud' }
  const creates: typeof category[] = []
  const detached: string[] = []
  await page.route('**/api/v1/nasub/model-platforms/41/categories', route => {
    expect(route.request().method()).toBe('POST')
    const body = route.request().postDataJSON() as typeof category
    expect(body).toEqual(category)
    creates.push(body)
    categories.push({ ...body, models: '', disabled: '' })
    platforms[0].categoryCodes.push(body.code)
    return route.fulfill(json({ code: 200, data: platforms[0] }))
  })
  await page.route('**/api/v1/nasub/model-platforms/41/categories/openai_gpt', route => {
    expect(route.request().method()).toBe('DELETE')
    detached.push('openai_gpt')
    platforms[0].categoryCodes = platforms[0].categoryCodes.filter(code => code !== 'openai_gpt')
    return route.fulfill(json({ code: 200, data: platforms[0] }))
  })
  const overview = '/#/nasub/type-models?tab=platforms'
  await page.goto(overview + '&platform=41')
  const panel = page.getByRole('tabpanel', { name: '渠道分类', exact: true })
  await panel.getByRole('button', { name: '新建分类', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '新建分类', exact: true })
  await dialog.getByRole('textbox', { name: '显示名', exact: true }).fill(category.name)
  await dialog.getByRole('textbox', { name: '分类码', exact: true }).fill(category.code)
  await dialog.getByRole('button', { name: '保存', exact: true }).click()
  await expect(dialog).toBeHidden()
  const created = panel.getByRole('row').filter({ has: page.getByRole('cell', { name: category.code, exact: true }) })
  await expect(created).toContainText(category.name)
  await panel.getByRole('link', { name: '返回平台列表', exact: true }).click()
  const primary = panel.getByRole('article', { name: '主用平台', exact: true })
  await expect(primary).toContainText(category.name)
  await expect(panel.getByRole('article', { name: '备用平台', exact: true })).not.toContainText(category.name)
  await primary.getByRole('link', { name: '查看主用平台的渠道分类', exact: true }).click()
  await page.reload()
  await expect(created).toContainText(category.name)

  const original = panel.getByRole('row', { name: /openai_gpt/ })
  const remove = original.getByRole('button', { name: /移除/ })
  await remove.click()
  const confirm = page.getByRole('dialog')
  await confirm.getByRole('button', { name: '取消', exact: true }).click()
  await expect(original).toContainText('gpt-4o-mini')
  expect(detached).toEqual([])
  await remove.click()
  await confirm.getByRole('button', { name: /^(确定|移除)$/ }).click()
  await expect(original).toHaveCount(0)
  await expect(created).toBeVisible()
  expect(detached).toEqual(['openai_gpt'])
  expect(platforms[0].categoryCodes).toEqual([category.code])
  expect(updates).toEqual([])
  await panel.getByRole('link', { name: '返回平台列表', exact: true }).click()
  await page.reload()
  await expect(primary).not.toContainText('OpenAI')
  await expect(panel.getByRole('article', { name: '备用平台', exact: true })).toContainText('OpenAI')
  await primary.getByRole('link', { name: '查看主用平台的渠道分类', exact: true }).click()
  await panel.getByRole('button', { name: '选择分类', exact: true }).click()
  const picker = page.getByRole('dialog', { name: '选择分类', exact: true })
  const openAI = picker.getByRole('checkbox', { name: /^OpenAI\s*\(openai_gpt\)$/ })
  await expect(openAI).not.toBeChecked()
  await openAI.press('Space')
  await expect(openAI).toBeChecked()
  await picker.getByRole('button', { name: '保存', exact: true }).click()
  await expect(picker).toBeHidden()
  await expect(original).toContainText('gpt-4o-mini')
  await expect(created).toBeVisible()
  expect(creates).toEqual([category])
  expect(writes).toHaveLength(0)
})

test('creates, pauses, edits, restores and removes a custom platform independently of model lists', async({ page }) => {
  const { writes } = await mockModelConfig(page)
  const { platforms, creates, updates, statusWrites, holdNextStatus, removes } = await mockPlatforms(page)
  await page.goto('/#/nasub/type-models')
  await expect(openAIReady(page)).toBeVisible()
  const platformTab = page.getByRole('tab', { name: '渠道分类', exact: true })
  await platformTab.click()
  const view = page.getByRole('tabpanel', { name: '渠道分类', exact: true })
  await expect(view.getByRole('heading', { name: '渠道分类', exact: true, level: 2 })).toBeVisible()
  const overview = page.url()
  const add = view.getByRole('button', { name: '新增平台', exact: true })
  await expect(add).toBeEnabled()
  await expect(view.getByRole('article')).toHaveCount(0)
  await expect(view.getByText('暂无平台', { exact: true })).toBeVisible()

  const originalName = 'Claude 平台'
  const originalCode = 'claude_route'
  const updatedName = 'Claude 专用平台'
  const updatedCode = 'claude_backup'
  const azureLabel = /^Azure Claude\s*\(azure_claude\)$/
  const enterpriseLabel = /^Anthropic 企业订阅号\s*\(anthropic_enterprise\)$/
  const vertexClaudeLabel = /^Vertex AI Claude\s*\(google_vt_claude\)$/
  const vercelLabel = /^Vercel Claude\s*\(vercel_claude\)$/
  await add.click()
  const createDialog = page.getByRole('dialog', { name: '新增平台', exact: true })
  await expect(createDialog.getByRole('checkbox', { name: enterpriseLabel })).toBeEnabled()
  await expect(createDialog.getByRole('checkbox', { name: /^Gemini\s*\(google_as_gemini\)$/ })).toBeEnabled()
  await expect(createDialog.getByRole('checkbox', { name: /^Vertex AI\s*\(google_vt_gemini\)$/ })).toBeEnabled()
  await expect(createDialog.getByRole('checkbox', { name: vertexClaudeLabel })).toBeEnabled()
  await expect(createDialog.getByRole('region', { name: /^(已添加|未添加)$/ })).toHaveCount(0)
  for (const code of retiredCategoryCodes) {
    await expect(createDialog.getByText('(' + code + ')', { exact: true })).toHaveCount(0)
  }
  const createName = createDialog.getByRole('textbox', { name: '平台名称', exact: true })
  const createCode = createDialog.getByRole('textbox', { name: '分类码', exact: true })
  await expect(createCode).toBeVisible()
  expect((await createCode.boundingBox())!.y).toBeGreaterThan((await createName.boundingBox())!.y)
  await createName.fill(originalName)
  await createCode.fill(originalCode)
  await createDialog.locator('label').filter({ has: page.getByRole('checkbox', { name: azureLabel }) }).click()
  await createDialog.locator('label').filter({ has: page.getByRole('checkbox', { name: enterpriseLabel }) }).click()
  await createDialog.locator('label').filter({ has: page.getByRole('checkbox', { name: vertexClaudeLabel }) }).click()
  await createDialog.getByRole('button', { name: '保存', exact: true }).click()

  await expect.poll(() => creates).toEqual([{
    name: originalName,
    code: originalCode,
    categoryCodes: ['azure_claude', 'anthropic_enterprise', 'google_vt_claude']
  }])
  let platform = view.getByRole('article', { name: originalName, exact: true })
  await expect(platform).toContainText(originalCode)
  await expect(platform).toContainText('Azure Claude')
  await expect(platform).toContainText('Anthropic 企业订阅号')
  await expect(platform).toContainText('Vertex AI Claude')
  expect(platforms).toHaveLength(1)

  await expect(createDialog).toBeHidden()
  const originalSwitch = platform.getByRole('switch', { name: '平台状态 ' + originalName, exact: true })
  await expect(originalSwitch).toBeEnabled()
  await expect(originalSwitch).toHaveAttribute('aria-checked', 'true')
  const finishStatus = holdNextStatus()
  try {
    await originalSwitch.press('Enter')
    await expect.poll(() => statusWrites).toEqual([{ id: 1, enabled: false }])
    await expect(originalSwitch).toBeDisabled()
    await expect(originalSwitch).toHaveAttribute('aria-checked', 'true')
  } finally {
    finishStatus(false)
  }
  await expect(page.getByText('模拟平台状态请求失败', { exact: true })).toBeVisible()
  await expect(originalSwitch).toBeEnabled()
  await expect(originalSwitch).toHaveAttribute('aria-checked', 'true')

  await platform.locator('.el-switch').click()
  await expect(originalSwitch).toHaveAttribute('aria-checked', 'false')
  await expect(page).toHaveURL(overview)
  await expect(platform).toContainText('Azure Claude')
  await expect(platform).toContainText('Anthropic 企业订阅号')
  await expect(platform).toContainText('Vertex AI Claude')

  await page.reload()
  await expect(platformTab).toHaveAttribute('aria-selected', 'true')
  await expect(platform).toContainText(originalCode)
  await expect(originalSwitch).toHaveAttribute('aria-checked', 'false')
  await platform.getByRole('button', { name: `编辑平台 ${originalName}`, exact: true }).click()
  const editDialog = page.getByRole('dialog', { name: '编辑平台', exact: true })
  const editName = editDialog.getByRole('textbox', { name: '平台名称', exact: true })
  const editCode = editDialog.getByRole('textbox', { name: '分类码', exact: true })
  await expect(editName).toHaveValue(originalName)
  await expect(page).toHaveURL(overview)
  await expect(editCode).toHaveValue(originalCode)
  const added = editDialog.getByRole('region', { name: '已添加', exact: true })
  const unadded = editDialog.getByRole('region', { name: '未添加', exact: true })
  await expect(added.getByRole('checkbox', { name: azureLabel })).toBeChecked()
  await expect(added.getByRole('checkbox', { name: enterpriseLabel })).toBeChecked()
  await expect(added.getByRole('checkbox', { name: vertexClaudeLabel })).toBeChecked()
  await expect(unadded.getByRole('checkbox', { name: vercelLabel })).not.toBeChecked()
  expect((await added.boundingBox())!.y).toBeLessThan((await unadded.boundingBox())!.y)

  await editName.fill(updatedName)
  await editCode.fill(updatedCode)
  await added.locator('label').filter({ has: page.getByRole('checkbox', { name: enterpriseLabel }) }).click()
  await expect(added.getByRole('checkbox', { name: enterpriseLabel })).toHaveCount(0)
  await expect(unadded.getByRole('checkbox', { name: enterpriseLabel })).not.toBeChecked()
  const available = unadded.getByRole('checkbox', { name: vercelLabel })
  await available.focus()
  await page.keyboard.press('Shift+Tab')
  await page.keyboard.press('Tab')
  await expect(available).toBeFocused()
  expect(await available.evaluate(checkbox => checkbox.matches(':focus-visible'))).toBe(true)
  await page.keyboard.press('Space')
  await expect(unadded.getByRole('checkbox', { name: vercelLabel })).toHaveCount(0)
  const moved = added.getByRole('checkbox', { name: vercelLabel })
  await expect(moved).toBeChecked()
  await expect(moved).toBeFocused()
  await editDialog.getByRole('button', { name: '保存', exact: true }).click()

  await expect.poll(() => updates).toEqual([{
    id: 1,
    name: updatedName,
    code: updatedCode,
    categoryCodes: ['azure_claude', 'google_vt_claude', 'vercel_claude'],
    enabled: false
  }])
  platform = view.getByRole('article', { name: updatedName, exact: true })
  await expect(platform).toContainText(updatedCode)
  await expect(platform).not.toContainText(originalCode)
  await expect(platform).toContainText('Azure Claude')
  await expect(platform).not.toContainText('Anthropic 企业订阅号')
  await expect(platform).toContainText('Vercel Claude')

  await platform.getByRole('button', { name: `编辑平台 ${updatedName}`, exact: true }).click()
  await expect(added.getByRole('checkbox', { name: vercelLabel })).toBeChecked()
  await expect(unadded.getByRole('checkbox', { name: enterpriseLabel })).not.toBeChecked()
  await editDialog.getByRole('button', { name: '取消', exact: true }).click()
  await expect(editDialog).toBeHidden()

  const updatedSwitch = platform.getByRole('switch', { name: '平台状态 ' + updatedName, exact: true })
  await expect(updatedSwitch).toHaveAttribute('aria-checked', 'false')
  await expect(updatedSwitch).toBeEnabled()
  await updatedSwitch.press('Enter')
  await expect(updatedSwitch).toHaveAttribute('aria-checked', 'true')
  expect(statusWrites).toEqual([
    { id: 1, enabled: false }, { id: 1, enabled: false }, { id: 1, enabled: true }
  ])
  expect(updates).toHaveLength(1)
  await expect(platform).toContainText('Azure Claude')
  await expect(platform).toContainText('Vertex AI Claude')
  await expect(platform).toContainText('Vercel Claude')

  await platform.getByRole('button', { name: `删除平台 ${updatedName}`, exact: true }).click()
  await expect(page).toHaveURL(overview)
  await page.locator('.el-message-box').getByRole('button', { name: '确定', exact: true }).click()
  await expect.poll(() => removes).toEqual([1])
  await expect(view.getByRole('article')).toHaveCount(0)
  await expect(view.getByText('暂无平台', { exact: true })).toBeVisible()
  expect(writes).toEqual([])
})

test('shares assigned categories through create, edit and choose without moving them off another platform', async({ page }) => {
  await mockModelConfig(page)
  const primary = { id: 1, name: '主用平台', code: 'primary_platform', categoryCodes: ['azure_claude', 'openai_gpt'] }
  const backup = { id: 2, name: '备用平台', code: 'secondary_platform', categoryCodes: [] }
  const { creates, updates } = await mockPlatforms(page, [primary, backup])
  await page.goto('/#/nasub/type-models?tab=platforms')
  const view = page.getByRole('tabpanel', { name: '渠道分类', exact: true })
  const card = (name: string) => view.getByRole('article', { name, exact: true })
  const azureLabel = /^Azure Claude\s*\(azure_claude\)/
  const openAILabel = /^OpenAI\s*\(openai_gpt\)/

  await view.getByRole('button', { name: '新增平台', exact: true }).click()
  const create = page.getByRole('dialog', { name: '新增平台', exact: true })
  await create.getByRole('textbox', { name: '平台名称', exact: true }).fill('新平台')
  const shared = create.getByRole('checkbox', { name: azureLabel })
  await expect(shared).toBeEnabled()
  await shared.press('Space')
  await expect(shared).toBeChecked()
  await create.getByRole('button', { name: '保存', exact: true }).click()
  await expect(create).toBeHidden()
  expect(creates).toHaveLength(1)
  expect(creates[0].categoryCodes).toEqual(['azure_claude'])

  await card(backup.name).getByRole('button', { name: `编辑平台 ${backup.name}`, exact: true }).click()
  const edit = page.getByRole('dialog', { name: '编辑平台', exact: true })
  const addExisting = edit.getByRole('checkbox', { name: azureLabel })
  await expect(addExisting).not.toBeChecked()
  await addExisting.press('Space')
  await expect(addExisting).toBeChecked()
  await edit.getByRole('button', { name: '保存', exact: true }).click()
  await expect(edit).toBeHidden()

  await card(backup.name).getByRole('link', { name: `查看${backup.name}的渠道分类`, exact: true }).click()
  await view.getByRole('button', { name: '选择分类', exact: true }).click()
  const choose = page.getByRole('dialog', { name: '选择分类', exact: true })
  await expect(choose.getByRole('checkbox', { name: azureLabel })).toBeChecked()
  const openAI = choose.getByRole('checkbox', { name: openAILabel })
  await expect(openAI).not.toBeChecked()
  await openAI.press('Space')
  await expect(openAI).toBeChecked()
  await choose.getByRole('button', { name: '保存', exact: true }).click()
  await expect(choose).toBeHidden()
  expect(updates.map(row => row.id)).toEqual([backup.id, backup.id])
  await expect(view.getByRole('row', { name: /openai_gpt/ })).toContainText('gpt-4o-mini')

  await view.getByRole('link', { name: '返回平台列表', exact: true }).click()
  await page.reload()
  for (const name of [primary.name, backup.name, '新平台']) {
    await expect(card(name)).toContainText('Azure Claude')
  }
  await expect(card(primary.name)).toContainText('OpenAI')
  await expect(card(backup.name)).toContainText('OpenAI')
})

test('saves only the changed type while retaining removed and previously disabled models', async({ page }) => {
  const { rows, writes } = await mockModelConfig(page)
  const desktop = { width: 1280, height: 720 }
  await page.setViewportSize(desktop)
  await page.goto('/#/nasub/type-models')
  const card = modelCard(page, 'OpenAI')
  const tags = card.getByRole('list', { name: 'OpenAI 模型标签', exact: true })
  const addField = page.getByRole('textbox', { name: 'OpenAI 添加模型', exact: true })
  const addRow = card.locator('.model-config-tag-entry').filter({ has: addField })
  const tagFootprint = async() => {
    const list = (await tags.boundingBox())!
    const entry = (await addRow.boundingBox())!
    return { width: list.width, height: entry.y + entry.height - list.y }
  }
  type Size = { width: number; height: number }
  const sizeDifference = (first: Size, second: Size) =>
    Math.max(Math.abs(first.width - second.width), Math.abs(first.height - second.height))
  await expect(openAIReady(page)).toBeVisible()
  await expect(addRow).toBeVisible()
  const desktopTagFootprint = await tagFootprint()
  const openAI = modelText(page, 'OpenAI')
  await modelMode(page, 'OpenAI', 'TXT').click()
  await expect(openAI).toHaveValue(/gpt-4o-mini/)
  await expect.poll(async() => sizeDifference((await openAI.boundingBox())!, desktopTagFootprint)).toBeLessThanOrEqual(1)
  await expect(openAI).toHaveCSS('resize', 'none')
  await expect(openAI).toHaveCSS('max-height', 'none')
  await expect.poll(() => openAI.evaluate(field => {
    const style = getComputedStyle(field)
    const padding = parseFloat(style.paddingTop) + parseFloat(style.paddingBottom)
    return (field.clientHeight - padding + 1) / parseFloat(style.lineHeight)
  })).toBeGreaterThanOrEqual(2)
  const textareaHeight = () => openAI.evaluate(field => field.clientHeight)
  const textareaOverflow = () => openAI.evaluate(field =>
    Math.max(field.scrollHeight - field.clientHeight, field.scrollWidth - field.clientWidth)
  )
  const initialHeight = await textareaHeight()
  const largeDraft = [
    'gpt-4o',
    ...Array.from({ length: 22 }, (_, index) => 'draft-model-' + (index + 1)),
    'long-model-' + 'x'.repeat(100)
  ].join('\n')
  await openAI.fill(largeDraft)
  await expect.poll(textareaHeight).toBeGreaterThan(initialHeight)
  await expect.poll(textareaOverflow).toBeLessThanOrEqual(1)
  const desktopHeight = await textareaHeight()

  await page.setViewportSize({ width: 390, height: 580 })
  await expect(openAI).toHaveValue(largeDraft)
  await expect.poll(textareaHeight).toBeGreaterThan(desktopHeight)
  await expect.poll(textareaOverflow).toBeLessThanOrEqual(1)
  const wrappedHeight = await textareaHeight()
  await openAI.fill('gpt-4o, draft-model')
  await expect.poll(textareaHeight).toBeLessThan(wrappedHeight)
  await expect.poll(textareaOverflow).toBeLessThanOrEqual(1)
  const shortMobileBox = (await openAI.boundingBox())!
  await modelMode(page, 'OpenAI', '标签').click()
  await expect(addRow).toBeVisible()
  expect(sizeDifference(shortMobileBox, await tagFootprint())).toBeLessThanOrEqual(1)
  await page.setViewportSize(desktop)
  const draftTag = modelTag(page, 'OpenAI', 'draft-model')
  await expect(draftTag).toBeVisible()
  await expect(openAIReady(page)).toHaveCount(0)
  await card.getByRole('button', { name: '移除 draft-model', exact: true }).click()
  await expect(draftTag).toHaveCount(0)
  await addField.fill('o3, o3-mini')
  await addField.press('Enter')
  await expect(modelTag(page, 'OpenAI', 'o3')).toBeVisible()
  await expect(modelTag(page, 'OpenAI', 'o3-mini')).toBeVisible()
  await addField.fill('o4-mini')
  await modelMode(page, 'OpenAI', 'TXT').click()
  const enabledModels = ['gpt-4o', 'o3', 'o3-mini', 'o4-mini']
  expect(parts(await openAI.inputValue()).sort()).toEqual(enabledModels)
  expect(writes).toEqual([])
  await page.getByRole('button', { name: '保存', exact: true }).click()

  await expect.poll(() => writes.length).toBe(1)
  expect(writes[0].key).toBe(1)
  expect(parts(writes[0].data.models).sort()).toEqual([...enabledModels, 'gpt-4o-mini', 'legacy-disabled'].sort())
  expect(parts(writes[0].data.disabled).sort()).toEqual(['gpt-4o-mini', 'legacy-disabled'].sort())
  expect(rows.find(row => row.channelType === 14)).toEqual({ channelType: 14, models: 'claude-sonnet-4', disabled: '' })

  // Re-read the mocked persisted response, rather than relying on the draft.
  await page.reload()
  await expect(modelTag(page, 'OpenAI', 'o4-mini')).toBeVisible()
  await modelMode(page, 'OpenAI', 'TXT').click()
  expect(parts(await openAI.inputValue()).sort()).toEqual(enabledModels)
  const save = page.getByRole('button', { name: '保存', exact: true })
  await expect(save).toBeDisabled()
  expect(writes).toHaveLength(1)
})

test('configures an empty additional category by its code and persists it on reload', async({ page }) => {
  const { rows, reads, writes } = await mockModelConfig(page)
  const originalNumericRows = rows.map(row => ({ ...row }))
  const modelName = 'claude-sonnet-4-5'
  await page.goto('/#/nasub/type-models')
  await expect(openAIReady(page)).toBeVisible()
  expect(reads[0]?.get('includeCategories')).toBe('true')

  const card = modelCard(page, 'Azure Claude')
  await expect(card.getByText('(azure_claude)', { exact: true })).toBeVisible()
  await expect(page.getByText('仅模型配置', { exact: true })).toHaveCount(0)
  await expect(modelCard(page, 'Vercel Claude').getByText('(vercel_claude)', { exact: true })).toBeVisible()
  await modelMode(page, 'Vercel Claude', 'TXT').click()
  await expect(modelText(page, 'Vercel Claude')).toHaveValue('')

  await page.getByPlaceholder('搜索渠道名称或代码', { exact: true }).fill('azure_claude')
  await expect(card).toBeVisible()
  await expect(modelCard(page, 'OpenAI')).toHaveCount(0)
  await modelMode(page, 'Azure Claude', 'TXT').click()
  await expect(modelText(page, 'Azure Claude')).toHaveValue('')
  await modelMode(page, 'Azure Claude', '标签').click()
  const save = page.getByRole('button', { name: '保存', exact: true })
  await expect(save).toBeDisabled()
  await card.getByRole('textbox', { name: 'Azure Claude 添加模型', exact: true }).fill(modelName)
  await expect(save).toBeEnabled()
  await save.click()

  await expect.poll(() => writes.length).toBe(1)
  expect(writes[0]).toMatchObject({ key: 'azure_claude', data: { models: modelName, disabled: '' }})
  expect(rows).toEqual(originalNumericRows)
  await expect(save).toBeDisabled()

  await page.reload()
  await expect(modelTag(page, 'Azure Claude', modelName)).toBeVisible()
  await expect(openAIReady(page)).toBeVisible()
  expect(reads.at(-1)?.get('includeCategories')).toBe('true')

  await page.getByRole('button', { name: '管理模型', exact: true }).click()
  const manager = page.getByRole('dialog', { name: '管理模型', exact: true })
  const category = manager.getByRole('row', { name: /^Azure Claude / })
  await expect(category.getByRole('cell', { name: 'Azure Claude', exact: true })).toBeVisible()
  await category.click()
  await expect(manager.locator('.panel-title')).toHaveText('Azure Claude')
  await expect(manager.getByRole('cell', { name: modelName, exact: true })).toBeVisible()
  await expect(manager.getByText('仅模型配置', { exact: true })).toHaveCount(0)
  expect(writes).toHaveLength(1)
})

test('rejects an empty configured model list without writing other types', async({ page }) => {
  const { writes } = await mockModelConfig(page)
  await page.goto('/#/nasub/type-models')
  await modelMode(page, 'OpenAI', 'TXT').click()
  const openAI = modelText(page, 'OpenAI')
  await expect(openAI).toHaveValue(/gpt-4o-mini/)
  await openAI.fill(' , \n ')
  const save = page.getByRole('button', { name: '保存', exact: true })
  await expect(save).toBeDisabled()
  await expect(openAI).toHaveAttribute('aria-invalid', 'true')
  await expect(page.getByText('至少保留一个启用中的模型：清单不允许全部停用', { exact: true })).toBeVisible()
  expect(writes).toEqual([])
})

test('shows a shared category in both platforms and uses one saved model mapping', async({ page }) => {
  await mockModelConfig(page)
  const { writes } = await mockCategoryModelMappings(page)
  await mockPlatforms(page, [
    { id: 1, name: '主用平台', code: 'primary_platform', categoryCodes: ['openai_gpt'] },
    { id: 2, name: '备用平台', code: 'secondary_platform', categoryCodes: ['openai_gpt', 'azure_claude'] }
  ])
  await page.goto('/#/nasub/type-models')
  await mappingTab(page).click()
  const navigation = mappingNavigation(page)
  const sharedOption = (group: string) => navigation.getByRole('region', { name: group, exact: true })
    .getByRole('button', { name: 'OpenAI (openai_gpt)', exact: true })
  await expect(sharedOption('主用平台')).toBeVisible()
  await expect(sharedOption('备用平台')).toBeVisible()
  await expect(sharedOption('未归属平台')).toHaveCount(0)
  await sharedOption('主用平台').click()
  await expect(mappingTarget(page)).toHaveValue('gpt-4o-2024-08-06')
  await mappingTarget(page).fill('gpt-4o-2024-11-20')
  await mappingPanel(page).getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => writes).toEqual([{
    categoryCode: 'openai_gpt', mappings: [{ model: 'gpt-4o', upstreamModel: 'gpt-4o-2024-11-20' }]
  }])
  await page.reload()
  await mappingTab(page).click()
  await chooseMappingCategory(page, 'Azure Claude (azure_claude)')
  await sharedOption('备用平台').click()
  await expect(mappingSource(page)).toHaveValue('gpt-4o')
  await expect(mappingTarget(page)).toHaveValue('gpt-4o-2024-11-20')
  await expect(mappingPanel(page).getByRole('button', { name: '保存', exact: true })).toBeDisabled()
})

test('uses the saved short OpenRouter IDs immediately in the list and model manager', async({ page }) => {
  const { rows } = await mockModelConfig(page)
  const openRouter = { channelType: 20, models: 'gpt-5', disabled: '' }
  rows.push(openRouter)
  const writes: ModelLists[] = []
  await page.route('**/api/v1/nasub/type-models/20', route => {
    expect(route.request().method()).toBe('PUT')
    const data: ModelLists = route.request().postDataJSON()
    writes.push(data)
    openRouter.models = parts(data.models).map(name => name.replace(/^openai\//, '')).join(',')
    return route.fulfill(json({ code: 200, data: openRouter }))
  })
  await page.goto('/#/nasub/type-models')
  const card = modelCard(page, 'OpenRouter')
  const entry = card.getByRole('textbox', { name: 'OpenRouter 添加模型', exact: true })
  await expect(modelTag(page, 'OpenRouter', 'gpt-5')).toBeVisible()
  await entry.fill('openai/gpt-5-mini')
  await page.getByRole('button', { name: '保存', exact: true }).click()
  await expect(modelTag(page, 'OpenRouter', 'gpt-5-mini')).toBeVisible()
  await expect(modelTag(page, 'OpenRouter', 'openai/gpt-5-mini')).toHaveCount(0)
  expect(writes).toEqual([{ models: 'gpt-5,openai/gpt-5-mini', disabled: '' }])

  await page.getByRole('button', { name: '管理模型', exact: true }).click()
  const manager = page.getByRole('dialog', { name: '管理模型', exact: true })
  await manager.getByRole('row', { name: /^OpenRouter / }).click()
  const miniRow = manager.getByRole('row').filter({ has: page.getByRole('cell', { name: 'gpt-5-mini', exact: true }) })
  await miniRow.getByRole('button', { name: '修改', exact: true }).click()
  const edit = page.getByRole('dialog', { name: '修改模型', exact: true })
  await expect(edit.getByRole('textbox')).toHaveValue('gpt-5-mini')
  await edit.getByRole('textbox').fill('openai/gpt-5-nano')
  await edit.getByRole('button', { name: /确\s*定/ }).click()
  await expect(edit).toBeHidden()
  await expect(manager.getByRole('cell', { name: 'gpt-5-nano', exact: true })).toBeVisible()
  await expect(manager.getByRole('cell', { name: 'openai/gpt-5-nano', exact: true })).toHaveCount(0)
  expect(writes[1]).toEqual({ models: 'gpt-5,openai/gpt-5-nano', disabled: '' })
})

test('shows short OpenRouter IDs in the model list and saves qualified upstream IDs in category mappings', async({ page }) => {
  const { rows, writes: listWrites } = await mockModelConfig(page)
  rows.push({ channelType: 20, models: 'gpt-5,claude-sonnet-4.5', disabled: '' })
  const { writes } = await mockCategoryModelMappings(page)
  await mockPlatforms(page, [{ id: 20, code: 'openrouter', name: 'OpenRouter', categoryCodes: ['openrouter_claude'] }])
  await page.goto('/#/nasub/type-models')
  const card = modelCard(page, 'OpenRouter')
  await expect(modelTag(page, 'OpenRouter', 'gpt-5')).toBeVisible()
  await expect(modelTag(page, 'OpenRouter', 'claude-sonnet-4.5')).toBeVisible()
  await expect(card.getByRole('listitem')).toHaveCount(2)
  await modelMode(page, 'OpenRouter', 'TXT').click()
  expect(parts(await modelText(page, 'OpenRouter').inputValue())).toEqual(['gpt-5', 'claude-sonnet-4.5'])

  const category = 'OpenRouter (openrouter_claude)'
  await mappingTab(page).click()
  await chooseMappingCategory(page, category)
  await expect(mappingSource(page).first()).toHaveValue('gpt-5')
  await expect(mappingTarget(page).first()).toHaveValue('openai/gpt-5')
  await expect(mappingTarget(page).nth(1)).toHaveValue('anthropic/claude-sonnet-4.5')
  await mappingTarget(page).nth(1).fill('anthropic/claude-sonnet-4.6')
  await mappingPanel(page).getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => writes).toEqual([{
    categoryCode: 'openrouter_claude', mappings: [
      { model: 'gpt-5', upstreamModel: 'openai/gpt-5' },
      { model: 'claude-sonnet-4.5', upstreamModel: 'anthropic/claude-sonnet-4.6' }
    ]
  }])
  expect(listWrites).toEqual([])
  await page.reload()
  await expect(modelTag(page, 'OpenRouter', 'gpt-5')).toBeVisible()
  await mappingTab(page).click()
  await chooseMappingCategory(page, category)
  await mappingMode(page, 'JSON').click()
  await expectMapping(mappingEditor(page), {
    'gpt-5': 'openai/gpt-5', 'claude-sonnet-4.5': 'anthropic/claude-sonnet-4.6'
  })
})

test('navigates by platform and edits category mappings in visual and JSON modes', async({ page }) => {
  const { writes: modelWrites } = await mockModelConfig(page)
  const { writes } = await mockCategoryModelMappings(page)
  await mockPlatforms(page, [
    { id: 1, name: 'GPT 平台', code: 'gpt_platform', categoryCodes: ['openai_gpt', 'azure_gpt'] },
    { id: 2, name: 'Claude 平台', code: 'claude_platform', categoryCodes: ['azure_claude', 'vercel_claude'] }
  ])
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/#/nasub/type-models')
  await expect(openAIReady(page)).toBeVisible()
  await mappingTab(page).click()

  const navigation = mappingNavigation(page)
  const openAIName = 'OpenAI (openai_gpt)'
  const azureClaudeName = 'Azure Claude (azure_claude)'
  const gpt = navigation.getByRole('region', { name: 'GPT 平台', exact: true })
  const claude = navigation.getByRole('region', { name: 'Claude 平台', exact: true })
  const unassigned = navigation.getByRole('region', { name: '未归属平台', exact: true })
  await expect(gpt.getByRole('button', { name: openAIName, exact: true })).toBeVisible()
  await expect(claude.getByRole('button', { name: azureClaudeName, exact: true })).toBeVisible()
  await expect(claude.getByRole('button', { name: 'Vercel Claude (vercel_claude)', exact: true })).toBeVisible()
  await expect(unassigned.getByRole('button', { name: 'Anthropic 官方 (anthropic_claude)', exact: true })).toBeVisible()
  await expect(unassigned.getByRole('button', { name: azureClaudeName, exact: true })).toHaveCount(0)

  const editor = mappingEditor(page)
  const panel = mappingPanel(page)
  const save = panel.getByRole('button', { name: '保存', exact: true })
  const catalogOnly = panel.getByText('仅模型配置', { exact: true })
  const alerts = panel.getByRole('alert')
  const invalidStyles = panel.locator('.is-invalid, .is-error, .is-bad')
  const expectNoValidation = async() => {
    await expect(alerts).toHaveCount(0)
    await expect(invalidStyles).toHaveCount(0)
  }
  const originalOpenAI = { 'gpt-4o': 'gpt-4o-2024-08-06' }
  const draftOpenAI = { 'gpt-4o': 'gpt-4o-2024-11-20' }
  const visual = mappingMode(page, '可视化')
  const jsonMode = mappingMode(page, 'JSON')
  await chooseMappingCategory(page, openAIName)
  await expect(visual).toHaveAttribute('aria-pressed', 'true')
  await expect(mappingSource(page)).toHaveValue('gpt-4o')
  const navigationBounds = (await navigation.boundingBox())!
  const editorBounds = (await visual.boundingBox())!
  expect(navigationBounds.x + navigationBounds.width).toBeLessThanOrEqual(editorBounds.x)
  await jsonMode.click()
  await expect(jsonMode).toHaveAttribute('aria-pressed', 'true')
  await expectMapping(editor, originalOpenAI)
  await expect(save).toBeDisabled()
  await editor.fill(JSON.stringify(draftOpenAI))
  await visual.click()
  await expect(mappingTarget(page)).toHaveValue('gpt-4o-2024-11-20')
  await expect(save).toBeEnabled()

  await chooseMappingCategory(page, azureClaudeName)
  await jsonMode.click()
  await expectMapping(editor, { 'claude-sonnet': 'claude-sonnet-4' })
  await expect(catalogOnly).toHaveCount(0)
  await expect(save).toBeDisabled()
  const invalidJson = ['{"claude-sonnet":', '{"claude-sonnet": 42}', '{"": "claude-sonnet-4-5"}', '{"claude-sonnet": ""}']
  for (const text of invalidJson) {
    await editor.fill(text)
    await expectNoValidation()
    await expect(editor).not.toHaveAttribute('aria-invalid', 'true')
    await expect(save).toBeEnabled()
    await save.click()
    await expect(alerts.first()).toBeVisible()
    await expect(editor).toHaveAttribute('aria-invalid', 'true')
    expect(writes).toEqual([])
  }

  await chooseMappingCategory(page, openAIName)
  await expectNoValidation()
  await chooseMappingCategory(page, azureClaudeName)
  await expect(editor).toHaveValue(invalidJson.at(-1)!)
  await expectNoValidation()

  const updatedAzure = { 'claude-sonnet': 'claude-sonnet-4-5', 'claude-sonnet-fast': 'claude-sonnet-4-5-fast' }
  await editor.fill('{"claude-sonnet":"claude-sonnet-4"}')
  await visual.click()
  await expect(mappingSource(page)).toHaveValue('claude-sonnet')
  await panel.getByRole('button', { name: '添加映射', exact: true }).click()
  const source = mappingSource(page).nth(1)
  const target = mappingTarget(page).nth(1)
  await target.fill('claude-sonnet-4-5-fast')
  await expectNoValidation()
  await expect(jsonMode).toBeDisabled()
  await expect(save).toBeEnabled()
  await save.click()
  await expect(alerts.first()).toBeVisible()
  expect(writes).toEqual([])

  await source.fill('claude-sonnet-fast')
  await expectNoValidation()
  await target.clear()
  await expectNoValidation()
  await expect(save).toBeEnabled()
  await save.click()
  await expect(alerts.first()).toBeVisible()
  expect(writes).toEqual([])

  await target.fill('claude-sonnet-4-5-fast')
  await expectNoValidation()
  await mappingTarget(page).first().fill('claude-sonnet-4-5')
  await expect(jsonMode).toBeEnabled()
  await jsonMode.click()
  await expectMapping(editor, updatedAzure)
  await expect(save).toBeEnabled()
  await save.click()
  await expect.poll(() => writes).toEqual([{
    categoryCode: 'azure_claude',
    mappings: [
      { model: 'claude-sonnet', upstreamModel: 'claude-sonnet-4-5' },
      { model: 'claude-sonnet-fast', upstreamModel: 'claude-sonnet-4-5-fast' }
    ]
  }])
  await expect(save).toBeDisabled()

  await chooseMappingCategory(page, openAIName)
  await jsonMode.click()
  await expectMapping(editor, draftOpenAI)
  await expect(save).toBeEnabled()
  await editor.fill(JSON.stringify(originalOpenAI, null, 2))
  await expect(save).toBeDisabled()

  await page.reload()
  await expect(openAIReady(page)).toBeVisible()
  await mappingTab(page).click()
  await chooseMappingCategory(page, openAIName)
  await jsonMode.click()
  await expectMapping(editor, originalOpenAI)
  await chooseMappingCategory(page, azureClaudeName)
  await jsonMode.click()
  await expectMapping(editor, updatedAzure)
  await expect(save).toBeDisabled()

  await visual.click()
  await mappingPanel(page).getByRole('button', { name: '清空', exact: true }).click()
  await expect(mappingSource(page)).toHaveCount(0)
  await expect(save).toBeEnabled()
  await jsonMode.click()
  await editor.fill('{}')
  await expect(save).toBeEnabled()
  await save.click()
  await expect.poll(() => writes.at(1)).toEqual({ categoryCode: 'azure_claude', mappings: [] })
  await expect(save).toBeDisabled()
  await chooseMappingCategory(page, openAIName)
  await jsonMode.click()
  await expectMapping(editor, originalOpenAI)
  await expect(catalogOnly).toHaveCount(0)
  await chooseMappingCategory(page, azureClaudeName)
  await visual.click()
  await expect(mappingSource(page)).toHaveCount(0)
  await expect(save).toBeDisabled()
  expect(writes).toHaveLength(2)
  expect(modelWrites).toEqual([])
})

test('edits and saves three AWS region groups together', async({ page }) => {
  await mockModelConfig(page)
  const writes = await mockAwsRegions(page)
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/#/nasub/type-models')
  const tab = page.getByRole('tab', { name: 'AWS 区域', exact: true })
  await tab.click()
  const panel = page.getByRole('tabpanel', { name: 'AWS 区域', exact: true })
  const cards = panel.getByRole('region')
  const northAmerica = panel.getByRole('region', { name: /北美/ })
  const europe = panel.getByRole('region', { name: /欧洲/ })
  const other = panel.getByRole('region', { name: /亚太/ })
  const save = panel.getByRole('button', { name: '保存', exact: true })
  await expect(cards).toHaveCount(3)
  await expect(panel.getByRole('alert')).toContainText('新上传会按各启用组内的顺序验证区域，只推送验证通过的模型。')
  await expect(panel.getByRole('alert')).not.toContainText(/在上传任务中重试|补齐未上线区域/)
  await expect(northAmerica.getByRole('switch')).toBeChecked()
  await expect(europe.getByRole('switch')).not.toBeChecked()
  await expect(other.getByRole('switch')).not.toBeChecked()
  await expect(northAmerica.getByText('启用', { exact: true })).toBeVisible()
  await expect(europe.getByText('停用', { exact: true })).toBeVisible()
  await expect(northAmerica.getByRole('textbox')).toHaveValue(/us-east-1[\s,]+us-west-2/)
  await expect(save).toBeDisabled()
  const [usBox, euBox, globalBox] = await Promise.all([northAmerica, europe, other].map(card => card.boundingBox()))
  expect(usBox!.y).toBe(euBox!.y)
  expect(euBox!.y).toBe(globalBox!.y)

  await europe.getByRole('switch', { name: '欧洲状态' }).press('Space')
  await expect(europe.getByText('启用', { exact: true })).toBeVisible()
  const euRegions = europe.getByRole('textbox')
  await euRegions.clear()
  await expect(europe.getByRole('alert')).toHaveCount(0)
  await save.click()
  await expect(europe.getByRole('alert')).toBeVisible()
  await expect(euRegions).toHaveAttribute('aria-invalid', 'true')
  expect(writes).toEqual([])
  await euRegions.fill('ca-central-1')
  await expect(europe.getByRole('alert')).toContainText('「北美」组')
  await euRegions.fill('ap-northeast-2')
  await expect(europe.getByRole('alert')).toContainText('「亚太及其他」组')
  await euRegions.fill('us-east-1')
  await expect(europe.getByRole('alert')).toContainText('已重复')
  await euRegions.fill('eu-west-1, eu-west-2，\neu-central-1')
  await northAmerica.getByRole('textbox').fill('us-east-1, us-west-2, ca-central-1, mx-central-1')
  await northAmerica.locator('.el-switch').click()
  await save.click()
  await expect.poll(() => writes).toEqual([{ buckets: [
    { code: 'us', enabled: false, regions: ['us-east-1', 'us-west-2', 'ca-central-1', 'mx-central-1'] },
    { code: 'eu', enabled: true, regions: ['eu-west-1', 'eu-west-2', 'eu-central-1'] },
    { code: 'global', enabled: false, regions: ['ap-northeast-1'] }
  ] }])
  await expect(save).toBeDisabled()

  await page.setViewportSize({ width: 390, height: 780 })
  await page.reload()
  await tab.click()
  await expect(europe.getByRole('switch')).toBeChecked()
  await expect(northAmerica.getByRole('switch')).not.toBeChecked()
  expect(parts(await euRegions.inputValue())).toEqual(['eu-west-1', 'eu-west-2', 'eu-central-1'])
  const narrowCards = await cards.evaluateAll(elements => elements.map(element => {
    const { top, bottom, left, right } = element.getBoundingClientRect()
    return { top, bottom, left, right }
  }))
  expect(narrowCards).toHaveLength(3)
  expect(narrowCards[0].bottom).toBeLessThanOrEqual(narrowCards[1].top)
  expect(narrowCards[1].bottom).toBeLessThanOrEqual(narrowCards[2].top)
  for (const card of narrowCards) {
    expect(card.left).toBeGreaterThanOrEqual(0)
    expect(card.right).toBeLessThanOrEqual(391)
  }
})

test('saves and reloads address rules independently for each channel', async({ page }) => {
  await mockModelConfig(page)
  const categories = [
    { code: 'aws_bedrock', patterns: ['bedrock-mantle.{region}.api.aws'] },
    { code: 'azure_gpt', patterns: ['*.openai.azure.com'] }
  ]
  const writes: string[] = []
  await page.route('**/api/v1/nasub/base-url-allowlist', route => route.fulfill(json({ code: 200, data: { categories }})))
  await page.route('**/api/v1/nasub/base-url-allowlist/*', route => {
    const request = route.request()
    expect(request.method()).toBe('PUT')
    const category = categories.find(item => request.url().endsWith('/' + item.code))!
    category.patterns = request.postDataJSON().patterns
    writes.push(category.code)
    return route.fulfill(json({ code: 200, data: category }))
  })
  await page.goto('/#/nasub/type-models')
  const tab = page.getByRole('tab', { name: '地址白名单', exact: true })
  const aws = page.getByRole('region', { name: 'AWS Bedrock', exact: true })
  const azure = page.getByRole('region', { name: 'Azure OpenAI', exact: true })
  await tab.click()
  await aws.getByRole('button', { name: '添加域名规则' }).click()
  await aws.getByRole('textbox').last().fill('gateway.example.com')
  await aws.getByRole('button', { name: '保存' }).click()
  await expect.poll(() => categories[0].patterns).toEqual(['bedrock-mantle.{region}.api.aws', 'gateway.example.com'])
  await azure.getByRole('button', { name: '移除规则 1' }).click()
  await expect(azure).toContainText('规则为空')
  await azure.getByRole('button', { name: '保存' }).click()
  await expect.poll(() => writes).toEqual(['aws_bedrock', 'azure_gpt'])
  await page.reload()
  await tab.click()
  await expect(aws.getByRole('textbox').last()).toHaveValue('gateway.example.com')
  await expect(azure.getByRole('textbox')).toHaveCount(0)
})

test('edits optional Bedrock category mappings independently of AWS regional redirects', async({ page }) => {
  await mockModelConfig(page)
  await mockPlatforms(page, [
    { id: 1, name: 'AWS', code: 'aws', categoryCodes: ['aws_bedrock'] },
    { id: 2, name: '混合平台', code: 'mixed', categoryCodes: ['aws_bedrock', 'azure_claude'] }
  ])
  const { writes: categoryWrites } = await mockCategoryModelMappings(page)
  let buckets = ['us', 'eu', 'global'].map(code => ({ code, mappings: {} as Record<string, string> }))
  buckets[2].mappings = { 'existing-model': 'existing-global-id' }
  const writes: typeof buckets[] = []
  await page.route('**/api/v1/nasub/aws-model-redirects', route => {
    if (route.request().method() === 'PUT') {
      buckets = route.request().postDataJSON().buckets
      writes.push(buckets)
    }
    return route.fulfill(json({ code: 200, data: { buckets }}))
  })
  await page.goto('/#/nasub/type-models')
  await expect(redirectTab(page)).toBeVisible()
  await mappingTab(page).click()
  const navigation = mappingNavigation(page)
  const bedrock = navigation.getByRole('region', { name: 'AWS', exact: true }).getByRole('button', { name: /aws_bedrock/ })
  await bedrock.click()
  await expect(mappingPanel(page)).toContainText('优先使用 AWS 区域重定向')
  const panel = redirectPanel(page)
  await mappingMode(page, 'JSON').click()
  await expectMapping(mappingEditor(page), {})
  const generalDraft = { 'public-model': 'category-id' }
  await mappingEditor(page).fill(JSON.stringify(generalDraft))
  await redirectTab(page).click()
  const us = panel.getByRole('textbox', { name: '北美模型映射' })
  const eu = panel.getByRole('textbox', { name: '欧洲模型映射' })
  const globalRegion = panel.getByRole('textbox', { name: '亚太及其他模型映射' })
  const save = panel.getByRole('button', { name: '保存' })
  await expectMapping(globalRegion, { 'existing-model': 'existing-global-id' })
  await us.fill('{"public-model":"us-model-id"}')
  await mappingTab(page).click()
  await expectMapping(mappingEditor(page), generalDraft)
  await mappingPanel(page).getByRole('button', { name: '保存', exact: true }).click()
  await expect.poll(() => categoryWrites).toEqual([{
    categoryCode: 'aws_bedrock', mappings: [{ model: 'public-model', upstreamModel: 'category-id' }]
  }])
  await chooseMappingCategory(page, 'OpenAI (openai_gpt)')
  await expect(mappingSource(page)).toHaveValue('gpt-4o')
  await redirectTab(page).click()
  await expectMapping(us, { 'public-model': 'us-model-id' })
  await eu.fill('{"public-model": 42}')
  await expect(panel.getByRole('alert').filter({ hasText: '非空字符串' })).toHaveCount(0)
  await save.click()
  await expect(eu).toHaveAttribute('aria-invalid', 'true')
  expect(writes).toHaveLength(0)
  await eu.fill('{"public-model":"eu-model-id"}')
  await save.click()
  await expect.poll(() => writes).toEqual([[
    { code: 'us', mappings: { 'public-model': 'us-model-id' }},
    { code: 'eu', mappings: { 'public-model': 'eu-model-id' }},
    { code: 'global', mappings: { 'existing-model': 'existing-global-id' }}
  ]])
  expect(categoryWrites).toHaveLength(1)
  await page.reload()
  await redirectTab(page).click()
  await expect(us).toHaveValue(/us-model-id/)
  await expect(eu).toHaveValue(/eu-model-id/)
  await expect(save).toBeDisabled()
  await mappingTab(page).click()
  await bedrock.click()
  await mappingMode(page, 'JSON').click()
  await expectMapping(mappingEditor(page), generalDraft)
})

test('keeps model configuration readable without model-edit permission', async({ page }) => {
  const { writes } = await mockModelConfig(page, false)
  const awsWrites = await mockAwsRegions(page)
  await page.route('**/api/v1/nasub/base-url-allowlist', route => route.fulfill(json({ code: 200, data: {
    categories: [{ code: 'aws_bedrock', patterns: ['bedrock-mantle.{region}.api.aws'] }]
  }})))
  await page.route('**/api/v1/nasub/aws-model-redirects', route => route.fulfill(json({ code: 200, data: {
    buckets: ['us', 'eu', 'global'].map(code => ({ code, mappings: {}}))
  }})))
  const { writes: mappingWrites } = await mockCategoryModelMappings(page)
  const { statusWrites } = await mockPlatforms(page, [{
    id: 1, name: '只读平台', code: 'readonly_platform', categoryCodes: ['google_vt_claude'], enabled: false
  }])
  await page.goto('/#/nasub/type-models')
  await expect(openAIReady(page)).toBeVisible()
  const card = modelCard(page, 'OpenAI')
  await expect(card.getByRole('textbox', { name: 'OpenAI 添加模型', exact: true })).toHaveCount(0)
  await expect(card.getByRole('button', { name: '移除 gpt-4o-mini', exact: true })).toHaveCount(0)
  await modelMode(page, 'OpenAI', 'TXT').click()
  await expect(modelText(page, 'OpenAI')).toHaveValue(/gpt-4o-mini/)
  await expect(modelText(page, 'OpenAI')).not.toBeEditable()
  await expect(page.getByRole('button', { name: '保存', exact: true })).toHaveCount(0)
  await page.getByRole('tab', { name: '渠道分类', exact: true }).click()
  const platform = page.getByRole('article', { name: '只读平台', exact: true })
  const status = platform.getByRole('switch', { name: '平台状态 只读平台', exact: true })
  await expect(status).toHaveAttribute('aria-checked', 'false')
  await expect(status).toBeDisabled()
  await expect(platform).toContainText('Vertex AI Claude')
  await expect(platform.getByRole('button', { name: '编辑平台 只读平台', exact: true })).toHaveCount(0)
  await expect(platform.getByRole('button', { name: '删除平台 只读平台', exact: true })).toHaveCount(0)
  await platform.getByRole('link', { name: '查看只读平台的渠道分类', exact: true }).click()
  const platformView = page.getByRole('tabpanel', { name: '渠道分类', exact: true })
  await expect(platformView.getByRole('heading', { name: '只读平台', exact: true, level: 2 })).toBeVisible()
  await expect(platformView.getByRole('cell', { name: 'google_vt_claude', exact: true })).toBeVisible()
  await expect(platformView.getByRole('button', { name: '编辑平台', exact: true })).toHaveCount(0)
  await expect(platformView.getByRole('button', { name: /新建分类|选择分类|移除|^编辑$/ })).toHaveCount(0)
  await platformView.getByRole('link', { name: '返回平台列表', exact: true }).click()
  await mappingTab(page).click()
  const disabledGroup = mappingNavigation(page).getByRole('region', { name: '只读平台', exact: true })
  await expect(disabledGroup.getByText('停用', { exact: true })).toBeVisible()
  await expect(disabledGroup.getByRole('button', { name: 'Vertex AI Claude (google_vt_claude)', exact: true })).toBeEnabled()
  await chooseMappingCategory(page, 'Azure Claude (azure_claude)')
  const source = mappingSource(page)
  const target = mappingTarget(page)
  await expect(source).toHaveValue('claude-sonnet')
  await expect(target).toHaveValue('claude-sonnet-4')
  await expect(source).not.toBeEditable()
  await expect(target).not.toBeEditable()
  await mappingMode(page, 'JSON').click()
  const editor = mappingEditor(page)
  await expectMapping(editor, { 'claude-sonnet': 'claude-sonnet-4' })
  await expect(editor).not.toBeEditable()
  await expect(mappingPanel(page).getByRole('button', { name: '复制', exact: true })).toBeEnabled()
  await mappingMode(page, '可视化').click()
  await expect(target).toHaveValue('claude-sonnet-4')
  await expect(mappingPanel(page).getByRole('button', { name: '保存', exact: true })).toHaveCount(0)
  expect(mappingWrites).toEqual([])
  expect(statusWrites).toEqual([])
  expect(writes).toEqual([])
  await page.getByRole('tab', { name: 'AWS 区域', exact: true }).click()
  const aws = page.getByRole('tabpanel', { name: 'AWS 区域', exact: true })
  const us = aws.getByRole('region', { name: /北美/ })
  await expect(us.getByRole('textbox')).toHaveValue(/us-east-1/)
  await expect(us.getByRole('textbox')).not.toBeEditable()
  await expect(us.getByRole('switch')).toBeDisabled()
  await expect(aws.getByRole('button', { name: '保存', exact: true })).toHaveCount(0)
  expect(awsWrites).toEqual([])
  await page.getByRole('tab', { name: '地址白名单', exact: true }).click()
  const allowlist = page.getByRole('tabpanel', { name: '地址白名单', exact: true })
  await expect(allowlist.getByRole('textbox').first()).not.toBeEditable()
  await expect(allowlist.getByRole('button', { name: '保存', exact: true })).toHaveCount(0)
  await redirectTab(page).click()
  for (const name of ['北美模型映射', '欧洲模型映射', '亚太及其他模型映射']) {
    const field = redirectPanel(page).getByRole('textbox', { name, exact: true })
    await expect(field).toHaveValue('{}')
    await expect(field).not.toBeEditable()
  }
  await expect(redirectPanel(page).getByRole('button', { name: '保存', exact: true })).toHaveCount(0)
})
