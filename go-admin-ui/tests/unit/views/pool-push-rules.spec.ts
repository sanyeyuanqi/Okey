import { createRequire } from 'node:module'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { setLocale } from '@/lang'
import type { PoolView } from '@/api/nasub'
import PoolPushRules from '@/views/nasub/pools/PoolPushRules.vue'

const ElementPlus = createRequire(import.meta.url)('element-plus').default as typeof import('element-plus').default
const api = vi.hoisted(() => ({ read: vi.fn(), history: vi.fn(), groups: vi.fn(), write: vi.fn(), confirm: vi.fn() }))
vi.mock('@/api/nasub', () => ({ getPool: api.read, getPoolUpstreamGroups: api.groups, updatePool: api.write, getPoolRuleHistory: api.history }))
vi.mock('element-plus', async importOriginal => ({
  ...await importOriginal<typeof import('element-plus')>(),
  ElMessage: { success: vi.fn(), warning: vi.fn() },
  ElMessageBox: { confirm: api.confirm }
}))

const site: PoolView = {
  id: 7, name: 'Rules', base_url: '', dialect: 'newapi', accept_new: true, intake_configured: true,
  intake_revision: 4, accepted_categories: ['aws'], category_rules: {}, push_priority: null, push_weight: null,
  category_options: [{ code: 'aws', name: 'AWS' }], intake_updated_by: '', intake_updated_at: null,
  quota_per_unit: 1, version: 1, pat_set: false
}
const wrappers: ReturnType<typeof mount>[] = []

async function open(pool: PoolView = site, editable = true) {
  await setLocale('zh-CN')
  const wrapper = mount(PoolPushRules, {
    props: { pool, editable },
    global: { plugins: [ElementPlus], stubs: {
      ElDrawer: { template: '<div><slot name="header" title-id="test-title" /><slot /><slot name="footer" /></div>' },
      ElTabs: { template: '<div><slot /></div>' },
      ElTabPane: { template: '<div><slot /></div>' },
      ElSelect: {
        name: 'ElSelect', props: { modelValue: Array, multiple: Boolean, allowCreate: Boolean, loading: Boolean, disabled: Boolean },
        emits: ['visible-change', 'update:modelValue'], template: '<div><slot /></div>'
      },
      ElOption: { name: 'ElOption', props: ['value', 'label'], template: '<span>{{ label }}</span>' },
      ElDropdown: true, teleport: true
    }}
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  api.groups.mockResolvedValue({ data: [] })
  api.read.mockResolvedValue({ data: site })
  api.write.mockResolvedValue({})
})
afterEach(() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  vi.resetAllMocks()
})

it('reloads the saved revision after a failed readback without submitting again', async() => {
  const wrapper = await open()
  api.write.mockResolvedValue({})
  api.read.mockRejectedValueOnce(new Error('network')).mockResolvedValueOnce({ data: {
    ...site, intake_revision: 5, category_rules: { aws: { upstream_groups: ['beta'], discount: 1 }}
  }})
  const picker = wrapper.getComponent({ name: 'ElSelect' })
  picker.vm.$emit('update:modelValue', ['beta'])
  await flushPromises()
  const save = wrapper.get('.footer-actions .el-button--primary')
  await save.trigger('click')
  await flushPromises()
  expect(save.attributes('disabled')).toBeDefined()
  expect(picker.props('disabled')).toBe(true)
  await wrapper.findAll('.footer-actions button').find(button => button.text() === '重新加载')!.trigger('click')
  await flushPromises()
  expect(api.read).toHaveBeenCalledTimes(2)
  expect(api.write).toHaveBeenCalledTimes(1)
  expect(api.confirm).not.toHaveBeenCalled()
  expect(save.attributes('disabled')).toBeDefined()
  expect(picker.props('disabled')).toBe(false)
})

it('keeps a conflicted edit until the administrator confirms reloading', async() => {
  const wrapper = await open()
  api.write.mockRejectedValue(new Error('conflict'))
  api.confirm.mockRejectedValueOnce('cancel').mockResolvedValueOnce('confirm')
  api.read.mockResolvedValue({ data: { ...site, intake_revision: 5 }})
  const picker = wrapper.getComponent({ name: 'ElSelect' })
  picker.vm.$emit('update:modelValue', ['pending'])
  await flushPromises()
  const save = wrapper.get('.footer-actions .el-button--primary')
  await save.trigger('click')
  await flushPromises()
  const reload = wrapper.findAll('.footer-actions button').find(button => button.text() === '重新加载')!
  await reload.trigger('click')
  await flushPromises()
  expect(picker.props('modelValue')).toEqual(['pending'])
  expect(api.read).not.toHaveBeenCalled()
  await reload.trigger('click')
  await flushPromises()
  expect(picker.props('modelValue')).toEqual([])
  expect(api.write).toHaveBeenCalledTimes(1)
  expect(api.read).toHaveBeenCalledOnce()
})

it('loads the catalog once and saves deduplicated selections alongside complete legacy group names', async() => {
  let finish!: (response: { data: string[] }) => void
  api.groups.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
  const wrapper = await open({
    ...site, accepted_categories: null, category_options: [...site.category_options, { code: 'azure', name: 'Azure' }],
    category_rules: { aws: { upstream_group: 'old,manual', discount: 0.75 }}
  })
  const [aws, azure] = wrapper.findAllComponents({ name: 'ElSelect' }).filter(picker => picker.classes().includes('group-picker'))
  expect(aws.props('modelValue')).toEqual(['old,manual'])
  expect(api.groups).not.toHaveBeenCalled()
  aws.vm.$emit('visible-change', true)
  azure.vm.$emit('visible-change', true)
  await flushPromises()
  expect(aws.props('loading')).toBe(true)
  expect(api.groups.mock.calls).toEqual([[site.id]])
  finish({ data: ['basic', 'Premium'] })
  await flushPromises()
  expect(azure.props('loading')).toBe(false)
  expect(aws.findAllComponents({ name: 'ElOption' }).map(option => option.props('value'))).toEqual(['basic', 'Premium', 'old,manual'])
  azure.vm.$emit('update:modelValue', ['Premium', ' personal ', 'personal'])
  await flushPromises()
  expect(azure.props('modelValue')).toEqual(['Premium', 'personal'])
  await wrapper.get('.footer-actions .el-button--primary').trigger('click')
  await flushPromises()
  expect(api.groups).toHaveBeenCalledTimes(1)
  expect(api.write).toHaveBeenCalledWith(7, { intake_revision: 4, category_rules: {
    aws: { upstream_groups: ['old,manual'], discount: 0.75, rejectDuplicateKey: false },
    azure: { upstream_groups: ['Premium', 'personal'], discount: 1, rejectDuplicateKey: false }
  }})
})

it('keeps catalog state scoped to the site and allows manual groups after a failed lookup', async() => {
  api.groups.mockResolvedValueOnce({ data: ['site-seven'] })
    .mockRejectedValueOnce(new Error('unavailable')).mockResolvedValueOnce({ data: ['site-eight'] })
  const first = await open()
  first.getComponent({ name: 'ElSelect' }).vm.$emit('visible-change', true)
  await flushPromises()
  first.unmount()
  wrappers.pop()

  const second = await open({ ...site, id: 8 })
  const picker = second.getComponent({ name: 'ElSelect' })
  picker.vm.$emit('visible-change', true)
  await flushPromises()
  expect(second.get('.group-status').text()).toContain('可手动填写')
  expect(picker.props('allowCreate')).toBe(true)
  picker.vm.$emit('update:modelValue', ['manual'])
  await second.get('.group-status button').trigger('click')
  await flushPromises()
  expect(api.groups.mock.calls).toEqual([[7], [8], [8]])
  expect(second.find('.group-status').exists()).toBe(false)
  expect(picker.props('modelValue')).toEqual(['manual'])
  expect(picker.findAllComponents({ name: 'ElOption' }).map(option => option.props('value'))).toEqual(['site-eight', 'manual'])
})

it('ignores reorder-only changes and explicitly clears a previously saved multigroup rule', async() => {
  const wrapper = await open({ ...site, category_rules: { aws: { upstream_group: 'first', upstream_groups: ['first', 'second'], discount: 1 }}})
  const picker = wrapper.getComponent({ name: 'ElSelect' })
  const save = wrapper.get('.footer-actions .el-button--primary')
  picker.vm.$emit('update:modelValue', ['second', 'first'])
  await flushPromises()
  expect(save.attributes('disabled')).toBeDefined()
  picker.vm.$emit('update:modelValue', [])
  await flushPromises()
  await save.trigger('click')
  await flushPromises()
  expect(api.write).toHaveBeenCalledWith(site.id, { intake_revision: 4, category_rules: { aws: { upstream_groups: [], discount: 1, rejectDuplicateKey: false }}})
})

it('tracks only changed duplicate policies and explicitly clears an existing rejection', async() => {
  const rule = { upstream_groups: [], discount: 1, rejectDuplicateKey: true }
  const pool = { ...site, category_rules: { aws: rule, hidden: rule }}
  const wrapper = await open(pool)
  const toggle = wrapper.getComponent({ name: 'ElSwitch' })
  const save = wrapper.get('.footer-actions .el-button--primary')
  expect(wrapper.get('.duplicate-policy').text()).toBe('拒绝')
  expect(save.attributes('disabled')).toBeDefined()
  toggle.vm.$emit('update:modelValue', false)
  await flushPromises()
  expect(wrapper.get('.duplicate-policy').text()).toBe('接收')
  expect(save.attributes('disabled')).toBeUndefined()
  await wrapper.findAll('.footer-actions button').find(button => button.text() === '撤销改动')!.trigger('click')
  expect(wrapper.get('.duplicate-policy').text()).toBe('拒绝')
  expect(save.attributes('disabled')).toBeDefined()

  toggle.vm.$emit('update:modelValue', false)
  await flushPromises()
  await save.trigger('click')
  await flushPromises()
  expect(api.write).toHaveBeenCalledWith(site.id, {
    intake_revision: 4, category_rules: { aws: { ...rule, rejectDuplicateKey: false }, hidden: rule }
  })
  expect(save.attributes('disabled')).toBeDefined()
  expect(wrapper.get('.duplicate-policy').text()).toBe('接收')
})

it('edits exclusions independently and clears obsolete IDs explicitly without losing other categories', async() => {
  const previous = { upstream_groups: ['basic'], discount: 0.8, rejectDuplicateKey: true, excluded_models: ['retired', 'first'] }
  const hidden = { upstream_groups: [], discount: 1, rejectDuplicateKey: false, excluded_models: ['hidden-id'] }
  const wrapper = await open({
    ...site, category_options: [{ code: 'aws', name: 'AWS', models: ['first', 'second'] }],
    category_rules: { aws: previous, hidden }
  })
  const picker = wrapper.findAllComponents({ name: 'ElSelect' }).find(el => el.classes().includes('model-picker'))!
  expect(picker.props('modelValue')).toEqual(['retired', 'first'])
  expect(picker.findAllComponents({ name: 'ElOption' }).map(o => o.props('value'))).toEqual(['first', 'second', 'retired'])
  const save = wrapper.get('.footer-actions .el-button--primary')
  picker.vm.$emit('update:modelValue', ['first', 'retired'])
  await flushPromises()
  expect(save.attributes('disabled')).toBeDefined()
  picker.vm.$emit('update:modelValue', ['second'])
  await flushPromises()
  expect(save.attributes('disabled')).toBeUndefined()
  await wrapper.findAll('.footer-actions button').find(button => button.text() === '撤销改动')!.trigger('click')
  expect(picker.props('modelValue')).toEqual(['retired', 'first'])
  picker.vm.$emit('update:modelValue', [])
  await flushPromises()
  await save.trigger('click')
  await flushPromises()
  expect(api.write).toHaveBeenCalledWith(site.id, {
    intake_revision: 4, category_rules: { aws: { ...previous, excluded_models: [] }, hidden }
  })
})

it('saves exclusions when no other override exists', async() => {
  const wrapper = await open({ ...site, category_options: [{ code: 'aws', name: 'AWS', models: ['first', 'second'] }] })
  const picker = wrapper.findAllComponents({ name: 'ElSelect' }).find(el => el.classes().includes('model-picker'))!
  picker.vm.$emit('update:modelValue', ['first'])
  await flushPromises()
  await wrapper.get('.footer-actions .el-button--primary').trigger('click')
  await flushPromises()
  expect(api.write).toHaveBeenCalledWith(site.id, {
    intake_revision: 4, category_rules: { aws: { upstream_groups: [], discount: 1, rejectDuplicateKey: false, excluded_models: ['first'] }}
  })
})

it('summarizes read-only selections after the second tag and keeps hidden names available', async() => {
  const rule = {
    discount: 1, upstream_groups: ['one', 'two', 'three'],
    excluded_models: ['model-a', 'model-b', 'model-c', 'model-d', 'model-e']
  }
  const wrapper = await open({ ...site, category_rules: { aws: rule }}, false)
  const groups = wrapper.findAll('.group-tags:not(.model-tags) .el-tag')
  const models = wrapper.findAll('.model-tags .el-tag')
  expect(groups.map(tag => tag.text())).toEqual(['one', 'two', '+1'])
  expect(models.map(tag => tag.text())).toEqual(['model-a', 'model-b', '+3'])
  expect(groups[2].attributes('title')).toBe('three')
  expect(models[2].attributes('title')).toBe('model-c\nmodel-d\nmodel-e')
})

it('shows each group and excluded model in read-only rules, preserving commas in group names', async() => {
  const groups = { upstream_groups: ['primary', 'east,west'], upstream_group: 'primary', discount: 1, rejectDuplicateKey: true }
  const updated = { ...site, category_rules: { aws: { ...groups, excluded_models: ['model-one', 'model-two'] }}}
  const wrapper = await open(updated, false)
  expect(wrapper.findAll('.group-tags:not(.model-tags) .el-tag').map(tag => tag.text())).toEqual(['primary', 'east,west'])
  expect(wrapper.findAll('.model-tags .el-tag').map(tag => tag.text())).toEqual(['model-one', 'model-two'])
  expect(wrapper.findComponent({ name: 'ElSelect' }).exists()).toBe(false)
  expect(wrapper.get('.duplicate-policy').text()).toBe('拒绝')
  expect(wrapper.findComponent({ name: 'ElSwitch' }).exists()).toBe(false)
  expect(api.groups).not.toHaveBeenCalled()
})

