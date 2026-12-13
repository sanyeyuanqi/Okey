import { createRequire } from 'node:module'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { i18n, setLocale } from '@/lang'
import QuoteEditor from '@/views/nasub/model-quotes/QuoteEditor.vue'
import type { ModelQuote } from '@/api/nasub/model-quotes'

const ElementPlus = createRequire(import.meta.url)('element-plus').default as typeof import('element-plus').default
const api = vi.hoisted(() => ({ create: vi.fn(), confirm: vi.fn().mockResolvedValue('confirm') }))
vi.mock('@/api/nasub/model-quotes', () => ({ createModelQuote: api.create }))
vi.mock('element-plus', async importOriginal => ({ ...await importOriginal<typeof import('element-plus')>(), ElMessageBox: { confirm: api.confirm }}))
vi.mock('@/utils/message', () => ({ msgSuccess: vi.fn() }))
const wrappers: ReturnType<typeof mount>[] = []
const legacy: ModelQuote = { id: 1, groupId: 1, model: 'model-A', channelType: 1, rate: 0.85, effectiveFrom: '2026-01-01', effectiveTo: null, note: '', updatedAt: '' }

async function open(rows?: ModelQuote[]) {
  await setLocale('zh-CN')
  const wrapper = mount(QuoteEditor, {
    props: { groups: [{ id: 1, name: 'Group A', supplierCount: 2 }, { id: 2, name: 'Group B', supplierCount: 1 }], options: [{ channelType: 1, models: ['*', 'model-A', 'model-B'] }] },
    global: { plugins: [ElementPlus], stubs: {
      teleport: true,
      ElSelect: { name: 'ElSelect', props: ['modelValue'], emits: ['update:modelValue', 'change'], template: '<div><slot /></div>' },
      ElOption: true, ElDatePicker: true,
      ElInputNumber: { name: 'ElInputNumber', props: ['modelValue', 'disabled'], emits: ['update:modelValue'], template: '<input type="number" :disabled="disabled" :value="modelValue" @input="$emit(\'update:modelValue\', Number($event.target.value))">' }
    }}
  })
  wrappers.push(wrapper)
  wrapper.vm.open(1, rows)
  await flushPromises()
  return wrapper
}
afterEach(() => { wrappers.splice(0).forEach(w => w.unmount()); api.create.mockReset(); api.confirm.mockClear() })

describe('supplier group quote editor', () => {
  it('saves selected groups and inverted model selections in one request', async() => {
    const w = await open()
    const [groups, family] = w.findAllComponents({ name: 'ElSelect' })
    groups.vm.$emit('update:modelValue', [1, 2])
    family.vm.$emit('update:modelValue', 1)
    family.vm.$emit('change', 1)
    await flushPromises()
    await w.get('.model-picker button').trigger('click')
    await w.get('input[type=number]').setValue('0.85')
    const save = w.get('.el-dialog__footer .el-button--primary')
    await Promise.all([save.trigger('click'), save.trigger('click')])
    await flushPromises()
    expect(api.create).toHaveBeenCalledTimes(1)
    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({ groupIds: [1, 2], models: ['model-A', 'model-B'], rate: 0.85, priceUnit: 'discount', priceMode: 'flat', tiers: [] }))
  })
  it('loads old multipliers and submits only the flat price after leaving tiered mode', async() => {
    const w = await open([legacy])
    expect((w.get('input[type=number]').element as HTMLInputElement).value).toBe('0.85')
    const switchTo = (name: string) => w.findAll('.el-segmented__item').find(item => item.text() === name)!.get('input').setValue(true)
    await switchTo(i18n.global.t('modelQuotes.editor.tiered'))
    expect(w.find('.tier-editor').exists()).toBe(true)
    await switchTo(i18n.global.t('modelQuotes.editor.cny'))
    expect(w.find('.tier-editor').exists()).toBe(true)
    await switchTo(i18n.global.t('modelQuotes.editor.flat'))
    expect(w.find('.tier-editor').exists()).toBe(false)
    await w.get('input[type=number]').setValue('12.5')
    await w.get('.el-dialog__footer .el-button--primary').trigger('click')
    await flushPromises()
    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({ models: ['model-A'], priceUnit: 'cny_per_usd', priceMode: 'flat', rate: 12.5, tiers: [] }))
  })
  it('validates reused tier prices against the selected unit and preserves their precision', async() => {
    const tiers = [{ fromAmount: 0, rate: 12.5 }, { fromAmount: 1000, rate: 9 }]
    const w = await open([{ ...legacy, priceUnit: 'cny_per_usd', priceMode: 'tiered', tiers }])
    const save = w.get('.el-dialog__footer .el-button--primary')
    const switchUnit = (key: string) => w.findAll('.el-segmented__item').find(item => item.text() === i18n.global.t(key))!.get('input').setValue(true)
    await switchUnit('modelQuotes.editor.discount')
    await save.trigger('click')
    await flushPromises()
    expect(api.confirm).not.toHaveBeenCalled()
    await switchUnit('modelQuotes.editor.cny')
    const price = w.findAll('.tier-line input').at(-1)!
    for (const invalid of ['0', '1000', '1.12345']) {
      await price.setValue(invalid)
      await save.trigger('click')
      await flushPromises()
      expect(api.confirm).not.toHaveBeenCalled()
    }
    await price.setValue('999.9999')
    await save.trigger('click')
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1))
    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({
      priceUnit: 'cny_per_usd', priceMode: 'tiered', rate: 12.5,
      tiers: [{ fromAmount: 0, rate: 12.5 }, { fromAmount: 1000, rate: 999.9999 }]
    }))
  })
  it('reuses a legacy default quote without requiring specific models', async() => {
    const w = await open([{ ...legacy, model: '*' }])
    const picker = w.get('.model-picker').getComponent({ name: 'ElSelect' })
    const save = w.get('.el-dialog__footer .el-button--primary')
    expect(picker.props('modelValue')).toEqual(['*'])
    await save.trigger('click')
    await flushPromises()
    expect(api.confirm.mock.calls[0][0]).toContain(i18n.global.t('modelQuotes.fallbackModel'))
    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({ models: ['*'], rate: legacy.rate }))
  })
  it('requires ascending per-key tiers and preserves the draft when saving fails', async() => {
    const tiers = [{ fromAmount: 0, rate: 0.7 }, { fromAmount: 100, rate: 0.8 }]
    const w = await open([{ ...legacy, priceUnit: 'discount', priceMode: 'tiered', tiers }])
    const inputs = w.findAll('.tier-line input')
    const save = w.get('.el-dialog__footer .el-button--primary')
    await inputs[2].setValue('0')
    await save.trigger('click')
    await flushPromises()
    expect(api.create).not.toHaveBeenCalled()
    await inputs[2].setValue('100')
    api.create.mockRejectedValueOnce(new Error('Save failed'))
    await save.trigger('click')
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(1))
    await vi.waitFor(() => expect(save.classes()).not.toContain('is-loading'))
    expect(w.get('.el-dialog').isVisible()).toBe(true)
    expect(w.emitted('saved')).toBeUndefined()
    await w.get('form').trigger('submit')
    await vi.waitFor(() => expect(api.create).toHaveBeenCalledTimes(2))
    await flushPromises()
    expect(w.emitted('saved')).toHaveLength(1)
    expect(api.create).toHaveBeenLastCalledWith(expect.objectContaining({ priceMode: 'tiered', tiers, rate: 0.7 }))
  })
})
