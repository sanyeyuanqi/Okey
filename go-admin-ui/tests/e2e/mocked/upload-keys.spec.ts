import { expect, test, type Locator, type Page } from '@playwright/test'
import { authenticate, installApiMocks, menuTree } from './fixtures'
import { json } from './support/crud'
import { mockUploadTasks } from './support/uploadTasks'

async function expectActionsBelow(anchor: Locator, actions: Locator, expectedGap: number) {
  const buttons = actions.getByRole('button')
  // Resizing the viewport animates the sidebar, moving both columns during the transition.
  await expect(async() => {
    const [anchorBox, actionsBox, first, last] = await Promise.all([
      anchor.boundingBox(), actions.boundingBox(), buttons.first().boundingBox(), buttons.last().boundingBox()
    ])
    const gap = actionsBox!.y - (anchorBox!.y + anchorBox!.height)
    expect(Math.abs(gap - expectedGap)).toBeLessThanOrEqual(1)
    expect(Math.abs(actionsBox!.x - anchorBox!.x)).toBeLessThanOrEqual(1)
    expect(Math.abs(actionsBox!.width - anchorBox!.width)).toBeLessThanOrEqual(1)
    const center = (first!.x + last!.x + last!.width) / 2
    expect(Math.abs(center - (anchorBox!.x + anchorBox!.width / 2))).toBeLessThanOrEqual(1)
  }).toPass({ timeout: 3000 })
}

test('shows every configured format under its platform while uploads are paused without collecting or sending keys', async({ context, page }) => {
  await authenticate(context)
  await installApiMocks(page)
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({
    code: 200,
    data: [...menuTree.data, {
      path: '/nasub-channels', component: 'Layout', visible: '0',
      menuName: 'NaSubAdminChannelDir', title: '渠道管理',
      children: [{
        path: '/nasub/admin/upload', component: '/nasub/admin/upload/index', visible: '0',
        menuName: 'NaSubAdminUpload', title: '上传密钥'
      }]
    }]
  })))
  const { uploads } = await mockUploadTasks(page)
  const platforms = [
    { id: 5, code: 'anthropic', name: 'Anthropic', categories: [
      { code: 'anthropic_claude', name: 'Anthropic 官方', upload_supported: true, channel_type: 14, models: ['claude-fixture', 'claude-mini'] },
      { code: 'anthropic_enterprise', name: 'Anthropic 企业订阅号', upload_supported: false, models: ['enterprise-fixture'] }
    ] },
    { id: 6, code: 'shared', name: '共享平台', categories: [
      { code: 'anthropic_claude', name: 'Anthropic 官方', upload_supported: true, channel_type: 14 }
    ] },
    { id: 7, code: 'unsupported', name: '未支持平台', categories: [
      { code: 'vercel_claude', name: 'Vercel Claude', upload_supported: false }
    ] },
    ...['Azure', 'Google', 'OpenAI', 'OpenRouter'].map((name, i) => ({
      id: 8 + i, code: name.toLowerCase(), name,
      categories: [{ code: 'openai_gpt', name: 'OpenAI', upload_supported: true, channel_type: 1 }]
    }))
  ]
  await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({ code: 200, data: platforms })))
  await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({ code: 200, data: [] })))
  await page.goto('/#/admin/sys-user')
  await page.locator('.sidebar-container').getByText('上传密钥', { exact: true }).click()
  await expect(page).toHaveURL(/#\/nasub\/admin\/upload$/)
  const platformsGroup = page.getByRole('group', { name: '平台', exact: true })
  const anthropic = platformsGroup.getByRole('button', { name: 'Anthropic', exact: true })
  const formats = page.getByRole('group', { name: '密钥类型', exact: true })
  const official = formats.getByRole('button', { name: 'Anthropic 官方', exact: true })
  const enterprise = formats.getByRole('button', { name: 'Anthropic 企业订阅号', exact: true })
  await expect(platformsGroup.getByRole('button')).toHaveCount(platforms.length)
  await expect(page.getByRole('button', { name: '重新加载渠道分类' })).toHaveCount(0)
  await expect(page.getByText(/当前没有可上传的渠道分类|新密钥上传与补传已暂停/)).toHaveCount(0)
  await anthropic.click()
  await expect(anthropic).toHaveAttribute('aria-pressed', 'true')
  await expect(anthropic).not.toContainText(/\d+\s*个分类/)
  await expect(formats.getByRole('button')).toHaveCount(2)
  await expect(official).toHaveAttribute('aria-pressed', 'true')
  await expect(enterprise).toBeVisible()
  const [officialBox, enterpriseBox] = await Promise.all([official.boundingBox(), enterprise.boundingBox()])
  expect(enterpriseBox!.width).toBeGreaterThan(officialBox!.width)
  const grid = page.locator('.upload-grid')
  const credentials = grid.locator('.upload-credentials')
  const preview = credentials.locator('.key-preview')
  const hint = credentials.locator('.format-hint')
  const submit = grid.locator('.submit-row .el-button--primary')
  const batchTab = credentials.getByRole('tab', { name: '批量上传' })
  await expect(batchTab).toHaveAttribute('aria-selected', 'true')
  await expect(preview).toContainText('sk-ant-xxx1')
  await expect(preview).toContainText('sk-ant-xxx2')
  await expect(preview).toContainText(/sk-ant-xxx2[\s\S]+sk-ant-\.\.\./)
  await expect(hint).toHaveCount(0)
  await expect(credentials.locator('input, textarea')).toHaveCount(0)
  await expect(submit).toBeDisabled()
  const [modeBounds, categoryBounds, credentialsBounds, previewBounds] = await Promise.all(
    [batchTab, anthropic, credentials, preview].map(item => item.boundingBox())
  )
  expect(categoryBounds!.x + categoryBounds!.width).toBeLessThanOrEqual(credentialsBounds!.x)
  expect(modeBounds!.x).toBeGreaterThanOrEqual(credentialsBounds!.x)
  expect(modeBounds!.y + modeBounds!.height).toBeLessThanOrEqual(previewBounds!.y)
  await expectActionsBelow(grid.locator('.upload-options'), grid.locator('.submit-row'), 20)
  const singleTab = credentials.getByRole('tab', { name: '单个上传' })
  await singleTab.click()
  await expect(singleTab).toHaveAttribute('aria-selected', 'true')
  await expect(preview).toContainText('sk-ant-...')
  await expect(hint).toContainText('sk-ant-...')
  await grid.getByRole('button', { name: /高级选项/ }).click()
  const drawer = page.getByRole('dialog', { name: /高级选项/ })
  const modelsItem = drawer.locator('.models-item')
  const modelSelect = modelsItem.getByRole('combobox')
  await modelSelect.press('Enter')
  await page.getByRole('option', { name: 'claude-mini', exact: true }).click()
  await modelSelect.press('Escape')
  await expect(modelsItem).toContainText('claude-mini')
  await drawer.locator('.el-drawer__close-btn').click()
  await expect(drawer).toBeHidden()
  await expect(submit).toBeDisabled()
  await enterprise.click()
  await expect(enterprise).toHaveAttribute('aria-pressed', 'true')
  await expect(preview).toContainText('sk-ant-oat')
  await expect(hint).toHaveCount(0)
  await expect(credentials.locator('input, textarea')).toHaveCount(0)
  await grid.getByRole('button', { name: /高级选项/ }).click()
  await modelSelect.press('Enter')
  await expect(page.getByRole('option', { name: 'claude-mini', exact: true })).toHaveCount(0)
  await page.getByRole('option', { name: 'enterprise-fixture', exact: true }).click()
  await modelSelect.press('Escape')
  await expect(modelsItem).toContainText('enterprise-fixture')
  await drawer.locator('.el-drawer__close-btn').click()
  await expect(drawer).toBeHidden()
  await expect(submit).toBeDisabled()
  await platformsGroup.getByRole('button', { name: '共享平台', exact: true }).click()
  await expect(formats.getByRole('button')).toHaveCount(1)
  await official.click()
  await expect(official).toHaveAttribute('aria-pressed', 'true')
  await expect(official.locator('.format-marker svg')).toBeVisible()
  expect((await official.boundingBox())!.width).toBeCloseTo(officialBox!.width, 0)
  await expect(preview).toContainText('sk-ant-')
  await platformsGroup.getByRole('button', { name: '未支持平台', exact: true }).click()
  await expect(formats.getByRole('button', { name: 'Vercel Claude', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await expect(credentials.locator('input, textarea')).toHaveCount(0)
  await expect(submit).toBeDisabled()
  await expect(page.getByLabel('密钥列表（每行一个）', { exact: true })).toHaveCount(0)
  await page.setViewportSize({ width: 390, height: 844 })
  await anthropic.click()
  await batchTab.click()
  await expectActionsBelow(preview, grid.locator('.submit-row'), 14)
  expect(uploads).toEqual([])
})

async function mockUploadPage(page: Page) {
  await installApiMocks(page)
  await page.route('**/api/v1/menurole*', route => route.fulfill(json({
    code: 200,
    data: [{
      path: '/channel-menu', component: 'Layout', visible: '0',
      menuName: 'ChannelMenu', title: '渠道管理',
      children: [{
        path: '/nasub/admin/upload', component: '/nasub/admin/upload/index', visible: '0',
        menuName: 'NaSubAdminUpload', title: '上传密钥'
      }]
    }]
  })))
  return mockUploadTasks(page)
}

test('caps the batch key list on tall screens and keeps a compact mobile editor', async({ context, page }) => {
  await page.setViewportSize({ width: 2552, height: 1274 })
  await authenticate(context)
  await mockUploadPage(page)
  await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({
    code: 200, data: [{ id: 1, code: 'google', name: 'Google', categories: [
      { code: 'google_as_gemini', name: 'AI Studio Gemini', channel_type: 24, upload_supported: true }
    ] }]
  })))
  await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({
    code: 200, data: [{ type: 24, models: '' }]
  })))
  await page.goto('/#/nasub/admin/upload')
  const list = page.getByLabel('密钥列表（每行一个）', { exact: true })
  const actions = page.locator('.submit-row')
  await expect(list).toBeVisible()
  const form = (await page.locator('.form-card').boundingBox())!
  expect(Math.abs(form.y + form.height - 820)).toBeLessThan(10)
  expect((await list.boundingBox())!.height).toBeCloseTo(558, 0)
  await expectActionsBelow(page.locator('.upload-options'), actions, 20)

  await page.setViewportSize({ width: 1366, height: 768 })
  await expect(actions).toBeInViewport({ ratio: 1 })
  await page.setViewportSize({ width: 390, height: 844 })
  // Wait for the desktop sidebar to collapse before measuring the single column.
  await expect.poll(async() => (await list.boundingBox())!.width).toBeGreaterThan(280)
  const mobile = (await list.boundingBox())!
  expect(mobile.height).toBeGreaterThanOrEqual(192)
  expect(mobile.height).toBeLessThanOrEqual(280)
  expect(mobile.x + mobile.width).toBeLessThanOrEqual(390)
  await expectActionsBelow(list, actions, 14)
})

test('shows model range, RPM and proxy settings in the right drawer for both upload modes', async({ context, page }) => {
  await authenticate(context)
  const { uploads } = await mockUploadPage(page)
  await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({
    code: 200, data: [{ id: 1, code: 'azure', name: 'Azure', categories: [
      { code: 'azure_gpt', name: 'Azure GPT', channel_type: 3, upload_supported: true }
    ] }]
  })))
  await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({
    code: 200, data: [{ type: 3, models: '' }]
  })))
  await page.setViewportSize({ width: 1440, height: 1080 })
  await page.goto('/#/nasub/admin/upload')
  const options = page.locator('.upload-options')
  const label = options.locator('.label-item')
  const labelInput = label.getByRole('textbox', { name: /标签 \/ 分组/ })
  await expect(label.getByText('（可选）', { exact: true })).toBeVisible()
  await expect(labelInput).toHaveAttribute('placeholder', /自动生成.*全新.*客户A-20260701/)
  const help = label.getByRole('button')
  const tooltip = page.getByRole('tooltip').filter({ hasText: /标签/ })
  await help.hover()
  await expect(tooltip).toBeVisible()
  await page.mouse.move(0, 0)
  await expect(tooltip).toBeHidden()
  await labelInput.focus()
  await page.keyboard.press('Shift+Tab')
  await expect(help).toBeFocused()
  await expect(tooltip).toBeVisible()
  await page.keyboard.press('Tab')
  await expect(labelInput).toBeFocused()
  await expect(tooltip).toBeHidden()
  const toggle = options.getByRole('button', { name: /高级选项/ })
  const credentials = page.locator('.upload-credentials')
  const drawer = page.getByRole('dialog', { name: /高级选项/ })
  const models = drawer.locator('.models-item').getByRole('combobox')
  const rpm = drawer.getByRole('switch', { name: '启用 RPM 保护' })
  const proxy = drawer.locator('.proxy-item textarea')
  const close = drawer.locator('.el-drawer__close-btn')
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  await expect(toggle).not.toHaveAccessibleName(/模型映射/)
  await expect(drawer).toBeHidden()
  await expect(credentials.getByRole('tab', { name: '批量上传' })).toHaveAttribute('aria-selected', 'true')
  const [labelBox, toggleBox, credentialsBox] = await Promise.all(
    [label, toggle, credentials].map(item => item.boundingBox())
  )
  expect(labelBox!.y + labelBox!.height).toBeLessThanOrEqual(toggleBox!.y)
  expect(toggleBox!.x + toggleBox!.width).toBeLessThanOrEqual(credentialsBox!.x)
  await toggle.click()
  await expect(toggle).toHaveAttribute('aria-expanded', 'true')
  await expect(drawer).toBeVisible()
  await expect(drawer).not.toContainText('模型映射')
  await expect(drawer.getByRole('button', { name: '添加映射' })).toHaveCount(0)
  await expect(models).toBeVisible()
  await drawer.locator('.rpm-switch-row .el-switch').click()
  await expect(rpm).toBeChecked()
  await expect(drawer).toHaveAttribute('id', (await toggle.getAttribute('aria-controls'))!)
  await expect(page.locator('.upload-page .advanced-fields')).toHaveCount(0)
  const drawerGaps = () => drawer.evaluate(el => {
    const bounds = el.getBoundingClientRect()
    const overlay = el.closest('.el-overlay')!.getBoundingClientRect()
    return {
      top: Math.round(bounds.top),
      right: Math.round(overlay.right - bounds.right),
      bottom: Math.round(window.innerHeight - bounds.bottom)
    }
  })
  await expect.poll(drawerGaps).toEqual({ top: 0, right: 0, bottom: 0 })
  expect((await drawer.boundingBox())!.width).toBeCloseTo(520, 0)
  await proxy.fill('socks5://proxy.example.com:1080')
  await close.click()
  await expect(drawer).toBeHidden()

  await page.setViewportSize({ width: 390, height: 844 })
  await credentials.getByRole('tab', { name: '单个上传' }).click()
  await toggle.click()
  await expect(drawer).toBeVisible()
  await expect.poll(drawerGaps).toEqual({ top: 0, right: 0, bottom: 0 })
  expect((await drawer.boundingBox())!.x).toBeCloseTo(0, 0)
  await expect(drawer).not.toContainText('模型映射')
  await expect(models).toBeVisible()
  await expect(rpm).toBeChecked()
  await expect(proxy).toHaveValue('socks5://proxy.example.com:1080')
  await page.keyboard.press('Escape')
  await expect(drawer).toBeHidden()
  await expect(toggle).toHaveAttribute('aria-expanded', 'false')
  expect(uploads).toEqual([])
})

for (const { code, name, type } of [
  { code: 'google_vt_gemini', name: 'Vertex AI Gemini', type: 41 },
  { code: 'google_vt_claude', name: 'Vertex AI Claude', type: 10041 }
]) {
  test(`switches ${name} credentials between service-account JSON and single or batch API keys`, async({ context, page }) => {
    await page.setViewportSize({ width: 2552, height: 1274 })
    await authenticate(context)
    const { uploads } = await mockUploadPage(page)
    await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({
      code: 200, data: [{ id: 7, code: 'google', name: 'Google', categories: [
        { code, name, channel_type: type, upload_supported: true }
      ] }]
    })))
    await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({
      code: 200, data: [{ type, models: '' }]
    })))
    await page.goto('/#/nasub/admin/upload')

    const pane = page.locator('.upload-credentials')
    const formats = pane.getByRole('radiogroup', { name: '密钥格式', exact: true })
    const jsonOption = formats.getByRole('radio', { name: '服务账号 JSON' })
    const apiOption = formats.getByRole('radio', { name: 'API Key', exact: true })
    const editor = pane.locator('.key-input')
    const jsonEditor = editor.getByLabel('服务账号 JSON', { exact: true })
    const batchEditor = editor.getByLabel('每行一个 API Key', { exact: true })
    const singleEditor = editor.getByLabel('API Key', { exact: true })
    const importButton = editor.getByRole('button', { name: '导入 JSON 文件' })
    const region = pane.getByRole('textbox', { name: /默认区域$/ })
    const project = pane.getByRole('textbox', { name: /Google Cloud 项目 ID/ })
    const isClaude = code === 'google_vt_claude'
    const entryModes = editor.getByRole('radiogroup', { name: '录入方式' })
    const pickFile = entryModes.getByText('上传文件', { exact: true })
    const pasteText = entryModes.getByText('粘贴文本', { exact: true })
    const actions = page.locator('.upload-grid > .submit-row')
    const submit = actions.locator('.el-button--primary')
    const credential = { type: 'service_account', project_id: 'demo-project', private_key: 'fixture', client_email: 'demo@example.invalid' }

    await expect(jsonOption).toBeChecked()
    await expect(editor.locator('input[type=file]')).toHaveAttribute('multiple', '')
    await expect(project).toHaveCount(0)
    if (isClaude) {
      await expect(pane.locator('.provider-fields')).toHaveCount(0)
      await expect(pickFile).toBeVisible()
      await expect(jsonEditor).toHaveCount(0)
      expect((await editor.locator('.json-drop').boundingBox())!.height).toBeCloseTo(558, 0)
      await pasteText.click()
      await expect(editor.locator('input[type=file]')).toHaveCount(0)
    } else {
      await expect(region).toHaveValue('global')
      await region.fill('asia-east1')
      await expect(importButton).toBeVisible()
      await expect(entryModes).toHaveCount(0)
    }
    expect((await jsonEditor.boundingBox())!.height).toBeCloseTo(isClaude ? 558 : 272, 0)
    await expectActionsBelow(page.locator('.upload-options .advanced-toggle'), actions, 20)
    await expect(submit).toBeInViewport({ ratio: 1 })
    await jsonEditor.fill(JSON.stringify(credential, null, 2))
    await expect(submit).toBeEnabled()
    await formats.getByText('API Key', { exact: true }).click()
    await expect(apiOption).toBeChecked()
    await expect(entryModes).toHaveCount(0)
    if (isClaude) {
      await expect(project).toHaveValue('')
      await expect(pane.locator('.vreg')).toHaveCount(0)
    } else {
      await expect(project).toHaveCount(0)
      await expect(region).toHaveValue('asia-east1')
    }
    await expect(batchEditor).toHaveValue('')
    expect((await batchEditor.boundingBox())!.height).toBeCloseTo(558, 0)
    await expect(submit).toBeDisabled()
    await expect(importButton).toHaveCount(0)
    await expect(editor.locator('input[type=file]')).toHaveCount(0)

    await batchEditor.fill('AQ.fixture-one\n' + JSON.stringify(credential))
    await expect(pane.locator('.key-format-error')).toContainText('第 2 行')
    await expect(submit).toBeDisabled()
    const batch = 'AQ.fixture-one\nAIza-fixture-two'
    await batchEditor.fill(batch)
    await submit.click()
    await expect.poll(() => uploads.length).toBe(1)
    expect(uploads[0]).toMatchObject({
      type, category_code: code, key: batch, mode: 'multi_to_single', multi_key_mode: 'random',
      extra: { settings: '{"vertex_key_type":"api_key"}' }
    })
    const regionExtra: { other?: string } = {}
    if (!isClaude) {
      const regions = (uploads[0]!.extra as { other: string }).other
      expect(JSON.parse(regions)).toMatchObject({ default: 'asia-east1' })
      regionExtra.other = regions
    }
    expect(uploads[0]!.extra).toEqual({ ...regionExtra, settings: '{"vertex_key_type":"api_key"}' })

    await pane.getByRole('tab', { name: '单个上传' }).click()
    await expect(apiOption).toBeChecked()
    await expect(singleEditor).toHaveAttribute('type', 'password')
    await expectActionsBelow(page.locator('.upload-options'), actions, 20)
    const singleSettings: Record<string, string> = { vertex_key_type: 'api_key' }
    if (isClaude) {
      await project.fill('fixture-project')
      singleSettings.vertex_project_id = 'fixture-project'
    }
    await singleEditor.fill('AQ.fixture-single')
    await submit.click()
    await expect.poll(() => uploads.length).toBe(2)
    expect(uploads[1]).toMatchObject({ type, category_code: code, key: 'AQ.fixture-single', mode: 'single' })
    expect(uploads[1]!.extra).toEqual({ ...regionExtra, settings: JSON.stringify(singleSettings) })
    await expect(singleEditor).toHaveValue('')
    await singleEditor.fill('AQ.fixture-unsent')
    await formats.getByText('服务账号 JSON', { exact: true }).click()
    await expect(jsonOption).toBeChecked()
    if (isClaude) {
      await expect(region).toHaveCount(0)
      await expect(pickFile).toBeVisible()
      await expect(jsonEditor).toHaveCount(0)
    } else {
      await expect(region).toHaveValue('asia-east1')
      await expect(jsonEditor).toHaveValue('')
      await expect(importButton).toBeVisible()
    }
    await expect(project).toHaveCount(0)
    await expect(submit).toBeDisabled()
    await expect(editor.locator('input[type=file]')).not.toHaveAttribute('multiple', '')
    await editor.locator('input[type=file]').setInputFiles({
      name: 'service-account-fixture.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(credential, null, 2))
    })
    await submit.click()
    await expect.poll(() => uploads.length).toBe(3)
    expect(uploads[2]).toMatchObject({ type, category_code: code, key: JSON.stringify(credential), mode: 'single' })
    expect(uploads[2]!.extra).toEqual({ ...regionExtra, settings: '{"vertex_key_type":"json"}' })
    if (isClaude) {
      await pane.getByRole('tab', { name: '批量上传' }).click()
      const accounts = [credential, { ...credential, project_id: 'second-fixture' }]
      const dropzone = editor.getByRole('button', { name: /点击或把服务账号/ })
      const files = await page.evaluateHandle(accounts => {
        const transfer = new DataTransfer()
        accounts.forEach((account, i) => transfer.items.add(
          new File([JSON.stringify(account, null, 2)], `account-${i}.json`, { type: 'application/json' })
        ))
        return transfer
      }, accounts)
      await dropzone.dispatchEvent('drop', { dataTransfer: files })
      await files.dispose()
      await expect(editor).toContainText('已选择 2 个文件')
      await expect(jsonEditor).toHaveCount(0)
      await expect(editor).not.toContainText(credential.client_email)
      expect(uploads).toHaveLength(3)
      await submit.click()
      await expect.poll(() => uploads.length).toBe(4)
      expect(uploads[3]).toMatchObject({
        type, mode: 'multi_to_single', key: accounts.map(account => JSON.stringify(account)).join('\n')
      })
      await expect(submit).toBeDisabled()
    }
  })
}

test('uploads Foundry, Vertex and Vercel Claude credentials using their respective receiving categories', async({ context, page }) => {
  await authenticate(context)
  const { uploads } = await mockUploadPage(page)
  const vertexAccount = { type: 'service_account', project_id: 'local-example', private_key: 'fixture', client_email: 'test@example.invalid' }
  const cases = [
    { code: 'azure_claude', name: 'Azure Claude', type: 10003, key: 'test-foundry|fixture-a\ntest-foundry|fixture-b' },
    { code: 'google_vt_claude', name: 'Vertex AI Claude', type: 10041, key: JSON.stringify(vertexAccount, null, 2) },
    { code: 'vercel_claude', name: 'Vercel Claude', type: 10014, key: 'vck_fixture_a\ngw_fixture_b' }
  ]
  await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({
    code: 200, data: [{ id: 9, code: 'claude', name: 'Claude', categories: cases.map(({ code, name, type }) =>
      ({ code, name, channel_type: type, upload_supported: true, models: ['test-model'] })) }]
  })))
  await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({
    code: 200, data: cases.map(({ type }) => ({ type, models: 'test-model' }))
  })))
  await page.goto('/#/nasub/admin/upload')
  const formats = page.getByRole('group', { name: '密钥类型', exact: true })
  const submit = page.locator('.submit-row .el-button--primary')
  for (const [i, item] of cases.entries()) {
    await formats.getByRole('button', { name: item.name, exact: true }).click()
    const vertex = item.code === 'google_vt_claude'
    const key = page.getByRole('textbox', { name: vertex ? '服务账号 JSON' : '密钥列表（每行一个）', exact: true })
    await page.getByRole('tab', { name: vertex ? '单个上传' : '批量上传' }).click()
    if (vertex) {
      const formats = page.getByRole('radiogroup', { name: '密钥格式' })
      await expect(formats.getByRole('radio', { name: '服务账号 JSON' })).toBeChecked()
      await expect(formats.getByText('API Key', { exact: true })).toBeVisible()
      await page.getByRole('radiogroup', { name: '录入方式' }).getByText('粘贴文本', { exact: true }).click()
      await expect(page.locator('.upload-credentials .vreg')).toHaveCount(0)
    }
    await key.fill('sk-ant-wrong-format')
    await expect(submit).toBeDisabled()
    await key.fill(item.key)
    await expect(submit).toBeEnabled()
    await submit.click()
    await expect.poll(() => uploads.length).toBe(i + 1)
    expect(uploads[i]).toMatchObject({
      type: item.type, category_code: item.code, mode: vertex ? 'single' : 'multi_to_single',
      key: vertex ? JSON.stringify(vertexAccount) : item.key
    })
    if (vertex) expect(uploads[i]?.extra).toEqual({ settings: '{"vertex_key_type":"json"}' })
    await expect(page.locator('.upload-task')).toHaveCount(i + 1)
    await expect(page.getByRole('dialog')).toHaveCount(0)
  }
})

test('tracks background uploads only for the current visit to the upload page', async({ context, page }) => {
  await page.setViewportSize({ width: 2552, height: 1274 })
  await authenticate(context)
  const { uploads, tasks } = await mockUploadPage(page)
  let historyReads = 0
  page.on('request', request => {
    if (new URL(request.url()).searchParams.has('upload_tasks')) historyReads++
  })
  await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({
    code: 200, data: [{ id: 1, code: 'anthropic', name: 'Anthropic', categories: [
      { code: 'anthropic_claude', name: 'Anthropic 官方', channel_type: 14, upload_supported: true, models: ['sample-model'] }
    ] }]
  })))
  await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({
    code: 200, data: [{ type: 14, models: 'sample-model' }]
  })))
  await page.goto('/#/nasub/admin/upload')
  const form = page.locator('.form-card')
  const key = form.getByLabel('密钥列表（每行一个）', { exact: true })
  const label = form.locator('.label-item input')
  const submit = form.getByRole('button', { name: '批量提交' })
  const taskPanel = page.locator('section.upload-tasks')
  await label.fill('first-fixture')
  await key.fill('sk-ant-first-fixture\nsk-ant-other-fixture')
  await submit.click()
  await expect(key).toHaveValue('')
  const table = taskPanel.getByRole('table', { name: '上传任务' })
  const firstRow = table.getByRole('row').filter({ has: page.getByRole('rowheader', { name: 'first-fixture' }) })
  await expect(table.getByRole('columnheader')).toHaveText(['批次名称', '密钥格式', '密钥数量', '提交时间', '状态'])
  await expect(firstRow.getByRole('cell').first()).toHaveText('Anthropic 官方')
  await expect(firstRow).toContainText('等待处理')
  await expect(page.getByRole('dialog')).toHaveCount(0)
  const formBox = await form.boundingBox()
  const tasksBox = await taskPanel.boundingBox()
  const content = await page.locator('.page-container').filter({ has: form }).boundingBox()
  expect(Math.abs(formBox!.width - 1340)).toBeLessThanOrEqual(1)
  expect(Math.abs(formBox!.x + formBox!.width / 2 - (content!.x + content!.width / 2))).toBeLessThanOrEqual(1)
  expect(tasksBox!.x).toBeCloseTo(formBox!.x)
  expect(tasksBox!.width).toBeCloseTo(formBox!.width)
  expect(tasksBox!.y).toBeGreaterThanOrEqual(formBox!.y + formBox!.height - 1)

  await label.fill('second-fixture')
  await key.fill('sk-ant-second-fixture')
  await submit.click()
  await expect(key).toHaveValue('')
  const secondRow = table.getByRole('row').filter({ has: page.getByRole('rowheader', { name: 'second-fixture' }) })
  await expect(secondRow).toContainText('等待处理')
  await expect(table.getByRole('rowheader')).toHaveText(['second-fixture', 'first-fixture'])
  expect(uploads).toHaveLength(2)
  const [firstId, secondId] = uploads.map(body => String(body.request_id))
  expect(firstId).not.toBe(secondId)
  const first = tasks.get(firstId!)!
  const second = tasks.get(secondId!)!
  first.status = 'running'
  second.status = 'failed'
  second.precheck_failed = true
  second.error = '模拟模型校验超时'
  second.error_code = 503
  second.retryable = true
  await key.fill('sk-ant-next-draft')
  await expect(firstRow).toContainText('上传中')
  const secondStatus = secondRow.getByRole('cell').last()
  await expect(secondStatus).toHaveText('前置校验失败')
  await expect(secondStatus.getByRole('button')).toHaveCount(0)
  await expect(secondRow).not.toContainText(/失败原因|模拟模型校验超时/)
  await expect(key).toHaveValue('sk-ant-next-draft')

  first.status = 'succeeded'
  first.precheck_failed = true
  const firstName = 'Okey-anthropic_claude-701'
  const otherName = 'Okey-anthropic_claude-702'
  first.channel_names = [firstName, otherName]
  const match = { template_id: 1, template_name: '模拟站点', pool_id: 1, models: 'sample-model' }
  first.result = { label: first.label, ids: [7, 9], matches: [
    { ...match, ok: true, channel_id: 7 }, { ...match, ok: true, channel_id: 9 },
    { ...match, template_id: 2, ok: false, msg: '模拟模型校验超时' }
  ] }
  const firstStatus = firstRow.getByRole('cell').last()
  await expect(firstStatus).toHaveText('部分成功')
  await expect(firstRow).not.toContainText(firstName)
  await expect(firstRow).not.toContainText(otherName)
  await expect(firstRow.locator('details')).toHaveCount(0)
  await expect(firstRow).not.toContainText(/查看明细|模拟模型校验超时/)
  await expect(key).toHaveValue('sk-ant-next-draft')
  await expect(taskPanel).not.toContainText('sk-ant-')
  await expect(secondRow.getByRole('cell').first()).toHaveText('Anthropic 官方')
  await expect(taskPanel.getByRole('alert')).toHaveCount(0)
  const desktop = page.viewportSize()!
  await page.setViewportSize({ width: 390, height: 844 })
  const scroll = table.locator('..')
  expect(await scroll.evaluate(el => el.scrollWidth)).toBeGreaterThan(await scroll.evaluate(el => el.clientWidth))
  expect(await taskPanel.evaluate(el => el.getBoundingClientRect().right)).toBeLessThanOrEqual(391)
  await scroll.scrollIntoViewIfNeeded()
  await scroll.evaluate(el => { el.scrollLeft = el.scrollWidth })
  await expect(firstStatus.getByRole('status')).toBeInViewport()
  await expect(secondStatus.getByRole('status')).toBeInViewport()
  await page.setViewportSize(desktop)

  await label.fill('still-running')
  await submit.click()
  await expect(table.getByRole('rowheader')).toHaveText(['still-running', 'second-fixture', 'first-fixture'])
  const background = tasks.get(String(uploads[2]!.request_id))!
  background.status = 'running'
  await page.goto('/#/dashboard')
  await expect(page.locator('.board-panel')).toBeVisible()
  await page.goBack()
  await expect(key).toBeVisible()
  await expect(taskPanel).toHaveCount(0)
  expect(uploads).toHaveLength(3)

  await label.fill('new-visit')
  await key.fill('sk-ant-new-fixture')
  await submit.click()
  await expect(table.getByRole('rowheader')).toHaveText(['new-visit'])
  const current = tasks.get(String(uploads[3]!.request_id))!
  current.status = 'succeeded'
  current.result = { label: current.label, ids: [12], matches: [{ ...match, ok: true, channel_id: 12 }] }
  await expect(table.getByRole('status')).toHaveText('上传成功')
  await expect(table.getByRole('rowheader')).toHaveText(['new-visit'])
  await page.reload()
  await expect(key).toBeVisible()
  await expect(taskPanel).toHaveCount(0)
  expect(uploads).toHaveLength(4)
  expect(tasks.size).toBe(4)
  expect(historyReads).toBe(0)
})

test('matches the credential format and model roster to the selected channel category', async({ context, page }) => {
  await authenticate(context)
  const { uploads } = await mockUploadPage(page)
  await page.route('**/api/v1/nasub/channel-types?purpose=upload-platforms', route => route.fulfill(json({
    code: 200, data: [{
      id: 5, code: 'test', name: '测试平台', categories: [
        { code: 'aws_bedrock', name: 'AWS Bedrock', channel_type: 33, upload_supported: true, models: ['bedrock-fixture-model', 'bedrock-mini'] },
        { code: 'azure_gpt', name: 'Azure GPT', channel_type: 3, upload_supported: true },
        { code: 'custom_aws_proxy', name: '合作代理', upload_supported: false },
        { code: 'openai_gpt', name: '共享 GPT 服务', displayName: '共享 GPT 服务', channel_type: 1, upload_supported: true }
      ]
    }]
  })))
  await page.route('**/api/v1/nasub/channel-types?purpose=upload', route => route.fulfill(json({
    code: 200, data: [{ type: 33, models: 'template-only-model' }, { type: 3, models: '' }, { type: 1, models: 'openai-fixture-model' }]
  })))
  await page.goto('/#/nasub/admin/upload')

  const options = page.locator('.upload-options')
  const platform = options.getByRole('group', { name: '平台', exact: true })
    .getByRole('button', { name: '测试平台', exact: true })
  const formats = options.getByRole('group', { name: '密钥类型', exact: true })
  const aws = formats.getByRole('button', { name: 'AWS', exact: true })
  const openai = formats.getByRole('button', { name: '共享 GPT 服务', exact: true })
  const unsupported = formats.getByRole('button', { name: '合作代理', exact: true })
  const key = page.getByLabel(/^密钥(?:列表（每行一个）)?$/)
  const submit = page.locator('.submit-row .el-button--primary')
  const error = page.locator('.key-format-error')
  const hint = page.locator('.upload-credentials .format-hint')

  await formats.getByRole('button', { name: 'Azure GPT', exact: true }).click()
  await expect(key).toHaveAttribute('placeholder', /resource-a\|key2[\s\S]+Resource\|ApiKey\|ApiVersion/)
  await expect(key).toHaveValue('')
  await expect(hint).toHaveCount(0)
  await expect(options).not.toContainText('Resource|ApiKey|ApiVersion')
  await page.getByRole('tab', { name: '单个上传' }).click()
  await expect(hint).toContainText('Resource|ApiKey|ApiVersion')
  const [inputBounds, hintBounds] = await Promise.all([key.boundingBox(), hint.boundingBox()])
  expect(inputBounds!.y + inputBounds!.height).toBeLessThanOrEqual(hintBounds!.y)
  await page.getByRole('tab', { name: '批量上传' }).click()
  await aws.click()
  await expect(aws).toHaveAttribute('aria-pressed', 'true')
  await expect(key).toHaveAttribute('placeholder', /AKIAxxx2\|secret2[\s\S]+ABSKxxx3\|us-east-1[\s\S]+自动检测可用区域和模型/)
  await expect(options.getByRole('combobox', { name: 'AWS 区域' })).toHaveCount(0)
  await expect(key).not.toHaveAttribute('placeholder', /Resource\|ApiKey\|ApiVersion/)
  await expect(key).toHaveValue('')
  await expect(hint).toHaveCount(0)
  await expect(page.getByText('凭据类型', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Bedrock 密钥', exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /Claude 代理/ })).toHaveCount(0)
  const [platformBounds, formatBounds, labelBounds] = await Promise.all(
    [platform, formats, options.locator('.label-item')].map(item => item.boundingBox())
  )
  expect(platformBounds!.y + platformBounds!.height).toBeLessThanOrEqual(formatBounds!.y)
  expect(formatBounds!.y + formatBounds!.height).toBeLessThanOrEqual(labelBounds!.y)
  const actions = page.locator('.submit-row')
  await expectActionsBelow(options, actions, 20)
  const desktop = page.viewportSize()!
  await page.setViewportSize({ width: 390, height: 844 })
  await expectActionsBelow(key, actions, 14)
  await page.setViewportSize(desktop)
  await key.fill('sk-ant-fixture')
  await expect(error).toContainText(/第 1 行.*Bedrock/)
  await expectActionsBelow(options, actions, 20)
  await expect(key).toHaveAttribute('aria-invalid', 'true')
  await expect(submit).toBeDisabled()
  expect(uploads).toHaveLength(0)

  await key.fill('AKIAfixture|secret-fixture')
  await expect(submit).toBeEnabled()
  await unsupported.click()
  await expect(unsupported).toHaveAttribute('aria-pressed', 'true')
  await expect(key).toHaveCount(0)
  await expect(submit).toBeDisabled()
  await aws.click()
  await expect(key).toHaveValue('')
  await key.fill('sk-ant-fixture,https://claude.example.invalid')
  await expect(error).toContainText(/第 1 行.*Bedrock/)
  await expect(submit).toBeDisabled()
  expect(uploads).toHaveLength(0)

  const toggle = options.getByRole('button', { name: /高级选项/ })
  const drawer = page.getByRole('dialog', { name: /高级选项/ })
  const model = drawer.locator('.models-item').getByRole('combobox')
  const closeDrawer = drawer.locator('.el-drawer__close-btn')
  await toggle.click()
  await model.press('Enter')
  await expect(page.getByRole('option', { name: 'template-only-model' })).toHaveCount(0)
  await expect(page.getByRole('option', { name: 'bedrock-mini' })).toBeVisible()
  await expect(page.getByRole('option', { name: 'openai-fixture-model' })).toHaveCount(0)
  await page.getByRole('option', { name: 'bedrock-fixture-model' }).click()
  await model.press('Escape')
  await drawer.locator('.proxy-item textarea').fill('https://proxy.example.com:8443')
  await closeDrawer.click()
  await expect(drawer).toBeHidden()
  await key.fill('AKIAfixture|secret-fixture\nAKIAsecond|secret-second')
  await submit.click()
  await expect.poll(() => uploads.length).toBe(1)
  expect(uploads[0]).toMatchObject({
    type: 33, category_code: 'aws_bedrock', key_mode: 'bedrock', key: 'AKIAfixture|secret-fixture\nAKIAsecond|secret-second',
    mode: 'batch', models: 'bedrock-fixture-model', proxy: 'https://proxy.example.com:8443'
  })
  expect(uploads[0]).not.toHaveProperty('multi_key_mode')
  await expect(page.locator('.upload-task')).toContainText('等待处理')
  await expect(page.getByRole('dialog')).toHaveCount(0)

  await openai.click()
  await expect(key).toHaveValue('')
  await toggle.click()
  await model.press('Enter')
  await expect(page.getByRole('option', { name: 'openai-fixture-model' })).toBeVisible()
  await expect(page.getByRole('option', { name: 'bedrock-fixture-model' })).toHaveCount(0)
  await model.press('Escape')
  await closeDrawer.click()
  await expect(drawer).toBeHidden()
  await key.fill('sk-ant-fixture')
  await expect(error).toContainText(/第 1 行.*格式不匹配/)
  await expect(submit).toBeDisabled()
  expect(uploads).toHaveLength(1)

  await aws.click()
  await expect(aws).toHaveAttribute('aria-pressed', 'true')
  await expect(key).toHaveValue('')
  await key.fill('AKIAfixture|secret-fixture|us-east-1')
  await expect(submit).toBeDisabled()
  await key.fill('AKIAfixture|secret-fixture')
  await submit.click()
  await expect.poll(() => uploads.length).toBe(2)
  expect(uploads[1]).toMatchObject({
    type: 33, key_mode: 'bedrock', key: 'AKIAfixture|secret-fixture'
  })
  await key.fill('ABSK')
  await expect(error).toContainText('完整的 ABSK 密钥')
  await expect(submit).toBeDisabled()
  await key.fill('ABSK-fixture')
  await submit.click()
  await expect.poll(() => uploads.length).toBe(3)
  expect(uploads[2]).toMatchObject({ key_mode: 'bedrock', key: 'ABSK-fixture' })
  await key.fill('ABSK-first|us-east-1\nABSK-second|us-east-1')
  await submit.click()
  await expect.poll(() => uploads.length).toBe(4)
  expect(uploads[3]).toMatchObject({
    type: 33, category_code: 'aws_bedrock', key_mode: 'bedrock',
    key: 'ABSK-first|us-east-1\nABSK-second|us-east-1', mode: 'batch'
  })
})
