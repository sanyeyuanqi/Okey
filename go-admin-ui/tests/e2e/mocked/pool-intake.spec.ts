import { expect, test } from '@playwright/test'
import { authenticate, installApiMocks, userInfo } from './fixtures'
import { json } from './support/crud'
import { mockUploadTasks } from './support/uploadTasks'

const poolMenu = { path: '/nasub/pools', component: '/nasub/pools/index', visible: '0', menuName: 'NaSubPools', title: '站点管理' }
const poolMenus = [{ path: '/nasub-ops', component: 'Layout', visible: '0', menuName: 'NaSubAdminOpsDir', title: '配置与运维', children: [poolMenu] }]

test('instance drawer saves local rules, keeps revisions and can undo a draft', async({ page, context }) => {
  await page.setViewportSize({ width: 2537, height: 900 })
  await authenticate(context)
  await installApiMocks(page)
  const claudeFormats = [
    { code: 'azure_claude', name: 'Azure Claude', upload_supported: false },
    { code: 'google_vt_claude', name: 'Vertex AI Claude', upload_supported: false },
    { code: 'vercel_claude', name: 'Vercel Claude', upload_supported: false }
  ]
  const site = {
    id: 41, name: '规则测试站', dialect: 'newapi', base_url: 'https://example.invalid', pat_set: true,
    version: 1, accept_new: true, intake_configured: true, intake_revision: 3,
    accepted_categories: ['openai_gpt'],
    category_rules: { openai_gpt: { upstream_group: 'legacy,east', discount: 1 }},
    push_priority: null, push_weight: null,
    category_options: [
      { code: 'openai_gpt', name: 'OpenAI', upload_supported: true, models: ['gpt-example', 'gpt-second', 'gpt-third'] },
      { code: 'aws_bedrock', name: 'AWS Bedrock', upload_supported: true, models: ['claude-example'] },
      ...claudeFormats
    ]
  }
  const snapshot = () => structuredClone({
    accept_new: site.accept_new, intake_configured: site.intake_configured,
    accepted_categories: site.accepted_categories, category_rules: site.category_rules,
    push_priority: site.push_priority, push_weight: site.push_weight
  })
  const writes: Record<string, unknown>[] = []
  const history: Record<string, unknown>[] = []
  let removed = false
  let groupReads = 0
  await page.route('**/api/v1/nasub/pools/41/upstream-groups', route => {
    expect(route.request().method()).toBe('GET')
    groupReads++
    return route.fulfill(json({ code: 200, data: ['default', 'alpha'] }))
  })
  await page.route('**/api/v1/getinfo*', route => route.fulfill(json({ ...userInfo, data: { ...userInfo.data, permissions: ['*:*:*'] }})))
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: poolMenus })))
  await page.route('**/api/v1/nasub/pools/41/push-rules/history*', route => route.fulfill(json({
    code: 200, data: { list: history, count: history.length, pageIndex: 1, pageSize: 10 }
  })))
  await page.route(/\/api\/v1\/nasub\/pools(?:\/41)?(?:\?.*)?$/, async route => {
    if (route.request().method() === 'PUT') {
      const patch = route.request().postDataJSON()
      const before = snapshot()
      if ('category_rules' in patch) expect(patch.intake_revision).toBe(site.intake_revision)
      writes.push(patch)
      Object.assign(site, patch)
      site.intake_revision++
      history.unshift({ id: site.intake_revision, revision: site.intake_revision, changed_at: '2026-12-10T12:00:00Z', changed_by: 'fixture-editor', before, after: snapshot() })
    } else if (route.request().method() === 'DELETE') {
      removed = true
    }
    const data = new URL(route.request().url()).pathname.endsWith('/41') ? site : { list: removed ? [] : [site], count: removed ? 0 : 1 }
    await route.fulfill(json({ code: 200, data }))
  })
  await page.goto('/#/nasub/pools')
  const row = page.getByRole('row').filter({ hasText: site.name })
  const uploadHeader = page.getByRole('columnheader', { name: '上传开关', exact: true })
  await expect(uploadHeader).toBeVisible()
  await expect(page.getByRole('columnheader', { name: '规则', exact: true })).toHaveCount(0)
  const uploadColumn = await uploadHeader.evaluate(header => (header as HTMLTableCellElement).cellIndex)
  await expect(row.getByRole('cell').nth(uploadColumn).getByRole('switch', { name: '上传开关 · ' + site.name })).toBeChecked()
  await row.getByRole('button', { name: '推送规则' }).click()
  const drawer = page.getByRole('dialog')
  await expect(drawer.getByRole('tab', { name: '推送规则' })).toHaveAttribute('aria-selected', 'true')
  const group = drawer.getByRole('combobox', { name: 'OpenAI 上游分组' })
  const groupPicker = drawer.getByRole('row', { name: /OpenAI/ }).locator('.group-picker')
  const modelPicker = drawer.getByRole('row', { name: /OpenAI/ }).locator('.model-picker')
  const modelInput = drawer.getByRole('combobox', { name: 'OpenAI 不推送模型' })
  const tags = groupPicker.locator('.el-tag')
  const modelTags = modelPicker.locator('.el-tag')
  const plusOne = /^\s*\+\s*1\s*$/
  const discount = drawer.getByRole('spinbutton', { name: 'OpenAI 折扣' })
  const save = drawer.getByRole('button', { name: /保\s*存/ })
  const acceptDuplicates = drawer.getByRole('switch', { name: 'OpenAI 接收重复密钥', exact: true })
  const duplicateSwitch = drawer.getByRole('row', { name: /OpenAI/ }).locator('.duplicate-policy .el-switch')
  await expect.poll(async() => (await drawer.boundingBox())!.x / page.viewportSize()!.width).toBeCloseTo(0.318, 2)
  for (const [name, picker, maxWidth] of [['上游分组', groupPicker, 330], ['不推送模型', modelPicker, 480]] as const) {
    await expect(drawer.getByRole('columnheader', { name, exact: true })).toHaveCSS('text-align', /^(start|left)$/)
    await expect(picker.locator('.el-select__selection')).toHaveCSS('justify-content', 'flex-start')
    await expect(picker).toBeVisible()
    expect((await picker.boundingBox())!.width).toBeLessThanOrEqual(maxWidth)
  }
  await expect(drawer.getByRole('columnheader', { name: '折扣', exact: true })).toHaveCSS('text-align', 'center')
  await expect(discount).toHaveCSS('text-align', 'center')
  await expect(save).toBeDisabled()
  await expect(acceptDuplicates).toBeChecked()
  await duplicateSwitch.click()
  await expect(acceptDuplicates).not.toBeChecked()
  await expect(save).toBeEnabled()
  await drawer.getByRole('button', { name: '撤销改动' }).click()
  await expect(acceptDuplicates).toBeChecked()
  await expect(save).toBeDisabled()
  // A legacy group name is one value, even if its name contains a comma.
  await expect(tags).toHaveText(['legacy,east'])
  await drawer.getByRole('button', { name: '移除 OpenAI' }).click()
  await expect(group).toHaveCount(0)
  await drawer.getByRole('button', { name: '撤销改动' }).click()
  await expect(tags).toHaveText(['legacy,east'])
  await expect(save).toBeDisabled()
  await drawer.getByRole('button', { name: '添加分类' }).click()
  await page.getByRole('menuitem', { name: 'AWS Bedrock' }).click()
  for (const format of claudeFormats) {
    await drawer.getByRole('button', { name: '添加分类' }).click()
    await page.getByRole('menuitem', { name: format.name, exact: true }).click()
    await expect(drawer.getByRole('rowheader', { name: format.name, exact: true })).toBeVisible()
  }
  await groupPicker.locator('.el-select__wrapper').click()
  await expect(page.getByRole('option', { name: 'default', exact: true })).toBeVisible()
  await group.fill('lph')
  await expect(page.getByRole('option', { name: 'default', exact: true })).toBeHidden()
  await page.getByRole('option', { name: 'alpha', exact: true }).click()
  await expect(tags.filter({ hasText: 'alpha' })).toBeVisible()
  await group.fill('')
  await page.getByRole('option', { name: 'default', exact: true }).click()
  await expect(tags).toHaveText(['legacy,east', 'alpha', plusOne])
  await group.press('Escape')
  const awsGroup = drawer.getByRole('combobox', { name: 'AWS Bedrock 上游分组' })
  await drawer.getByRole('row', { name: /AWS Bedrock/ }).locator('.group-picker .el-select__wrapper').click()
  await expect(awsGroup).toHaveAttribute('aria-expanded', 'true')
  const awsListId = await awsGroup.getAttribute('aria-controls')
  await expect(page.locator('#' + awsListId).getByRole('option', { name: 'default', exact: true })).toBeVisible()
  await awsGroup.press('Escape')
  await modelPicker.locator('.el-select__wrapper').click()
  await expect(page.getByRole('option', { name: 'claude-example' })).toHaveCount(0)
  await modelInput.fill('second')
  await page.getByRole('option', { name: 'gpt-second' }).click()
  await page.getByRole('option', { name: 'gpt-third' }).click()
  await expect(modelTags).toHaveText(['gpt-second', 'gpt-third'])
  await page.getByRole('option', { name: 'gpt-example' }).click()
  await expect(modelTags).toHaveText(['gpt-second', 'gpt-third', plusOne])
  await modelInput.press('Escape')
  for (const element of [groupPicker, modelPicker, drawer.locator('.category-scroll')]) {
    await expect.poll(() => element.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
  }
  expect(groupReads).toBe(1)
  expect(writes).toHaveLength(0)
  await discount.fill('0.85')
  await duplicateSwitch.click()
  await drawer.getByRole('spinbutton', { name: '优先级', exact: true }).fill('12')
  await drawer.getByRole('spinbutton', { name: '权重', exact: true }).fill('4')
  await save.click()
  await expect(save).toBeDisabled()
  await expect.poll(() => writes.length).toBe(1)
  expect(writes).toEqual([{
    intake_revision: 3, accepted_categories: ['openai_gpt', 'aws_bedrock', ...claudeFormats.map(item => item.code)],
    category_rules: { openai_gpt: { upstream_groups: expect.arrayContaining(['legacy,east', 'alpha', 'default']), excluded_models: ['gpt-second', 'gpt-third', 'gpt-example'], discount: 0.85, rejectDuplicateKey: true }},
    push_priority: 12, push_weight: 4
  }])
  await drawer.getByRole('tab', { name: '修改记录' }).click()
  await expect(drawer.getByText('fixture-editor', { exact: true })).toBeVisible()
  const duplicateChange = drawer.locator('.history-change').filter({ hasText: '重复密钥' })
  await expect(duplicateChange).toContainText('OpenAI')
  await expect(duplicateChange.locator('.history-value')).toHaveText(['接收', '拒绝'])
  const historyLine = drawer.locator('.history-change').filter({ hasText: 'OpenAI' }).filter({ hasText: '上游分组' })
  await expect(historyLine.locator('.history-token')).toHaveCount(2)
  for (const value of ['alpha', 'default']) await expect(historyLine.locator('.history-token').filter({ hasText: value })).toBeVisible()
  await expect(historyLine).not.toContainText('legacy,east')
  const exclusions = drawer.locator('.history-change').filter({ hasText: '不推送模型' })
  await expect(exclusions).toContainText('gpt-second')
  await expect(exclusions).toContainText('gpt-third')
  await expect(exclusions).toContainText('gpt-example')
  await page.reload()
  await expect(row).toContainText('AWS Bedrock')
  await row.getByRole('button', { name: '推送规则' }).click()
  for (const format of claudeFormats) {
    await expect(drawer.getByRole('rowheader', { name: format.name, exact: true })).toBeVisible()
  }
  await expect(tags).toHaveText(['legacy,east', 'alpha', plusOne])
  await expect(discount).toHaveValue('0.85')
  await expect(modelTags).toHaveText(['gpt-second', 'gpt-third', plusOne])
  for (const [picker, input, hiddenTag] of [[groupPicker, group, 'default'], [modelPicker, modelInput, 'gpt-example']] as const) {
    const firstTag = picker.locator('.el-tag').first()
    await expect(firstTag).toBeVisible()
    expect(await firstTag.evaluate(tag => tag.getBoundingClientRect().left - tag.closest('.rule-picker')!.getBoundingClientRect().left)).toBeLessThan(16)
    const countTag = picker.locator('.el-tag').filter({ hasText: plusOne })
    await countTag.hover()
    await expect(picker.locator('.el-tag__close, .el-select__clear')).toHaveCount(0)
    const overflow = page.getByRole('tooltip').filter({ hasText: hiddenTag })
    await expect(overflow.locator('.el-tag')).toHaveText([hiddenTag])
    await expect(overflow.locator('.el-tag__close')).toHaveCount(0)
    await firstTag.click()
    await expect(input).toHaveAttribute('aria-expanded', 'true')
    await input.fill('a')
    await input.press('Backspace')
    await expect(input).toHaveValue('')
    await input.press('Backspace')
    await expect(countTag).toBeVisible()
    await input.press('Escape')
    await expect(save).toBeDisabled()
  }
  await expect(acceptDuplicates).not.toBeChecked()
  await groupPicker.locator('.el-select__wrapper').click()
  await page.getByRole('option', { name: 'legacy,east', exact: true, selected: true }).click()
  await group.press('Escape')
  await expect(tags).toHaveText(['alpha', 'default'])
  await save.click()
  await expect(save).toBeDisabled()
  await expect.poll(() => writes.length).toBe(2)
  expect(writes[1]).toEqual({
    intake_revision: 4, category_rules: { openai_gpt: { upstream_groups: expect.arrayContaining(['alpha', 'default']), excluded_models: ['gpt-second', 'gpt-third', 'gpt-example'], discount: 0.85, rejectDuplicateKey: true }}
  })
  await expect(tags.filter({ hasText: 'legacy,east' })).toHaveCount(0)
  for (const [picker, input, values] of [
    [groupPicker, group, ['alpha', 'default']],
    [modelPicker, modelInput, ['gpt-second', 'gpt-third', 'gpt-example']]
  ] as const) {
    await picker.locator('.el-select__wrapper').click()
    for (const name of values) await page.getByRole('option', { name, exact: true, selected: true }).click()
    await input.press('Escape')
    await expect(picker.locator('.el-tag')).toHaveCount(0)
  }
  await discount.fill('1')
  await discount.press('Tab')
  await duplicateSwitch.click()
  await save.click()
  await expect(save).toBeDisabled()
  await expect.poll(() => writes.length).toBe(3)
  expect(writes[2]).toEqual({
    intake_revision: 5, category_rules: { openai_gpt: { upstream_groups: [], excluded_models: [], discount: 1, rejectDuplicateKey: false }}
  })
  await page.reload()
  await row.getByRole('button', { name: '推送规则' }).click()
  await expect(group).toBeVisible()
  await expect(tags).toHaveCount(0)
  await expect(modelTags).toHaveCount(0)
  await expect(acceptDuplicates).toBeChecked()
  await expect(save).toBeDisabled()
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(drawer.getByRole('button', { name: '撤销改动' })).toBeInViewport()
  const bounds = await drawer.boundingBox()
  expect(bounds).toBeTruthy()
  expect(bounds!.x).toBeGreaterThanOrEqual(-1)
  expect(bounds!.width).toBeLessThanOrEqual(391)
  await page.setViewportSize({ width: 1280, height: 720 })
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  await row.locator('.el-switch').click()
  await expect(row.getByRole('switch')).not.toBeChecked()
  expect(writes[3]).toEqual({ accept_new: false })
  await expect(row.getByRole('button', { name: '删除', exact: true })).toHaveCount(0)
  const more = row.getByRole('button', { name: '更多操作', exact: true })
  const deleteItem = page.getByRole('menuitem', { name: '删除', exact: true })
  await more.click()
  await deleteItem.click()
  await page.getByRole('button', { name: /取\s*消/ }).click()
  expect(removed).toBe(false)
  await more.click()
  await deleteItem.click()
  await page.getByRole('button', { name: /确\s*(定|认)/ }).click()
  await expect(row).toHaveCount(0)
  expect(removed).toBe(true)
})

test('displays every selected category and the full catalog for accept-all sites', async({ page, context }) => {
  await authenticate(context)
  await installApiMocks(page)
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: poolMenus })))
  const names = ['OpenAI', 'AWS Bedrock', 'Azure Claude', 'Vertex AI', 'OpenRouter', 'Anthropic', 'Gemini', 'Vercel Claude']
  const categories = names.map((name, index) => ({ code: 'type_' + index, name }))
  const site = { id: 41, name: '指定分类站', intake_configured: true, category_options: categories, accepted_categories: categories.slice(0, 7).map(item => item.code) }
  const all = { ...site, id: 42, name: '全部分类站', accepted_categories: null }
  await page.route('**/api/v1/nasub/pools?*', route => route.fulfill(json({ code: 200, data: { list: [site, all], count: 2 }})))
  await page.goto('/#/nasub/pools')
  for (const width of [1280, 390]) {
    await page.setViewportSize({ width, height: 900 })
    const instances = width === 390 ? page.locator('.pro-card') : page.getByRole('row')
    for (const [instance, count] of [[site, 7], [all, 8]] as const) {
      const entry = instances.filter({ hasText: instance.name })
      await expect(entry).toBeVisible()
      await entry.scrollIntoViewIfNeeded()
      for (const name of names.slice(0, count)) {
        await expect(entry.getByText(name, { exact: true })).toBeInViewport({ ratio: 0.99 })
      }
      await expect(entry.getByText('+5', { exact: true })).toHaveCount(0)
    }
    await expect(instances.filter({ hasText: site.name }).getByText('Vercel Claude', { exact: true })).toHaveCount(0)
  }
})

for (const scope of [
  { role: 'admin', prefix: '/nasub/admin', name: 'NaSubAdmin', view: 'admin', permissions: ['*:*:*'] },
  { role: 'nasub_portal', prefix: '/portal', name: 'NaSubPortal', view: 'portal', permissions: ['nasub:channels:add'] }
]) {
  test(`${scope.role} can choose a channel category for uploads and refresh receiving categories`, async({ page, context }) => {
    await authenticate(context)
    await installApiMocks(page)
    const children = ['channels', 'upload'].map((page, index) => ({
      path: `${scope.prefix}/${page}`, component: `/nasub/${scope.view}/${page}/index`, visible: '0',
      menuName: scope.name + (index ? 'Upload' : 'Channels'), title: index ? '上传密钥' : '渠道管理'
    }))
    const menus = [{ path: '/channel-menu', component: 'Layout', visible: '0', menuName: 'ChannelMenu', title: '渠道管理', children }]
    await page.route('**/api/v1/getinfo*', route => route.fulfill(json({
      ...userInfo, data: { ...userInfo.data, roles: [scope.role], permissions: scope.permissions }
    })))
    await page.route('**/api/v1/menurole*', route => route.fulfill(json({ code: 200, data: menus })))
    let accepting = false
    const platforms = [
      { id: 2, name: 'Claude 平台', code: 'custom_claude', categories: [
        { code: 'anthropic_claude', name: 'Anthropic 官方', upload_supported: true, channel_type: 14 }
      ] },
      { id: 3, name: 'GPT 平台', code: 'custom_gpt', categories: [
        { code: 'openai_gpt', name: 'OpenAI 官方', upload_supported: true, channel_type: 1 },
        { code: 'azure_claude', name: 'Azure Claude', upload_supported: false }
      ] }
    ]
    await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({ code: 200, data: platforms })))
    await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({
      code: 200, data: accepting ? [{ type: 14, models: 'claude-example' }, { type: 1, models: 'gpt-example' }] : []
    })))
    const { uploads } = await mockUploadTasks(page)
    const openUpload = async() => {
      await page.getByRole('button', { name: '上传密钥' }).click()
      await expect(page).toHaveURL(new RegExp(scope.prefix + '/upload$'))
    }
    const revisitUpload = async() => {
      await page.goBack()
      await expect(page).toHaveURL(new RegExp(scope.prefix + '/channels$'))
      await openUpload()
    }
    await page.goto('/#' + scope.prefix + '/channels')
    await openUpload()
    const submit = page.locator('.submit-row .el-button--primary')
    const categories = page.getByRole('group', { name: '平台', exact: true })
    const claude = categories.getByRole('button', { name: 'Claude 平台', exact: true })
    const gpt = categories.getByRole('button', { name: 'GPT 平台', exact: true })
    const formats = page.getByRole('group', { name: '密钥类型', exact: true })
    await expect(submit).toBeDisabled()
    await expect(page.getByRole('tab', { name: '批量上传' })).toHaveAttribute('aria-selected', 'true')
    await expect(claude).toBeVisible()
    await expect(gpt).toBeVisible()
    accepting = true
    await revisitUpload()
    await expect(page.getByRole('tab', { name: '单个上传' })).toBeVisible()
    await claude.click()
    await expect(formats.getByRole('button')).toHaveCount(1)
    await expect(formats.getByRole('button', { name: 'Anthropic 官方', exact: true })).toHaveAttribute('aria-pressed', 'true')
    const credentials = page.locator('.upload-credentials').getByLabel(/^密钥(?:列表（每行一个）)?$/)
    await credentials.fill('sample-discarded')
    await expect(submit).toBeEnabled()
    await gpt.click()
    await expect(claude).toHaveAttribute('aria-pressed', 'false')
    await expect(gpt).toHaveAttribute('aria-pressed', 'true')
    const azure = formats.getByRole('button', { name: 'Azure Claude', exact: true })
    await expect(azure).toBeVisible()
    await expect(formats.getByRole('button', { name: 'Anthropic 官方', exact: true })).toHaveCount(0)
    await expect(submit).toBeDisabled()
    await expect(credentials).toHaveValue('')
    await credentials.fill('sample-before-format-switch')
    await azure.click()
    await expect(azure).toHaveAttribute('aria-pressed', 'true')
    await expect(credentials).toHaveCount(0)
    await expect(submit).toBeDisabled()
    expect(uploads).toHaveLength(0)
    await formats.getByRole('button', { name: 'OpenAI', exact: true }).click()
    await expect(credentials).toHaveValue('')
    const batch = scope.role === 'nasub_portal'
    const key = batch ? 'sample-one\nsample-two' : 'sample-one'
    await page.getByRole('tab', { name: batch ? '批量上传' : '单个上传' }).click()
    await credentials.fill(key)
    await submit.click()
    await expect.poll(() => uploads.length).toBe(1)
    expect(uploads[0]).toMatchObject({ type: 1, mode: batch ? 'multi_to_single' : 'single', key })
    await expect(page.locator('.upload-task')).toContainText('等待处理')
    await expect(page.getByRole('dialog')).toHaveCount(0)
    accepting = false
    await revisitUpload()
    await expect(gpt).toBeVisible()
    await expect(submit).toBeDisabled()
    await expect(credentials).toHaveCount(0)
  })
}
