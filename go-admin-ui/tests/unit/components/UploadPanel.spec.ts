import { describe, it, expect, vi, beforeAll, beforeEach } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, KeepAlive, nextTick, ref, type Component, type ComponentPublicInstance } from 'vue'
import ElementPlus from 'element-plus'
import { i18n } from '@/lang'
import UploadPanel from '@/components/nasub/UploadPanel.vue'
import CategoryPicker from '@/components/nasub/CategoryPicker.vue'
import ProviderFields from '@/components/nasub/ProviderFields.vue'

const mocks = vi.hoisted(() => ({
  startUploadTask: vi.fn(),
  getUploadTask: vi.fn(),
  listUploadTasks: vi.fn(),
  listUploadPlatforms: vi.fn(),
  listChannelTypes: vi.fn()
}))

vi.mock('@/api/nasub', () => mocks)

const route = vi.hoisted(() => ({ query: {} as Record<string, string> }))
vi.mock('vue-router', () => ({ useRoute: () => route }))

vi.mock('element-plus', async importOriginal => ({
  ...(await importOriginal<typeof import('element-plus')>()),
  ElMessage: { error: vi.fn(), success: vi.fn(), warning: vi.fn() },
  ElMessageBox: { alert: vi.fn() }
}))

const taskInfo = (request_id: string, label: string) => ({
  request_id, label, category_code: 'anthropic_claude', key_count: 1, submitted_at: new Date().toISOString()
})

const okResponse = (requestId: string, label: string, ids: number[], replayed = false) => ({
  code: 200,
  data: {
    ...taskInfo(requestId, label), status: 'succeeded',
    result: { label, ids, replayed }
  }
})

const sent = (n: number) => mocks.startUploadTask.mock.calls[n]?.[0] as Record<string, unknown>

const supported = [
  { code: 'anthropic_claude', name: 'Anthropic 官方', channel_type: 14 },
  { code: 'openai_gpt', name: 'OpenAI', channel_type: 1 },
  { code: 'azure_gpt', name: 'Azure GPT', channel_type: 3 },
  { code: 'google_vt_gemini', name: 'Vertex AI', channel_type: 41 },
  { code: 'azure_claude', name: 'Azure Claude', channel_type: 10003 },
  { code: 'google_vt_claude', name: 'Vertex AI Claude', channel_type: 10041 },
  { code: 'vercel_claude', name: 'Vercel Claude', channel_type: 10014 },
  { code: 'google_as_gemini', name: 'Gemini', channel_type: 24 },
  { code: 'openrouter_claude', name: 'OpenRouter', channel_type: 20 },
  { code: 'aws_bedrock', name: 'AWS', channel_type: 33 }
]
const platform = {
  id: 9, name: '测试平台', code: 'primary', categories: supported.map(item => ({ ...item, upload_supported: true }))
}

async function chooseCategory(wrapper: VueWrapper, name: string) {
  await wrapper.get(`.category-option[aria-label="${name}"]`).trigger('click')
}

async function switchMode(wrapper: VueWrapper, mode: 'single' | 'batch') {
  wrapper.getComponent<ComponentPublicInstance>('.upload-tabs').vm.$emit('update:modelValue', mode)
  await nextTick()
}

/** 本 spec 用到的面板内部状态（<script setup> 的绑定经 vm 可读写）。 */
interface Panel {
  pickedModels: string[]
  label: string
  keyRaw: string
  ready: boolean
  requestId: string
  submitting: boolean
  runSubmit: () => Promise<void>
}

beforeAll(() => {
  if (!('ResizeObserver' in globalThis)) {
    globalThis.ResizeObserver = class {
      observe() { /* noop */ }
      unobserve() { /* noop */ }
      disconnect() { /* noop */ }
    }
  }
})

beforeEach(() => {
  route.query = {}
  mocks.startUploadTask.mockReset().mockImplementation(async payload => okResponse(payload.request_id, payload.label, [1]))
  mocks.getUploadTask.mockReset()
  mocks.listUploadTasks.mockReset().mockResolvedValue({ code: 200, data: [] })
  mocks.listUploadPlatforms.mockReset().mockResolvedValue({ code: 200, data: [platform] })
  mocks.listChannelTypes.mockReset().mockResolvedValue({
    code: 200, data: supported.map(item => ({ type: item.channel_type, models: item.channel_type === 14 ? 'claude-x' : '' }))
  })
})

async function mountPanel(component: Component = UploadPanel, attachTo?: HTMLElement, stubOverrides: Record<string, boolean> = {}) {
  const wrapper = mount(component, {
    attachTo,
    global: {
      plugins: [ElementPlus, i18n],
      stubs: {
        teleport: true,
        // 面板自己的职责之外的子组件：只占位，不参与
        ChannelKeyInput: {
          props: { content: String, mode: String, keyPlaceholder: String, hideNote: Boolean },
          emits: ['update:content'],
          template: '<div class="key-stub" :data-ph="keyPlaceholder" />'
        },
        ProviderFields: true,
        // 真 el-select / el-tabs 在 jsdom 里跑不起来（弹层与尺寸观察链）
        'el-select': {
          props: ['modelValue', 'multiple', 'filterable', 'placeholder', 'disabled'],
          emits: ['update:modelValue'],
          template: '<div class="select-stub"><slot /></div>'
        },
        'el-option': { props: ['label', 'value'], template: '<span class="option-stub">{{ label }}</span>' },
        'el-tabs': { props: ['modelValue'], emits: ['update:modelValue'], template: '<div class="tabs-stub"><slot /></div>' },
        'el-tab-pane': { props: ['name', 'disabled', 'label'], template: '<div><slot name="label">{{ label }}</slot><slot /></div>' },
        'el-icon': { template: '<i><slot /></i>' },
        ...stubOverrides
      }
    }
  })
  await flushPromises()
  return wrapper
}

async function mountCachedPanel() {
  const shown = ref(true)
  const host = await mountPanel(defineComponent({
    setup: () => () => h(KeepAlive, null, { default: () => shown.value ? h(UploadPanel) : null })
  }))
  const panel = host.findComponent(UploadPanel)
  async function revisit() {
    shown.value = false
    await nextTick()
    shown.value = true
    await flushPromises()
  }
  return { host, panel, revisit }
}

/** 摆好一份可提交的表单：Anthropic（14，无类型附加字段）+ 分组 + 模型 + 标识 + 密钥。 */
async function fillForm(wrapper: VueWrapper) {
  const vm = wrapper.vm as unknown as Panel
  vm.pickedModels = ['claude-x']
  vm.label = 'batch'
  vm.keyRaw = 'sk-ant-first'
  await nextTick()
  expect(vm.ready).toBe(true)
}

it('counts repeated key lines toward the 500-key limit on a new aggregate upload', async() => {
  const wrapper = await mountPanel()
  const vm = wrapper.vm as unknown as Panel
  const keys = Array<string>(500).fill('sk-ant-example').join('\n')
  vm.keyRaw = keys
  await nextTick()
  expect(vm.ready).toBe(true)

  vm.keyRaw = keys + '\nsk-ant-example'
  await nextTick()
  expect(vm.ready).toBe(false)
  expect(wrapper.get('.key-format-error').text()).toContain('500')
  wrapper.unmount()
})

it('keeps supported categories browsable without collecting keys when receiving is paused', async() => {
  mocks.listChannelTypes.mockResolvedValueOnce({ code: 200, data: [] })
  const wrapper = await mountPanel()
  expect(mocks.listChannelTypes).toHaveBeenCalledWith('upload')
  expect(mocks.listUploadPlatforms).toHaveBeenCalledOnce()
  expect(wrapper.get('.type-card[aria-label="测试平台"]').attributes('aria-pressed')).toBe('true')
  await chooseCategory(wrapper, 'Anthropic 官方')
  expect(wrapper.get('.category-option[aria-label="Anthropic 官方"]').attributes('aria-pressed')).toBe('true')
  const preview = wrapper.get('.upload-credentials .key-preview')
  expect(preview.text()).toContain('sk-ant-xxx1')
  expect(preview.text()).toContain('sk-ant-xxx2')
  await switchMode(wrapper, 'single')
  expect(preview.text()).toContain('sk-ant-...')
  await chooseCategory(wrapper, 'OpenAI')
  expect(wrapper.get('button[aria-label="OpenAI"]').attributes('aria-pressed')).toBe('true')
  expect(preview.text()).toContain('sk-...')
  await chooseCategory(wrapper, 'AWS')
  expect(preview.text()).toBe('AKIAxxx1|secret1')
  expect(wrapper.find('.key-mode-pills').exists()).toBe(false)
  expect(wrapper.find('.form-card > .el-alert').exists()).toBe(false)
  expect(wrapper.find('.key-stub').exists()).toBe(false)
  await wrapper.get('.upload-options .advanced-toggle').trigger('click')
  await flushPromises()
  const fields = wrapper.get('.advanced-fields')
  expect(fields.get('.rpm-block input').attributes('disabled')).toBeDefined()
  expect(fields.get('.proxy-item textarea').attributes('disabled')).toBeDefined()
  expect(wrapper.get('.submit-row .el-button--primary').attributes('disabled')).toBeDefined()
  expect(mocks.startUploadTask).not.toHaveBeenCalled()
  wrapper.unmount()
})

it('uses each category’s models even for the same type, falling back to the type roster only for legacy entries', async() => {
  const sharedType = { channel_type: 1, upload_supported: true }
  mocks.listUploadPlatforms.mockResolvedValueOnce({ code: 200, data: [{
    ...platform, categories: [
      { ...sharedType, code: 'openai_gpt', name: 'OpenAI', models: ['standard', 'standard-mini'] },
      { ...sharedType, code: 'partner', name: '合作 GPT', models: ['partner-a', 'partner-b'] },
      { ...sharedType, code: 'empty', name: '空清单', models: [] },
      { ...sharedType, code: 'legacy', name: '旧版分类' }
    ]
  }] })
  mocks.listChannelTypes.mockResolvedValueOnce({ code: 200, data: [{ type: 1, models: 'legacy-model' }] })
  const wrapper = await mountPanel()
  await wrapper.get('.advanced-toggle').trigger('click')
  await flushPromises()
  const select = wrapper.getComponent<ComponentPublicInstance>('.models-item .select-stub')
  const options = () => select.findAll('.option-stub').map(option => option.text())
  expect(options()).toEqual(['standard', 'standard-mini'])
  select.vm.$emit('update:modelValue', ['standard-mini'])
  await nextTick()
  await chooseCategory(wrapper, '合作 GPT')
  expect(select.props()).toMatchObject({ modelValue: [] })
  expect(options()).toEqual(['partner-a', 'partner-b'])
  select.vm.$emit('update:modelValue', ['partner-b'])
  const vm = wrapper.vm as unknown as Panel
  vm.keyRaw = 'sk-partner-fixture'
  await nextTick()
  await wrapper.get('.submit-row .el-button--primary').trigger('click')
  await flushPromises()
  expect(sent(0)).toMatchObject({ type: 1, category_code: 'partner', platform_id: platform.id, models: 'partner-b' })
  await chooseCategory(wrapper, '空清单')
  expect(options()).toEqual([])
  await chooseCategory(wrapper, '旧版分类')
  expect(options()).toEqual(['legacy-model'])
  wrapper.unmount()
})

it('shows the original batch models as read-only on retry, including models removed from the category', async() => {
  route.query = { retry: '21', type: '1', models: 'retired,still-available' }
  mocks.listUploadPlatforms.mockResolvedValueOnce({ code: 200, data: [{
    ...platform, categories: [{ code: 'openai_gpt', name: 'OpenAI', channel_type: 1, upload_supported: true, models: ['still-available', 'new-model'] }]
  }] })
  const wrapper = await mountPanel()
  await wrapper.get('.advanced-toggle').trigger('click')
  await flushPromises()
  expect(wrapper.getComponent<ComponentPublicInstance>('.models-item .select-stub').props()).toMatchObject({
    modelValue: ['retired', 'still-available'], disabled: true
  })
  wrapper.unmount()
})

it('keeps a paused Foundry retry on its original format even when Azure GPT is receiving keys', async() => {
  route.query = { retry: '22', type: '10003', mode: 'single' }
  mocks.listChannelTypes.mockResolvedValueOnce({ code: 200, data: [{ type: 3, models: 'gpt-model' }] })
  const wrapper = await mountPanel()
  const formats = wrapper.findAll('.category-option').map(option => option.attributes('aria-label'))
  expect(formats).toEqual(['Azure Claude'])
  expect(wrapper.find('.key-stub').exists()).toBe(false)
  expect(wrapper.get('.submit-row .el-button--primary').attributes('disabled')).toBeDefined()
  wrapper.unmount()
})

it.each([
  { receiving: true, entry: '.mode-row' },
  { receiving: false, entry: '.key-preview' }
])('shows batch instructions inside $entry and single instructions below it', async({ receiving, entry }) => {
  if (!receiving) mocks.listChannelTypes.mockResolvedValueOnce({ code: 200, data: [] })
  mocks.listUploadPlatforms.mockResolvedValueOnce({ code: 200, data: [{
    ...platform, categories: [...platform.categories, { code: 'custom', name: '自定义格式', upload_supported: false }]
  }] })
  const w = await mountPanel()
  const credentials = w.get('.upload-credentials')
  await chooseCategory(w, 'Azure GPT')
  const azureHint = i18n.global.t('nasub.channels.tf.azureKeyHint')
  const examples = () => receiving
    ? credentials.get('.key-stub').attributes('data-ph')
    : credentials.get('.key-preview').text()
  expect(examples()).toMatch(/^resource-a\|key1[\s\S]+resource-a\|key2/)
  expect(examples()).toContain(azureHint)
  expect(credentials.find('.format-hint').exists()).toBe(false)
  expect(w.get('.upload-options').text()).not.toContain(azureHint)
  await chooseCategory(w, 'AWS')
  const awsHint = i18n.global.t('nasub.channels.tf.awsBedrockHint')
  expect(examples()).toMatch(/^AKIAxxx1\|secret1[\s\S]+AKIAxxx2\|secret2/)
  expect(examples()).toContain(awsHint)
  expect(examples()).not.toContain(azureHint)
  expect((w.vm as unknown as Panel).keyRaw).toBe('')
  await switchMode(w, 'single')
  const hint = credentials.get('.format-hint')
  expect(hint.text()).toContain(awsHint)
  expect(credentials.get(entry).element.compareDocumentPosition(hint.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(examples()).toBe('AKIAxxx1|secret1')
  await chooseCategory(w, '自定义格式')
  expect(credentials.find('.format-hint').exists()).toBe(false)
  w.unmount()
})

it('loads the catalog on entry and reloads it on return after an error', async() => {
  mocks.listUploadPlatforms.mockRejectedValueOnce(new Error('unavailable')).mockResolvedValueOnce({ code: 200, data: [] })
  const { host, panel: wrapper, revisit } = await mountCachedPanel()
  expect(wrapper.text()).toContain(i18n.global.t('nasub.upload.categoryLoadFailed'))
  expect(wrapper.find('.key-stub').exists()).toBe(false)
  expect(mocks.listUploadPlatforms).toHaveBeenCalledOnce()
  expect(mocks.listChannelTypes).toHaveBeenCalledOnce()
  await revisit()
  expect(mocks.listUploadPlatforms).toHaveBeenCalledTimes(2)
  expect(mocks.listChannelTypes).toHaveBeenCalledTimes(2)
  expect(wrapper.text()).toContain(i18n.global.t('nasub.upload.noPlatforms'))
  expect(wrapper.find('button[aria-label="Anthropic"]').exists()).toBe(false)
  expect(wrapper.find('.submit-row').exists()).toBe(false)
  expect(mocks.startUploadTask).not.toHaveBeenCalled()
  host.unmount()
})

it('shows the selected platform’s formats by configured display name and submits the selected API type', async() => {
  mocks.listUploadPlatforms.mockResolvedValueOnce({ code: 200, data: [
    { ...platform, categories: [{ code: 'openai_gpt', name: 'OpenAI 官方', channel_type: 1, upload_supported: true }] },
    { id: 11, code: 'regional', name: '区域合作平台', categories: [
      { code: 'anthropic_claude', name: 'Anthropic 官方', displayName: '合作 Claude', channel_type: 72, upload_supported: true },
      { code: 'custom_chat', name: '合作渠道', channel_type: 1, upload_supported: true }
    ] }
  ] })
  mocks.listChannelTypes.mockResolvedValueOnce({ code: 200, data: [{ type: 1, models: '' }, { type: 72, models: '' }] })
  const wrapper = await mountPanel()
  expect(wrapper.findAll('.category-option')).toHaveLength(1)
  expect(wrapper.get('button.category-option[aria-label="OpenAI"]').attributes('aria-pressed')).toBe('true')
  await wrapper.get('.type-card[aria-label="区域合作平台"]').trigger('click')
  expect(wrapper.find('.category-option[aria-label="OpenAI"]').exists()).toBe(false)
  const known = wrapper.get('button[aria-label="合作 Claude"]')
  expect(known.isVisible()).toBe(true)
  const custom = wrapper.get('button[aria-label="合作渠道"]')
  expect(custom.isVisible()).toBe(true)
  await custom.trigger('click')
  const vm = wrapper.vm as unknown as Panel
  vm.keyRaw = 'example-to-discard'
  await known.trigger('click')
  expect(vm.keyRaw).toBe('')
  vm.keyRaw = 'sample-key'
  await nextTick()
  await wrapper.get('.submit-row .el-button--primary').trigger('click')
  await flushPromises()
  expect(sent(0)).toMatchObject({ type: 72, key: 'sample-key' })
  wrapper.unmount()
})

it('offers a shared format under every assigned platform and clears credentials on platform changes', async() => {
  const shared = { code: 'openai_gpt', name: 'OpenAI', channel_type: 1, upload_supported: true }
  const separate = { ...shared, code: 'custom_gpt', name: '区域 GPT' }
  mocks.listUploadPlatforms.mockResolvedValueOnce({ code: 200, data: [
    { ...platform, categories: [shared] },
    { id: 11, code: 'regional', name: '区域合作平台', categories: [shared, separate] }
  ] })
  mocks.listChannelTypes.mockResolvedValueOnce({ code: 200, data: [{ type: 1, models: '' }] })
  const wrapper = await mountPanel()
  const vm = wrapper.vm as unknown as Panel
  expect(wrapper.findAll('.type-card')).toHaveLength(2)
  await chooseCategory(wrapper, 'OpenAI')
  expect(wrapper.get('.category-option[aria-label="OpenAI"]').attributes('aria-pressed')).toBe('true')
  vm.keyRaw = 'example-to-discard'
  await wrapper.get('.type-card[aria-label="区域合作平台"]').trigger('click')
  expect(vm.keyRaw).toBe('')
  expect(wrapper.findAll('.category-option')).toHaveLength(2)
  expect(wrapper.get('.category-option[aria-label="OpenAI"]').attributes('aria-pressed')).toBe('true')
  await chooseCategory(wrapper, '区域 GPT')
  expect(wrapper.get('.category-option[aria-label="区域 GPT"]').attributes('aria-pressed')).toBe('true')
  expect(mocks.startUploadTask).not.toHaveBeenCalled()
  wrapper.unmount()
})

it('clears credentials when the selected category no longer supports uploads', async() => {
  const { host, panel: wrapper, revisit } = await mountCachedPanel()
  await fillForm(wrapper)
  const vm = wrapper.vm as unknown as Panel
  mocks.listUploadPlatforms.mockResolvedValueOnce({ code: 200, data: [
    { ...platform, categories: [
      { code: 'anthropic_claude', name: 'Anthropic 官方', channel_type: 14, upload_supported: false },
      { code: 'openai_gpt', name: 'OpenAI', channel_type: 1, upload_supported: true }
    ] },
    { id: 10, code: 'empty', name: '空平台', categories: [] }
  ] })
  await revisit()
  await chooseCategory(wrapper, 'Anthropic 官方')
  expect(wrapper.find('.key-stub').exists()).toBe(false)
  expect(vm.ready).toBe(false)
  expect(vm.keyRaw).toBe('')
  expect(mocks.startUploadTask).not.toHaveBeenCalled()
  host.unmount()
})

it('lists official and enterprise formats on the Anthropic card and prevents collection for the unsupported format', async() => {
  mocks.listUploadPlatforms.mockResolvedValueOnce({ code: 200, data: [{
    id: 7, code: 'anthropic', name: 'Anthropic', categories: [
      { code: 'anthropic_claude', name: 'Anthropic 官方', channel_type: 14, upload_supported: true },
      { code: 'anthropic_enterprise', name: 'Anthropic 企业订阅号', upload_supported: false }
    ]
  }] })
  const wrapper = await mountPanel()
  expect(wrapper.get('.type-card[aria-label="Anthropic"]').attributes('aria-pressed')).toBe('true')
  expect(wrapper.findAll('.category-option').map(button => button.attributes('aria-label'))).toEqual([
    'Anthropic 官方', 'Anthropic 企业订阅号'
  ])
  await fillForm(wrapper)
  const vm = wrapper.vm as unknown as Panel
  vm.keyRaw = 'sk-ant-oat01-example'
  await nextTick()
  expect(vm.ready).toBe(false)
  expect(wrapper.get('.key-format-error').isVisible()).toBe(true)
  expect(wrapper.get('.submit-row .el-button--primary').attributes('disabled')).toBeDefined()
  await chooseCategory(wrapper, 'Anthropic 企业订阅号')
  expect(wrapper.get('.category-option[aria-label="Anthropic 企业订阅号"]').attributes('aria-pressed')).toBe('true')
  expect(wrapper.find('.key-stub').exists()).toBe(false)
  expect(wrapper.get('.key-preview').text()).toContain('sk-ant-oat')
  expect(wrapper.get('.submit-row .el-button--primary').attributes('disabled')).toBeDefined()
  expect(vm.keyRaw).toBe('')
  await vm.runSubmit()
  expect(mocks.startUploadTask).not.toHaveBeenCalled()
  await chooseCategory(wrapper, 'Anthropic 官方')
  expect(wrapper.find('.key-stub').exists()).toBe(true)
  wrapper.unmount()
})

it('starts the credentials pane with the batch and single upload tabs and defaults to batch', async() => {
  const wrapper = await mountPanel()
  const grid = wrapper.get('.upload-grid')
  const leftPane = grid.get('.upload-options')
  const rightPane = grid.get('.upload-credentials')
  const tabs = rightPane.getComponent<ComponentPublicInstance>('.upload-tabs')
  const keyInput = () => rightPane.getComponent<ComponentPublicInstance>('.key-stub')

  expect(rightPane.element.firstElementChild).toBe(tabs.element)
  expect(tabs.text()).toBe(i18n.global.t('nasub.upload.tabBatch') + i18n.global.t('nasub.upload.tabSingle'))
  expect(keyInput().props()).toMatchObject({ mode: 'batch' })
  const picker = leftPane.getComponent(CategoryPicker)
  const label = picker.get('.picker-label')
  expect(label.text()).toBe('平台')
  const categories = picker.get(`[role="group"][aria-labelledby="${label.attributes('id')}"]`)
  expect(categories.findAll('.type-card')).toHaveLength(1)
  expect(picker.findAll('.category-option')).toHaveLength(supported.length)
  expect(grid.find('.submit-row .el-button--primary').exists()).toBe(true)
  const batchName = leftPane.get('.label-item')
  const placeholder = batchName.get('input').attributes('placeholder')
  expect(placeholder).toBe(i18n.global.t('nasub.upload.labelPh'))
  expect(placeholder).toContain('客户A-20260701')
  expect(batchName.text()).toContain('标签 / 分组')
  expect(batchName.text()).toContain('（可选）')
  expect(batchName.find('.el-input__prefix svg').exists()).toBe(true)
  expect(batchName.find('.form-hint').exists()).toBe(false)

  const vm = wrapper.vm as unknown as Panel
  vm.keyRaw = 'sample-one\nsample-two'
  await switchMode(wrapper, 'single')
  expect(keyInput().props()).toMatchObject({ mode: 'single' })
  expect(vm.keyRaw).toBe('')
  wrapper.unmount()
})

it.each(['single', 'batch'] as const)('keeps model range, RPM and proxy settings in the %s upload drawer', async mode => {
  const wrapper = await mountPanel(UploadPanel, document.body)
  await chooseCategory(wrapper, 'Anthropic 官方')
  await switchMode(wrapper, mode)
  const options = wrapper.get('.upload-options')
  const toggle = options.get('button.advanced-toggle')
  expect(toggle.text()).not.toContain('模型映射')
  expect(options.get('.label-item').element.compareDocumentPosition(toggle.element) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
  expect(toggle.attributes('aria-expanded')).toBe('false')
  await toggle.trigger('click')
  await flushPromises()
  expect(toggle.attributes('aria-expanded')).toBe('true')
  const drawer = wrapper.getComponent({ name: 'ElDrawer' })
  expect(drawer.props()).toMatchObject({ modelValue: true, direction: 'rtl', appendToBody: true })
  const region = drawer.get('[role="dialog"] .advanced-fields')
  expect(region.isVisible()).toBe(true)
  expect(drawer.get('[role="dialog"]').attributes('id')).toBe(toggle.attributes('aria-controls'))

  expect(drawer.get('[role="dialog"]').text()).not.toContain('模型映射')
  expect(region.findComponent({ name: 'CodeJsonEditor' }).exists()).toBe(false)
  region.getComponent<ComponentPublicInstance>('.models-item .select-stub').vm.$emit('update:modelValue', ['claude-x'])
  await region.get('.rpm-block .el-switch').trigger('click')
  await region.get('.proxy-item textarea').setValue('socks5://proxy.example.com:1080')
  drawer.vm.$emit('update:modelValue', false)
  await nextTick()
  expect(toggle.attributes('aria-expanded')).toBe('false')
  await toggle.trigger('click')
  await flushPromises()
  expect(drawer.get<HTMLTextAreaElement>('.proxy-item textarea').element.value).toBe('socks5://proxy.example.com:1080')
  expect(drawer.getComponent<ComponentPublicInstance>('.models-item .select-stub').props()).toMatchObject({ modelValue: ['claude-x'] })
  drawer.vm.$emit('update:modelValue', false)
  await nextTick()

  const vm = wrapper.vm as unknown as Panel
  vm.keyRaw = 'sample-key'
  await nextTick()
  await wrapper.get('.submit-row .el-button--primary').trigger('click')
  await flushPromises()
  expect(sent(0)).toMatchObject({
    mode: mode === 'batch' ? 'multi_to_single' : 'single', models: 'claude-x',
    rpm_limit: 1000, rpm_ramp_minutes: 5, proxy: 'socks5://proxy.example.com:1080'
  })
  expect(sent(0)).not.toHaveProperty('extra.model_mapping')
  wrapper.unmount()
})

it.each([
  { mode: 'single', category: 'Anthropic 官方', type: 14, key: 'sample-key' },
  { mode: 'batch', category: 'OpenAI', type: 1, key: 'example-one\nexample-two' }
] as const)('submits the selected channel category in $mode mode with optional fields empty', async({ mode, category, type, key }) => {
  const w = await mountPanel()
  const vm = w.vm as unknown as Panel
  await switchMode(w, mode)
  await chooseCategory(w, category)
  vm.keyRaw = key
  await nextTick()
  expect(vm.ready).toBe(true)
  await w.get('.submit-row .el-button--primary').trigger('click')
  await flushPromises()
  expect(sent(0)).toMatchObject({ type, label: '', models: '', key, mode: mode === 'batch' ? 'multi_to_single' : 'single' })
  if (mode === 'batch') expect(sent(0)).toHaveProperty('multi_key_mode', 'random')
  expect(sent(0)).not.toHaveProperty('group_id')
  w.unmount()
})

it('clears credentials when switching to a category that is not receiving uploads', async() => {
  const idlePlatform = {
    id: 10, code: 'idle', name: '备用平台', categories: [
      { code: 'azure_claude', name: 'Azure Claude', upload_supported: false },
      { code: 'aws_bedrock', name: 'AWS Bedrock', upload_supported: true, channel_type: 33 }
    ]
  }
  mocks.listUploadPlatforms.mockResolvedValueOnce({ code: 200, data: [
    { ...platform, categories: platform.categories.filter(item => item.channel_type === 14) }, idlePlatform
  ] })
  mocks.listChannelTypes.mockResolvedValueOnce({ code: 200, data: [{ type: 14, models: 'claude-x' }] })
  const wrapper = await mountPanel()
  await fillForm(wrapper)
  await wrapper.get('.type-card[aria-label="备用平台"]').trigger('click')
  expect(wrapper.get('.category-option[aria-label="Azure Claude"]').isVisible()).toBe(true)
  const notReceiving = wrapper.get('.category-option[aria-label="AWS"]')
  await notReceiving.trigger('click')
  expect(notReceiving.attributes('aria-pressed')).toBe('true')
  expect(notReceiving.text()).toContain(i18n.global.t('nasub.upload.categoryNotReceiving'))
  expect(wrapper.find('.key-stub').exists()).toBe(false)
  expect(wrapper.get('.submit-row .el-button--primary').attributes('disabled')).toBeDefined()
  const vm = wrapper.vm as unknown as Panel
  expect(vm.keyRaw).toBe('')
  expect(vm.ready).toBe(false)
  expect(mocks.startUploadTask).not.toHaveBeenCalled()
  wrapper.unmount()
})

describe('UploadPanel 提交幂等键', () => {
  it('成功后换新键：下一批不顶着上一次的键提交', async() => {
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    await fillForm(w)
    expect(vm.requestId).toBe('')

    mocks.startUploadTask.mockImplementation(async payload => ({
      code: 200, data: { ...taskInfo(payload.request_id, payload.label), status: 'pending' }
    }))
    await vm.runSubmit()

    const firstKey = sent(0).request_id
    expect(firstKey).toMatch(/^\d{13}-.+/)
    expect(w.get('.upload-task .task-state').text()).toBe('等待处理')
    expect(vm.requestId).not.toBe(firstKey)

    // 表单保留、密钥就地清空；贴上下一批密钥再提交，带的是新键
    expect(vm.keyRaw).toBe('')
    vm.keyRaw = 'sk-ant-second'
    await nextTick()
    await vm.runSubmit()

    expect(sent(1).request_id).toMatch(/^\d{13}-.+/)
    expect(sent(1).request_id).not.toBe(firstKey)
    expect(w.findAll('.upload-tasks table tbody tr')).toHaveLength(2)
    expect(w.findAll('[role="dialog"]').filter(dialog => dialog.isVisible())).toHaveLength(0)
    w.unmount()
  })

  it('网络失败保留密钥及请求标识，重试成功后在同一处显示原批次', async() => {
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    await fillForm(w)

    mocks.startUploadTask.mockRejectedValueOnce(new Error('timeout'))
    await vm.runSubmit()
    await nextTick()

    const key = sent(0).request_id
    expect(key).toMatch(/^\d{13}-.+/)
    expect(vm.requestId).toBe(key)
    expect(vm.keyRaw).toBe('sk-ant-first')
    expect(w.get('.upload-tasks [role="alert"]').text()).toContain('timeout')
    expect(w.find('.upload-task').exists()).toBe(false)
    expect(vm.submitting).toBe(false)

    // 同一份请求重发：键不变；服务端判定是重复提交，回放原批次
    mocks.startUploadTask.mockImplementationOnce(async payload => okResponse(payload.request_id, 'batch-1', [11, 12], true))
    await vm.runSubmit()
    await nextTick()

    expect(sent(1).request_id).toBe(key)
    expect(vm.keyRaw).toBe('')
    expect(vm.requestId).not.toBe(key)
    expect(w.findAll('.upload-task')).toHaveLength(1)
    expect(w.get('.upload-task th[scope="row"]').text()).toBe('batch-1')
    expect(w.get('.upload-task .task-state').text()).toBe('上传成功')
    expect(w.find('.upload-tasks [role="alert"]').exists()).toBe(false)
    w.unmount()
  })

  it('后台确认第一批时保留用户已输入的下一批密钥', async() => {
    const wrapper = await mountPanel()
    const vm = wrapper.vm as unknown as Panel
    await fillForm(wrapper)
    let acknowledge!: () => void
    mocks.startUploadTask.mockImplementationOnce(payload => new Promise(resolve => {
      acknowledge = () => resolve({ code: 200, data: { ...taskInfo(payload.request_id, payload.label), status: 'pending' }})
    }))
    const submitting = vm.runSubmit()
    await vm.runSubmit()
    expect(mocks.startUploadTask).toHaveBeenCalledTimes(1)
    vm.keyRaw = 'sk-ant-next-draft'
    await nextTick()
    acknowledge()
    await submitting
    await nextTick()
    expect(wrapper.get('.task-state').text()).toBe('等待处理')
    expect(vm.keyRaw).toBe('sk-ant-next-draft')
    await vm.runSubmit()
    expect(sent(1).request_id).not.toBe(sent(0).request_id)
    expect(sent(1).key).toBe('sk-ant-next-draft')
    wrapper.unmount()
  })

  it('上传任务按顺序显示批次、格式、数量、提交时间和状态', async() => {
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    await fillForm(w)

    await vm.runSubmit()
    await nextTick()
    const panel = w.get('.form-card + .upload-tasks')
    const row = panel.get('table tbody tr')
    const cells = row.findAll('td')
    expect(panel.findAll('thead th').map(header => header.text())).toEqual([
      '批次名称', '密钥格式', '密钥数量', '提交时间', '状态'
    ])
    expect(row.get('th[scope="row"]').text()).toBe('batch')
    expect(cells).toHaveLength(4)
    expect(cells[0].text()).toBe('Anthropic 官方')
    expect(cells[1].text()).toBe('1')
    expect(cells[2].get('time').attributes('datetime')).toMatch(/^\d{4}-\d{2}-\d{2}T/)
    expect(cells[3].text()).toBe('上传成功')
    w.unmount()
  })

  it('starts each cached visit empty and ignores outstanding status checks from the previous visit', async() => {
    const { host, panel, revisit } = await mountCachedPanel()
    const vm = panel.vm as unknown as Panel
    const pending = { ...taskInfo('first', 'first'), status: 'pending' }
    mocks.startUploadTask.mockResolvedValueOnce({ code: 200, data: pending })
    let resolveStatus!: () => void
    mocks.getUploadTask.mockImplementationOnce(() => new Promise(resolve => {
      resolveStatus = () => resolve({ code: 200, data: { ...pending, status: 'succeeded' }})
    }))
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    try {
      await fillForm(panel)
      await vm.runSubmit()
      expect(panel.get('.task-state').text()).toBe('等待处理')
      await vi.advanceTimersByTimeAsync(1500)
      expect(mocks.getUploadTask).toHaveBeenCalledWith('first')
      await revisit()
      expect(panel.find('.upload-tasks').exists()).toBe(false)
      await fillForm(panel)
      await vm.runSubmit()
      resolveStatus()
      await flushPromises()
      expect(panel.findAll('.task-name').map(el => el.text())).toEqual(['batch'])
      expect(mocks.listUploadTasks).not.toHaveBeenCalled()
      await revisit()
      expect(panel.find('.upload-tasks').exists()).toBe(false)
    } finally {
      host.unmount()
      vi.useRealTimers()
    }
  })

  it('retries failed status checks by task ID without fetching previous uploads', async() => {
    const panel = await mountPanel()
    const pending = { ...taskInfo('current', 'batch'), status: 'pending' }
    mocks.startUploadTask.mockResolvedValueOnce({ code: 200, data: pending })
    mocks.getUploadTask.mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce(okResponse('current', 'batch', [1]))
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    try {
      await fillForm(panel)
      await (panel.vm as unknown as Panel).runSubmit()
      await vi.advanceTimersByTimeAsync(1500)
      expect(panel.find('.task-notice').exists()).toBe(true)
      await vi.advanceTimersByTimeAsync(5000)
      expect(mocks.getUploadTask.mock.calls).toEqual([['current'], ['current']])
      expect(mocks.listUploadTasks).not.toHaveBeenCalled()
      expect(panel.find('.task-notice').exists()).toBe(false)
      expect(panel.get('.task-state').text()).toBe('上传成功')
    } finally {
      panel.unmount()
      vi.useRealTimers()
    }
  })

  it.each(['success', 'error'])('ignores a late submission %s after leaving and returning', async outcome => {
    const { host, panel, revisit } = await mountCachedPanel()
    const vm = panel.vm as unknown as Panel
    let finish!: () => void
    mocks.startUploadTask.mockImplementationOnce(payload => new Promise((resolve, reject) => {
      finish = () => outcome === 'success' ? resolve(okResponse(payload.request_id, payload.label, [1])) : reject(new Error('timeout'))
    }))
    await fillForm(panel)
    const submitting = vm.runSubmit()
    await revisit()
    finish()
    await submitting
    await nextTick()
    expect(panel.find('.upload-tasks').exists()).toBe(false)
    host.unmount()
  })

  const partial = { ids: [11], matches: [{ ok: true }, { ok: false, msg: '前置校验失败' }] }
  it.each([
    ['前置校验失败', { status: 'failed', precheck_failed: true, error_code: 503, retryable: true, error: '模型校验超时' }],
    ['上传失败', { status: 'failed', error_code: 503, error: '无法重试' }],
    ['上传成功', { status: 'succeeded', precheck_failed: true }],
    ['部分成功', { status: 'succeeded', precheck_failed: true, result: partial }],
    ['部分成功', { status: 'succeeded', precheck_failed: false, result: partial }]
  ] as const)('本次提交只显示任务状态 %s，不展示错误详情或重试操作', async(expected, outcome) => {
    mocks.startUploadTask.mockImplementationOnce(async payload => ({
      code: 200, data: { ...taskInfo(payload.request_id, payload.label), ...outcome }
    }))
    const wrapper = await mountPanel()
    const vm = wrapper.vm as unknown as Panel
    await fillForm(wrapper)
    await vm.runSubmit()
    const row = wrapper.get('.upload-task')
    expect(row.get('td:last-child').text()).toBe(expected)
    expect(row.find('button').exists()).toBe(false)
    expect(row.text()).not.toMatch(/模型校验超时|无法重试/)
    expect(wrapper.find('.upload-tasks [role="alert"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('多渠道批次部分成功时仅展示任务信息', async() => {
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    await chooseCategory(w, 'AWS')
    vm.keyRaw = 'EXAMPLE|example'
    const template = { template_id: 1, pool_id: 9, template_name: 'Bedrock', models: 'example' }
    mocks.startUploadTask.mockImplementationOnce(async payload => ({
      code: 200,
      data: {
        ...taskInfo(payload.request_id, 'batch'), category_code: 'aws_bedrock', status: 'succeeded',
        channel_names: ['AWS 主渠道', 'AWS 备用渠道'],
        result: {
          label: 'batch', ids: [11],
          matches: [
            { ...template, ok: true, aws_bucket: 'us', aws_region: 'us-west-2', channel_id: 11 },
            { ...template, ok: false, aws_bucket: 'eu', msg: '没有可用区域' }
          ]
        }
      }
    }))
    await vm.runSubmit()
    await nextTick()
    const row = w.get('tr.upload-task')
    expect(row.text()).not.toMatch(/AWS 主渠道|AWS 备用渠道/)
    expect(row.find('details').exists()).toBe(false)
    expect(row.get('td:last-child').text()).toBe('部分成功')
    expect(row.text()).not.toContain('查看明细')
    expect(row.text()).not.toContain('没有可用区域')
    w.unmount()
  })
})

describe('Vertex AI Claude local file intake', () => {
  const account = JSON.stringify({ type: 'service_account', project_id: 'fixture-project', private_key: 'fixture-only', client_email: 'test@example.invalid' })
  function jsonFile(contents = account, read = vi.fn(async() => contents)) {
    const file = new File([contents], 'fixture.json', { type: 'application/json' })
    Object.defineProperty(file, 'text', { value: read })
    return file
  }
  async function chooseFiles(w: VueWrapper, files: File[]) {
    const input = w.get('input[type="file"]')
    Object.defineProperty(input.element, 'files', { configurable: true, value: files })
    await input.trigger('change')
    await flushPromises()
  }
  async function mountVertexUpload() {
    const w = await mountPanel(UploadPanel, undefined, { ChannelKeyInput: false })
    await chooseCategory(w, 'Vertex AI Claude')
    return w
  }

  it('rejects a file over 64 KiB and excess files before reading, and accepts the size boundary', async() => {
    const w = await mountVertexUpload()
    try {
      const vm = w.vm as unknown as Panel
      const reader = vi.fn(async() => account)
      await chooseFiles(w, [jsonFile(account.padEnd(64 * 1024 + 1), reader)])
      expect(w.get('.key-input [role=alert]').text()).toContain('64 KB')
      expect(reader).not.toHaveBeenCalled()
      expect(vm.ready).toBe(false)
      const file = jsonFile(account, reader)
      await chooseFiles(w, Array<File>(201).fill(file))
      expect(w.get('.key-input [role=alert]').text()).toContain('200')
      expect(reader).not.toHaveBeenCalled()
      await switchMode(w, 'single')
      await chooseFiles(w, [file, file])
      expect(w.find('.key-input [role=alert]').exists()).toBe(true)
      expect(reader).not.toHaveBeenCalled()
      await chooseFiles(w, [jsonFile(account.padEnd(64 * 1024))])
      expect(vm.ready).toBe(true)
      expect(vm.keyRaw).toBe(account)
      expect(w.find('.key-input [role=alert]').exists()).toBe(false)
      expect(mocks.startUploadTask).not.toHaveBeenCalled()
    } finally {
      w.unmount()
    }
  })

  it('clears invalid selections and permits a fresh file after a local read error', async() => {
    const w = await mountVertexUpload()
    try {
      const vm = w.vm as unknown as Panel
      await chooseFiles(w, [jsonFile()])
      expect(vm.ready).toBe(true)
      await chooseFiles(w, [jsonFile(), jsonFile('{"type":"service_account"}')])
      expect(vm.keyRaw).toBe('')
      expect(vm.ready).toBe(false)
      expect(w.find('.key-input [role=alert]').exists()).toBe(true)
      const unreadable = jsonFile(account, vi.fn(async() => { throw new Error('local fixture') }))
      await chooseFiles(w, [unreadable])
      expect(vm.ready).toBe(false)
      await vm.runSubmit()
      expect(mocks.startUploadTask).not.toHaveBeenCalled()
      await chooseFiles(w, [jsonFile()])
      expect(vm.ready).toBe(true)
      await vm.runSubmit()
      expect(sent(0)).toMatchObject({ type: 10041, key: account })
    } finally {
      w.unmount()
    }
  })

  it('ignores a late read after reset and keeps the new draft submittable', async() => {
    const w = await mountVertexUpload()
    try {
      const vm = w.vm as unknown as Panel
      await chooseFiles(w, [jsonFile()])
      let finish!: (text: string) => void
      const pending = new Promise<string>(resolve => { finish = resolve })
      await chooseFiles(w, [jsonFile(account, vi.fn(() => pending))])
      expect(vm.ready).toBe(false)
      await vm.runSubmit()
      expect(mocks.startUploadTask).not.toHaveBeenCalled()
      await w.get('.submit-row button').trigger('click')
      expect(vm.keyRaw).toBe('')
      const nextAccount = account.replace('fixture-project', 'replacement-project')
      await chooseFiles(w, [jsonFile(nextAccount)])
      finish(account)
      await flushPromises()
      expect(vm.ready).toBe(true)
      expect(vm.keyRaw).toBe(nextAccount)
      await vm.runSubmit()
      expect(sent(0)).toMatchObject({ type: 10041, key: nextAccount })
    } finally {
      w.unmount()
    }
  })
})

/** Azure 的三段式密钥占位（资源段|密钥|API版本）：类型注册表按 Tab 下发——
 *  单个上传用单行示例，批量（聚合）用一行一把的多行示例；其余类型不带
 *  占位，回落 ChannelKeyInput 的通用文案。 */
describe('UploadPanel 密钥占位随类型（Azure 三段式）', () => {
  it('Azure：单个 Tab 单行示例，批量 Tab 多行示例；其他类型回落通用占位', async() => {
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    await chooseCategory(w, 'Azure GPT')
    const ph = () => w.get('.key-stub').attributes('data-ph')
    expect(ph()).toMatch(/^resource-a\|key1\|2025-04-01-preview\nresource-a\|key2\|2025-04-01-preview\s/)
    // 实时校验（keyValidator='azure'）：不合规密钥就地报错并给出统计行
    vm.keyRaw = 'abc'
    await nextTick()
    expect(w.get('.key-format-error').text()).toContain('第 1 行')
    expect(w.get('.key-stats').text()).toContain('格式错误 1 条')
    // 合格密钥：错误消失，统计进「可上传」
    vm.keyRaw = 'citoai-xxx|abcd|2025-04-01-preview'
    await nextTick()
    expect(w.find('.key-format-error').exists()).toBe(false)
    expect(w.get('.key-stats').text()).toContain('可上传 1 条')
    await switchMode(w, 'single')
    expect(ph()).toBe('citoai-xxx|ApiKey|2025-04-01-preview')
    await chooseCategory(w, 'Vertex AI')
    expect(ph()).toContain('project_id')
    expect(vm.keyRaw).toBe('')
    w.unmount()
  })

  it.each([
    ['OpenAI', 'sk-...', 'sk-proj-fixture', 'sk-ant-wrong'],
    ['Anthropic 官方', 'sk-ant-...', 'sk-ant-fixture', 'sk-or-v1-wrong'],
    ['OpenRouter', 'sk-or-v1-...', 'sk-or-v1-fixture', 'sk-proj-wrong'],
    ['Gemini', 'AIza...', 'AIza-fixture', 'ABSKwrong']
  ])('checks the token format for %s', async(name, placeholder, valid, wrong) => {
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    await chooseCategory(w, name)
    await switchMode(w, 'single')
    expect(w.get('.key-stub').attributes('data-ph')).toBe(placeholder)
    vm.keyRaw = wrong
    await nextTick()
    expect(w.get('.key-format-error').text()).toContain('第 1 行')
    expect(vm.ready).toBe(false)
    vm.keyRaw = valid
    await nextTick()
    expect(w.get('.key-stats').text()).toContain('可上传 1 条')
    expect(w.find('.key-format-error').exists()).toBe(false)
    expect(vm.ready).toBe(true)
    vm.keyRaw += '\nopaque-token'
    await nextTick()
    expect(w.get('.key-format-error').text()).toContain('单个上传只接收一把')
    w.unmount()
  })

  it('uses Bedrock examples, validation and submission for the selected AWS format', async() => {
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    await chooseCategory(w, 'AWS')
    expect(w.get('.key-stub').attributes('data-ph')).toContain('ABSKxxx3|us-east-1')
    expect(w.get('.key-stub').attributes('data-ph')).toContain('自动检测可用区域和模型')
    await switchMode(w, 'single')
    expect(w.get('.key-stub').attributes('data-ph')).toBe('AKIAxxx1|secret1')
    expect(w.text()).toContain('IAM')
    expect(w.text()).toContain('只上传验证通过的模型')
    expect(w.text()).not.toContain('凭据类型')
    expect(w.find('.key-mode-pills').exists()).toBe(false)
    vm.keyRaw = 'sk-ant-fixture,https://claude.example.invalid'
    await nextTick()
    expect(w.get('.key-format-error').text()).toContain('Bedrock')
    expect(vm.ready).toBe(false)
    vm.keyRaw = 'AKIAfixture|secret-fixture|us-east-1'
    await nextTick()
    expect(vm.ready).toBe(false)
    vm.keyRaw = 'AKIAfixture|secret-fixture'
    await nextTick()
    expect(w.get('.key-stats').text()).toContain('可上传 1 条')
    expect(w.find('.key-format-error').exists()).toBe(false)
    expect(vm.ready).toBe(true)
    await vm.runSubmit()
    expect(sent(0)).toMatchObject({ type: 33, key_mode: 'bedrock', key: 'AKIAfixture|secret-fixture' })
    w.unmount()
  })

  it('submits Bedrock API keys with optional region suffixes and retains automatic AK/SK uploads', async() => {
    // A cached directory from an older server may still advertise regions.
    mocks.listChannelTypes.mockResolvedValueOnce({ data: [{ type: 33, aws_regions: ['us-east-1'] }] })
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    await chooseCategory(w, 'AWS')
    expect(w.find('.aws-region-select').exists()).toBe(false)
    vm.keyRaw = 'AKIAfirst|fixture\nAKIAsecond|fixture'
    await vm.runSubmit()
    expect(sent(0)).toMatchObject({ mode: 'batch', key: 'AKIAfirst|fixture\nAKIAsecond|fixture' })
    expect(sent(0)).not.toHaveProperty('multi_key_mode')
    vm.keyRaw = 'ABSK-first|us-west-2\nAKIAfixture|fixture'
    await nextTick()
    expect(vm.ready).toBe(false)
    expect(w.get('.key-format-error').text()).toContain('分批提交')
    vm.keyRaw = 'ABSK-first|us-west-2\nABSK-second|us-east-1'
    await nextTick()
    expect(vm.ready).toBe(false)
    vm.keyRaw = 'ABSK-first|us-west-2\nABSK-second|us-west-2'
    await vm.runSubmit()
    expect(sent(1)).toMatchObject({ mode: 'batch', key_mode: 'bedrock', key: 'ABSK-first|us-west-2\nABSK-second|us-west-2' })
    expect(sent(1)).not.toHaveProperty('multi_key_mode')
    await switchMode(w, 'single')
    vm.keyRaw = 'ABSK'
    await nextTick()
    expect(vm.ready).toBe(false)
    expect(w.get('.key-format-error').text()).toContain('完整的 ABSK 密钥')
    await vm.runSubmit()
    expect(mocks.startUploadTask).toHaveBeenCalledTimes(2)
    vm.keyRaw = 'ABSK-fixture'
    await vm.runSubmit()
    expect(sent(2)).toMatchObject({ mode: 'single', key_mode: 'bedrock', key: 'ABSK-fixture' })
    vm.keyRaw = 'ABSK-fixture|us-west-2'
    await vm.runSubmit()
    expect(sent(3)).toMatchObject({ mode: 'single', key_mode: 'bedrock', key: 'ABSK-fixture|us-west-2' })
    vm.keyRaw = 'AKIAthird|fixture'
    await vm.runSubmit()
    expect(sent(4)).toMatchObject({ mode: 'single', key: 'AKIAthird|fixture' })
    w.unmount()
  })

  it.each(['single', 'batch', 'multi_to_single'])('retains the original %s mode for a Bedrock refill', async mode => {
    route.query = { retry: '25', type: '33', mode }
    const w = await mountPanel()
    const vm = w.vm as unknown as Panel
    vm.keyRaw = mode === 'single' ? 'example|fixture' : 'example|fixture\nsecond|fixture'
    await vm.runSubmit()
    expect(sent(0)).toMatchObject({ mode, retry_of_supply: 25, type: 33 })
    if (mode === 'multi_to_single') expect(sent(0)).toHaveProperty('multi_key_mode', 'random')
    w.unmount()
  })

  describe.each([
    { name: 'Vertex AI', code: 'google_vt_gemini', type: 41 },
    { name: 'Vertex AI Claude', code: 'google_vt_claude', type: 10041 }
  ])('$name', ({ name, code, type }) => {
    it.each(['single', 'batch'] as const)('submits both credential formats in %s mode', async mode => {
      const w = await mountPanel()
      const vm = w.vm as unknown as Panel
      await chooseCategory(w, name)
      await switchMode(w, mode)
      const format = w.getComponent({ name: 'ElSegmented' })
      expect(format.props('modelValue')).toBe('json')
      expect(format.props('options')).toEqual([
        { label: '服务账号 JSON', value: 'json' },
        { label: 'API Key', value: 'api_key' }
      ])
      const isClaude = code === 'google_vt_claude'
      const regions = JSON.stringify({ default: 'us-central1', 'fixture-model': 'europe-west2' })
      const regionExtra = isClaude ? {} : { other: regions }
      if (isClaude) {
        expect(w.findComponent(ProviderFields).exists()).toBe(false)
      } else {
        const fields = w.getComponent(ProviderFields)
        expect(JSON.parse(String(fields.props('model').other)).default).toBe('global')
        fields.vm.$emit('set', 'other', regions)
      }

      const apiKeys = mode === 'single' ? 'AIza-fixture-1' : 'AIza-fixture-1\nAIza-fixture-2'
      vm.keyRaw = apiKeys
      await nextTick()
      expect(w.get('.key-format-error').text()).toContain('project_id')
      await vm.runSubmit()
      expect(mocks.startUploadTask).not.toHaveBeenCalled()

      const account = { type: 'service_account', project_id: 'fixture-1', private_key: 'fixture-private-key', client_email: 'fixture@example.invalid' }
      const accounts = mode === 'single' ? [account] : [account, { ...account, project_id: 'fixture-2' }]
      const prettyJson = JSON.stringify(mode === 'single' ? account : accounts, null, 2)
      vm.keyRaw = prettyJson
      format.vm.$emit('update:modelValue', 'api_key')
      await nextTick()
      expect(vm.keyRaw).toBe('')
      expect(vm.ready).toBe(false)
      vm.keyRaw = JSON.stringify(account)
      await vm.runSubmit()
      expect(mocks.startUploadTask).not.toHaveBeenCalled()
      expect(w.get('.key-format-error').text()).toContain('第 1 行')
      const apiSettings: Record<string, string> = { vertex_key_type: 'api_key' }
      if (isClaude) {
        const fields = w.getComponent(ProviderFields)
        expect(fields.props('fields').map(field => field.key)).toEqual(['vertexProjectId'])
        if (mode === 'single') {
          fields.vm.$emit('set', 'vertexProjectId', 'fixture-project')
          apiSettings.vertex_project_id = 'fixture-project'
        }
      }
      vm.keyRaw = apiKeys
      await vm.runSubmit()
      const upload = { type, category_code: code, mode: mode === 'single' ? 'single' : 'multi_to_single' }
      expect(sent(0)).toMatchObject({ ...upload, key: apiKeys })
      expect(sent(0).extra).toEqual({ ...regionExtra, settings: JSON.stringify(apiSettings) })

      vm.keyRaw = 'AIza-fixture-unsent'
      format.vm.$emit('update:modelValue', 'json')
      await nextTick()
      expect(vm.keyRaw).toBe('')
      expect(vm.ready).toBe(false)
      vm.keyRaw = prettyJson
      await vm.runSubmit()
      expect(sent(1)).toMatchObject({
        ...upload, key: accounts.map(item => JSON.stringify(item)).join('\n')
      })
      expect(sent(1).extra).toEqual({ ...regionExtra, settings: '{"vertex_key_type":"json"}' })
      w.unmount()
    })
  })

  it('previews Vertex AI Claude JSON and disables credential entry while its intake is paused', async() => {
    mocks.listChannelTypes.mockResolvedValueOnce({ code: 200, data: [{ type: 41, models: 'gemini' }] })
    const w = await mountPanel()
    await chooseCategory(w, 'Vertex AI Claude')
    const preview = w.get('.upload-credentials .key-preview')
    const tabs = w.getComponent<ComponentPublicInstance>('.upload-tabs')
    expect(tabs.props()).toMatchObject({ modelValue: 'batch' })
    expect(preview.text()).toContain('project_id')
    expect(w.find('.vertex-key-format').exists()).toBe(false)
    expect(w.find('provider-fields-stub').exists()).toBe(false)
    await switchMode(w, 'single')
    expect(preview.text()).toContain('project_id')
    expect(w.find('.key-stub').exists()).toBe(false)
    expect(w.get('.submit-row .el-button--primary').attributes('disabled')).toBeDefined()
    await (w.vm as unknown as Panel).runSubmit()
    expect(mocks.startUploadTask).not.toHaveBeenCalled()
    w.unmount()
  })

  it.each([
    { name: 'Azure Claude', type: 10003, code: 'azure_claude', key: 'resource|example', invalid: 'sk-ant-example' },
    { name: 'Vercel Claude', type: 10014, code: 'vercel_claude', key: 'vck_example', invalid: 'sk-ant-example' },
    { name: 'Vertex AI Claude', type: 10041, code: 'google_vt_claude',
      key: JSON.stringify({ type: 'service_account', project_id: 'example', private_key: 'fixture', client_email: 'test@example.invalid' }),
      invalid: 'AIza_invalid' }
  ])('submits single and multi-key uploads for $name using its own category and type', async({ name, type, code, key, invalid }) => {
    const wrapper = await mountPanel()
    const vm = wrapper.vm as unknown as Panel
    await chooseCategory(wrapper, name)
    expect(wrapper.find('.vertex-key-format').exists()).toBe(type === 10041)
    vm.keyRaw = invalid
    await nextTick()
    expect(vm.ready).toBe(false)
    for (const mode of ['batch', 'single'] as const) {
      await switchMode(wrapper, mode)
      const input = mode === 'batch' ? key + '\n' + key.replace('example', 'example2') : key
      vm.keyRaw = input
      await nextTick()
      expect(vm.ready).toBe(true)
      await vm.runSubmit()
      const payload = sent(mode === 'batch' ? 0 : 1)
      expect(payload).toMatchObject({ type, category_code: code, key: input, mode: mode === 'batch' ? 'multi_to_single' : 'single' })
      if (type === 10041) {
        expect(payload.extra).toEqual({ settings: '{"vertex_key_type":"json"}' })
      }
    }
    wrapper.unmount()
  })
})
