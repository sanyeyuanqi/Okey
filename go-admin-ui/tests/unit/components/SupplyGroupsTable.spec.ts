import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest'
import type { SupplyRow } from '@/api/nasub'
import SupplyGroupsTable from '@/components/nasub/SupplyGroupsTable.vue'
import { i18n } from '@/lang'

const batch: SupplyRow = {
  id: 71, label: 'batch-71', type: 1, models: '', names: [], mode: 'multi_to_single',
  status: 1, key_count: 4, current_key_count: 2, channels: 3, used: 29, settlement: 0, pending: 29,
  created_time: 1796090460, status_counts: { 1: 1, 2: 1, 3: 1 },
  latest_upload: { submitted: 4, added: 3, skipped: 1, failed: 0 },
  period_used_dollar: 1.125
}
const period: [string, string] = ['2026-12-01', '2026-12-11']

beforeAll(() => {
  vi.stubGlobal('ResizeObserver', class {
    observe() {}
    unobserve() {}
    disconnect() {}
  })
})
afterAll(() => vi.unstubAllGlobals())

async function mountGroups() {
  const wrapper = mount(SupplyGroupsTable, {
    props: {
      rows: [batch, { ...batch, id: 72, label: 'batch-72', latest_upload: undefined, period_used_dollar: undefined }],
      loading: false, period, refreshKey: 6
    },
    global: { plugins: [ElementPlus], stubs: { SupplyGroupChannels: true }}
  })
  await flushPromises()
  return wrapper
}

describe('SupplyGroupsTable', () => {
  it('displays reported results, both disabled states, and the selected period cost', async() => {
    const wrapper = await mountGroups()
    const [first, second] = wrapper.findAll('.supply-group-row')
    expect(first.get('td:has(.batch-label)').text()).toBe(batch.label)
    expect(first.get('.key-count').text()).toBe('2')
    expect(first.get('.upload-receipt').text()).toContain(i18n.global.t('nasub.grouped.skipped', { n: 1 }))
    expect(first.text()).toContain(i18n.global.t('nasub.grouped.disabledCount', { n: 2 }))
    expect(first.get('.amount').text()).toBe('$1.1250')
    expect(second.find('.upload-receipt').exists()).toBe(false)
    expect(second.get('.amount').text()).toBe('—')
    await wrapper.setProps({ period: null })
    expect(first.get('.amount').text()).toBe('$29.0000')
    wrapper.unmount()
  })

  it('opens details only for the expanded batch and sends that batch to the list', async() => {
    const wrapper = await mountGroups()
    const row = wrapper.findAll('.supply-group-row')[1]
    const toggle = row.get('button[aria-expanded]')
    expect(toggle.attributes('aria-label')).toBeTruthy()
    expect(toggle.find('.expand-mark').exists()).toBe(true)
    expect(wrapper.findComponent({ name: 'SupplyGroupChannels' }).exists()).toBe(false)
    await toggle.trigger('click')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.getComponent({ name: 'SupplyGroupChannels' }).props()).toMatchObject({
      supplyId: 72, period, refreshKey: 6
    })
    await toggle.trigger('click')
    expect(wrapper.findComponent({ name: 'SupplyGroupChannels' }).exists()).toBe(false)
    await row.get('button.el-button').trigger('click')
    expect(wrapper.emitted('manage')).toEqual([[expect.objectContaining({ id: 72, label: 'batch-72' })]])
    wrapper.unmount()
  })
})
