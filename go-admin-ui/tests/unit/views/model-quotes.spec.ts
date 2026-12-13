import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { createRequire } from 'node:module'
import { createRouter, createMemoryHistory } from 'vue-router'
import ModelQuotes from '@/views/nasub/model-quotes/index.vue'
import { i18n, setLocale } from '@/lang'

// The Node entry keeps async-validator's actual default export in Vitest.
const ElementPlus = createRequire(import.meta.url)('element-plus').default as typeof import('element-plus').default
const api = vi.hoisted(() => ({ groups: vi.fn(), options: vi.fn(), quotes: vi.fn(), history: vi.fn(), create: vi.fn(), end: vi.fn(), confirm: vi.fn() }))
vi.mock('@/api/nasub/supplier-groups', () => ({ listSupplierGroups: api.groups }))
vi.mock('@/api/nasub/model-quotes', () => ({ listModelQuoteOptions: api.options, listModelQuotes: api.quotes, listModelQuoteHistory: api.history, createModelQuote: api.create, updateModelQuoteEndDate: api.end }))
vi.mock('element-plus', async importOriginal => ({ ...await importOriginal<typeof import('element-plus')>(), ElMessageBox: { confirm: api.confirm }}))
vi.mock('@/utils/message', () => ({ msgSuccess: vi.fn() }))
const wrappers: ReturnType<typeof mount>[] = []
const t = (key: string) => i18n.global.t(key)
const date = (offset = 0) => new Date(Date.now() + offset * 86400000).toISOString().slice(0, 10)
const quote = (id: number, model: string, start = date(), rate = 0.8) => ({ id, groupId: 2, channelType: 1, model, rate, effectiveFrom: start, effectiveTo: null, note: '', updatedAt: new Date().toISOString() })
const TableStub = defineComponent({
  name: 'ModelQuotesTableStub', props: { table: { type: Object, required: true }},
  template: '<div class="table-stub"><div v-if="table.rows[0]" class="row-actions"><slot name="actions" :row="table.rows[0]" /></div></div>'
})
async function renderPage() {
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/nasub/model-quotes', component: ModelQuotes },
    { path: '/nasub/users', component: { template: '<div />' }}
  ] })
  await router.push('/nasub/model-quotes?groupId=2')
  const layout = { template: '<router-view v-slot="{ Component }"><keep-alive><component :is="Component" /></keep-alive></router-view>' }
  const wrapper = mount(layout, { global: {
    plugins: [router, ElementPlus], directives: { permisaction: {}},
    stubs: {
      teleport: true, ProTable: TableStub,
      ElSelect: { props: ['modelValue'], emits: ['update:modelValue'], template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', /^\\d+$/.test($event.target.value) ? Number($event.target.value) : $event.target.value)"><option value="" /><slot /></select>' },
      ElOption: { props: ['label', 'value'], template: '<option :value="value">{{ label }}</option>' },
      ElInputNumber: { props: ['modelValue'], emits: ['update:modelValue'], template: '<input class="rate-stub" type="number" :value="modelValue" @input="$emit(\'update:modelValue\', Number($event.target.value))">' },
      ElDatePicker: { props: ['modelValue'], emits: ['update:modelValue'], template: '<input class="date-stub" type="date" :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value || null)">' }
    }
  }})
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}
beforeEach(async() => {
  await setLocale('zh-CN')
  api.groups.mockReset().mockResolvedValue({ code: 200, data: [{ id: 1, name: 'Other', supplierCount: 1 }, { id: 2, name: 'Chosen group', supplierCount: 3 }] })
  api.options.mockReset().mockResolvedValue({ code: 200, data: [{ channelType: 1, models: ['gpt-4o'] }] })
  api.quotes.mockReset().mockResolvedValue({ code: 200, data: [quote(1, 'gpt-4o'), quote(7, 'gpt-4o', date(), 0.75), quote(2, '*'), quote(9, 'gpt-4o', date(2), 0.7)] })
  api.history.mockReset().mockResolvedValue({ code: 200, data: [{ ...quote(1, 'gpt-4o'), quoteId: 1, action: 'created', oldEndDate: null, actor: 'admin', createdAt: new Date().toISOString() }] })
  api.create.mockReset().mockResolvedValue({ code: 200, data: 10 })
  api.end.mockReset().mockResolvedValue({ code: 200, data: null })
  api.confirm.mockReset().mockResolvedValue('confirm')
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('model quote cards', () => {
  it('shows effective and upcoming winners and loads change history for the linked group', async() => {
    const wrapper = await renderPage()
    expect(api.groups).toHaveBeenCalledWith(true)
    expect(api.quotes).toHaveBeenCalledWith(2)
    const [current, upcoming] = wrapper.findAll('.quote-section')
    expect(current.text()).toContain('0.75×')
    expect(current.findAll('.quote-entry')).toHaveLength(1)
    expect(current.get('.series-header').text()).toContain(t('modelQuotes.defaultDiscount'))
    expect(current.get('.series-header').text()).toContain('0.80×')
    expect(current.get('.quote-entry').text()).toContain('gpt-4o')
    expect(current.get('.quote-entry').text()).not.toContain(t('modelQuotes.defaultDiscount'))
    expect(upcoming.text()).toContain('0.70×')
    await wrapper.findAll('button').find(button => button.text() === t('modelQuotes.changeHistory'))!.trigger('click')
    await flushPromises()
    expect(api.history).toHaveBeenCalledWith(2)
    expect(wrapper.getComponent(TableStub).props('table').rows[0].actor).toBe('admin')
  })

  it('keeps upcoming defaults in the header and filters defaults independently of specific models', async() => {
    api.quotes.mockResolvedValue({ data: [
      { ...quote(10, '*'), batchId: 'mixed' },
      { ...quote(11, 'alpha'), batchId: 'mixed' },
      quote(15, '*', date(2), 0.75), quote(16, '*', date(3), 0.65)
    ] })
    const wrapper = await renderPage()
    const [current, upcoming] = wrapper.findAll('.quote-section')
    const familyCode = current.get('.series-header code').text()
    const search = wrapper.get('.quotes-model-search input')
    const defaultLabel = t('modelQuotes.defaultDiscount')
    expect(upcoming.findAll('.series-card')).toHaveLength(1)
    expect(upcoming.find('.quote-entry').exists()).toBe(false)
    expect(upcoming.get('.series-header').text()).toContain('0.75×')
    expect(upcoming.get('.series-header').text()).toContain('0.65×')

    for (const term of [defaultLabel, t('modelQuotes.fallbackModel')]) {
      await search.setValue(term)
      expect(current.get('.series-header').text()).toContain(defaultLabel)
      expect(current.find('.quote-entry').exists()).toBe(false)
    }
    await search.setValue('alpha')
    expect(current.get('.series-header').text()).not.toContain(defaultLabel)
    expect(current.get('.quote-entry').text()).toContain('alpha')
    await search.setValue(familyCode)
    expect(current.get('.series-header').text()).toContain(defaultLabel)
    expect(current.get('.quote-entry').text()).toContain('alpha')
  })

  it.each([
    { selector: '.series-header', models: ['*'], ids: [21] },
    { selector: '.quote-entry', models: ['alpha', 'beta'], ids: [20, 22] }
  ])('applies price and end-date changes only to the models shown in $selector of a mixed batch', async({ selector, models, ids }) => {
    api.quotes.mockResolvedValue({ data: [
      { ...quote(20, 'alpha'), batchId: 'mixed' },
      { ...quote(21, '*'), batchId: 'mixed' },
      { ...quote(22, 'beta'), batchId: 'mixed' }
    ] })
    const wrapper = await renderPage()
    await wrapper.get(selector).findAll('button').find(button => button.text() === t('modelQuotes.adjust'))!.trigger('click')
    await flushPromises()
    const editor = wrapper.get('.quote-editor')
    await editor.get('.rate-stub').setValue(0.9)
    await editor.findAll('button').find(button => button.text() === t('common.save'))!.trigger('click')
    await flushPromises()
    expect(api.create).toHaveBeenCalledWith(expect.objectContaining({ groupIds: [2], models, rate: 0.9 }))

    await wrapper.get(selector).findAll('button').find(button => button.text() === t('modelQuotes.endAction'))!.trigger('click')
    await flushPromises()
    const endDialog = wrapper.findAll('.el-dialog').find(dialog => dialog.find('.end-models').exists())!
    await endDialog.get('.date-stub').setValue(date(5))
    await endDialog.findAll('button').find(button => button.text() === t('modelQuotes.saveEnd'))!.trigger('click')
    await flushPromises()
    expect(api.end).toHaveBeenCalledWith(ids[0], date(5), ids)
  })

  it('reopens current quotes for a linked group after leaving the cached page', async() => {
    const wrapper = await renderPage()
    const router = wrapper.vm.$router
    await wrapper.get('.quotes-groups input').setValue('Other')
    await wrapper.get('.quotes-model-search input').setValue('hidden')
    api.quotes.mockClear()
    await router.push('/nasub/users?groupId=1')
    await flushPromises()
    expect(api.quotes).not.toHaveBeenCalled()
    await router.push('/nasub/model-quotes?groupId=2')
    await flushPromises()
    expect(wrapper.get('.quote-group[aria-current="true"]').text()).toContain('Chosen group')
    expect((wrapper.get('.quotes-model-search input').element as HTMLInputElement).value).toBe('')
    expect(api.quotes).toHaveBeenCalledWith(2)
  })

  it('follows manual selections and subsequent supplier group deep links', async() => {
    const wrapper = await renderPage()
    await wrapper.findAll('.quote-group')[0].trigger('click')
    await flushPromises()
    expect(wrapper.vm.$route.query.groupId).toBe('1')
    await wrapper.vm.$router.push('/nasub/model-quotes?groupId=2')
    await flushPromises()
    expect(wrapper.get('.quotes-content').attributes('aria-label')).toBe('Chosen group')
  })

  it('groups models in the same batch, preserves other prices and edits the whole visible quote', async() => {
    api.quotes.mockResolvedValue({ data: [
      { ...quote(20, 'alpha'), batchId: 'batch', priceUnit: 'cny_per_usd', rate: 4 },
      { ...quote(21, 'beta'), batchId: 'batch', priceUnit: 'cny_per_usd', rate: 4 },
      { ...quote(22, 'gamma'), batchId: 'other', priceUnit: 'cny_per_usd', rate: 4 },
      { ...quote(23, 'tiered'), priceMode: 'tiered', tiers: [{ fromAmount: 0, rate: 0.8 }, { fromAmount: 100, rate: 0.7 }] },
      { ...quote(24, 'tiered-yuan'), priceMode: 'tiered', priceUnit: 'cny_per_usd', tiers: [{ fromAmount: 0, rate: 3.5 }, { fromAmount: 1000, rate: 3 }] }
    ] })
    const wrapper = await renderPage()
    const entries = wrapper.findAll('.quote-entry')
    expect(entries).toHaveLength(4)
    expect(entries[0].text()).toContain('4.00 元/刀')
    expect(entries[0].text()).toContain('alpha')
    expect(entries[0].text()).toContain('beta')
    expect(entries[2].text()).toContain('0.70×')
    expect(entries[3].text()).toContain('3.50 元/刀')
    expect(entries[3].text()).toContain('3.00 元/刀')
    await entries[0].findAll('button').find(button => button.text() === t('modelQuotes.endAction'))!.trigger('click')
    await flushPromises()
    const dialog = wrapper.get('.el-dialog')
    await dialog.get('.date-stub').setValue(date(5))
    await dialog.findAll('button').find(button => button.text() === t('modelQuotes.saveEnd'))!.trigger('click')
    await flushPromises()
    expect(api.end).toHaveBeenCalledWith(20, date(5), [20, 21])
    expect(api.create).not.toHaveBeenCalled()
  })
})
