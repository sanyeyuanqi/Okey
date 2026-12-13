import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import SupplyGroupChannels from '@/components/nasub/SupplyGroupChannels.vue'

const { listChannels } = vi.hoisted(() => ({ listChannels: vi.fn() }))
vi.mock('@/api/nasub', () => ({ listChannels }))

const period = ['2026-12-01', '2026-12-11'] as const
const response = (id: number) => ({
  data: {
    count: 13,
    list: [{
      id, newapi_channel_id: 9999, name: 'Channel A', type: 1, key: 'raw-value',
      category_code: 'google_vt_claude', category_name: 'Vertex AI Claude', platform_name: 'Google', group: 'vip',
      used_dollar: 18, period_used_dollar: 0.1499, edit_setting: { rpm_limit: 60 }
    }]
  }
})

function mountTable(supplyId: number) {
  return mount(SupplyGroupChannels, {
    props: { supplyId, period },
    global: { plugins: [ElementPlus], stubs: { ChannelStatusCell: true }}
  })
}

describe('SupplyGroupChannels', () => {
  beforeEach(() => listChannels.mockReset())

  it('uses the scoped local IDs and selected dates and ignores an obsolete response', async() => {
    let finish!: (data: ReturnType<typeof response>) => void
    listChannels.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    listChannels.mockResolvedValueOnce(response(210))
    const wrapper = mountTable(14)
    await wrapper.setProps({ supplyId: 22 })
    await flushPromises()
    expect(listChannels).toHaveBeenLastCalledWith({
      supply_id: 22, pageIndex: 1, pageSize: 10, start_date: period[0], end_date: period[1]
    })
    finish(response(100))
    await flushPromises()
    const cells = wrapper.get('tbody tr').findAll('td').map(td => td.text())
    expect(cells).toEqual(['210', 'Channel A', 'Vertex AI Claude', 'Google', '••••', '—', '', '$0.1499', '60'])
    expect(wrapper.html()).not.toContain('raw-value')
    wrapper.unmount()
  })

  it('paginates within one batch and starts at page one when the period changes', async() => {
    listChannels.mockResolvedValue(response(123))
    const wrapper = mountTable(14)
    await flushPromises()
    await wrapper.get('.btn-next').trigger('click')
    await flushPromises()
    expect(listChannels).toHaveBeenLastCalledWith(expect.objectContaining({ supply_id: 14, pageIndex: 2 }))
    await wrapper.setProps({ categoryCode: 'google_vt_claude' })
    await flushPromises()
    expect(listChannels).toHaveBeenLastCalledWith(expect.objectContaining({ supply_id: 14, category_code: 'google_vt_claude', pageIndex: 1 }))
    await wrapper.get('.btn-next').trigger('click')
    await flushPromises()
    await wrapper.setProps({ refreshKey: 1 })
    expect(listChannels).toHaveBeenLastCalledWith(expect.objectContaining({ supply_id: 14, pageIndex: 2 }))
    await wrapper.setProps({ period: null })
    await flushPromises()
    expect(listChannels).toHaveBeenLastCalledWith(expect.objectContaining({ supply_id: 14, start_date: undefined, pageIndex: 1 }))
    expect(wrapper.text()).toContain('$18.0000')
    wrapper.unmount()
  })

  it('does not issue an unscoped request and can retry a failed scoped request', async() => {
    const wrapper = mountTable(0)
    expect(listChannels).not.toHaveBeenCalled()
    listChannels.mockRejectedValueOnce(new Error('unavailable')).mockResolvedValueOnce(response(141))
    await wrapper.setProps({ supplyId: 33 })
    await flushPromises()
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(wrapper.get('tbody td').text()).toBe('141')
    wrapper.unmount()
  })
})
