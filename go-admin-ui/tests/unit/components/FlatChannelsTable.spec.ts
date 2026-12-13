import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElMessage } from 'element-plus'
import FlatChannelsTable from '@/components/nasub/FlatChannelsTable.vue'
import { setChannelStatus, type ChannelItem } from '@/api/nasub'

vi.mock('@/api/nasub', () => ({ setChannelStatus: vi.fn() }))
vi.mock('element-plus', async importOriginal => ({
  ...(await importOriginal<typeof import('element-plus')>()),
  ElMessage: vi.fn()
}))

function channel(id: number, status = 1): ChannelItem {
  return {
    id, status, name: `channel-${id}`, type: 1, newapi_channel_id: id + 1000,
    owner: { username: 'supplier' }, period_used_dollar: 0.125, used_dollar: 15.50,
    group: 'default', label: 'shared-batch-name', supply_id: id, priority: 0,
    masked_key: '••••ABCD', synced_models: 'gpt-4o', created_time: 1700000000
  } as ChannelItem
}

function render(canOperate = true) {
  return mount(FlatChannelsTable, {
    props: { rows: [channel(1), channel(2), channel(3, 2)], loading: false, canOperate },
    slots: { filters: '<span>Filters</span>' },
    global: {
      plugins: [ElementPlus],
      stubs: { ChannelStatusCell: true, ChannelTestDialog: true }
    }
  })
}

beforeEach(() => { vi.clearAllMocks(); localStorage.clear() })

describe('FlatChannelsTable', () => {
  it('displays channel and batch names as plain text alongside local IDs, masked keys and period spending', () => {
    const page = render(false)
    const row = page.get('tbody tr')
    expect(row.get('.local-id').text()).toBe('1')
    expect(row.get('code').text()).toBe('••••ABCD')
    expect(row.get('.spent').text()).toBe('$0.1250')
    expect(row.text()).not.toContain('$15.50')
    expect(row.get('.channel-name').text()).toBe('channel-1')
    expect(row.get('.batch').text()).toBe('shared-batch-name')
    expect(row.find('button, a, [role="button"]').exists()).toBe(false)
    expect(page.text()).toContain('Filters')
    expect(page.find('input[type=checkbox]').exists()).toBe(false)
    expect(page.find('.actions-col').exists()).toBe(false)
    page.unmount()
  })

  it('shows the available regions and models independently in the deployment column', async() => {
    const page = render()
    await page.setProps({ rows: [
      { ...channel(1), deployment_regions: ['us-east-1', 'eu-west-1'] },
      { ...channel(2), deployment_regions: ['global'], synced_models: '' },
      channel(3),
      { ...channel(4), synced_models: '', models: '' }
    ] })
    const cells = page.findAll('td.deployment')
    expect(cells[0].get('.regions').text()).toBe('us-east-1, eu-west-1')
    expect(cells[0].get('.model-chip').text()).toBe('gpt-4o')
    expect(cells[1].text()).toBe('global')
    expect(cells[2].text()).toBe('gpt-4o')
    expect(cells[3].text()).toBe('—')
    page.unmount()
  })

  it('shows only recorded Bedrock verification groups and expands the models in each group', async() => {
    const page = render(false)
    const verified = { eu: ['a', 'b', 'c'], us: ['a', 'd'], global: ['b', 'c'] }
    await page.setProps({ rows: [
      { ...channel(1), type: 33, model_scope: 'all', aws_verified_models_by_bucket: verified },
      { ...channel(2), type: 33, model_scope: 'all', deployment_regions: ['us-east-1'] },
      { ...channel(3), aws_verified_models_by_bucket: verified },
      { ...channel(4), type: 33, aws_verified_models_by_bucket: { eu: ['model'] }}
    ] })
    const [bedrock, historical, other, partial] = page.findAll('td.deployment')
    const buttons = bedrock!.findAll('button')
    expect(buttons.map(button => button.text())).toEqual(['us(2)', 'eu(3)', 'global(2)'])
    expect(bedrock!.text()).not.toContain('ALL')
    expect(bedrock!.find('li').exists()).toBe(false)
    await buttons[1]!.trigger('click')
    expect(buttons[1]!.attributes('aria-expanded')).toBe('true')
    expect(bedrock!.findAll('li').map(item => item.text())).toEqual(verified.eu)
    await buttons[0]!.trigger('click')
    expect(bedrock!.findAll('li').map(item => item.text())).toEqual(verified.us)
    expect(buttons[1]!.attributes('aria-expanded')).toBe('false')
    expect(historical!.get('.model-all').text()).toBe('ALL')
    expect(historical!.find('button').exists()).toBe(false)
    expect(other!.get('.model-chip').text()).toBe('gpt-4o')
    expect(other!.find('button').exists()).toBe(false)
    expect(partial!.findAll('button').map(button => button.text())).toEqual(['eu(1)'])
    page.unmount()
  })

  it('shows ALL or the selected model names independently of the models synced to an endpoint', async() => {
    const page = render()
    await page.setProps({ rows: [
      { ...channel(1), model_scope: 'all', deployment_regions: ['global'] },
      {
        ...channel(2), model_scope: 'selected', selected_models: [' chosen-a', 'chosen-b', 'chosen-a', 'chosen-c'],
        supply_config: { models: 'batch-model', model_mapping: '', rpm_limit: 0, rpm_ramp_minutes: 0 }
      }
    ] })
    const [all, selected] = page.findAll('td.deployment')
    expect(all.get('.model-all').text()).toBe('ALL')
    expect(all.get('.regions').text()).toBe('global')
    expect(all.find('.model-chip').exists()).toBe(false)
    expect(selected.findAll('.model-chip').map(chip => chip.text())).toEqual(['chosen-a', 'chosen-b'])
    const more = selected.get('button')
    expect(more.text()).toBe('+1')
    await more.trigger('click')
    expect(more.attributes('aria-expanded')).toBe('true')
    expect(selected.findAll('.model-chip').map(chip => chip.text())).toEqual(['chosen-a', 'chosen-b', 'chosen-c'])
    await more.trigger('click')
    expect(selected.findAll('.model-chip')).toHaveLength(2)
    expect(selected.text()).not.toContain('gpt-4o')
    page.unmount()
  })

  it('displays the configured key format and platform independently of routing group and batch tag', async() => {
    const page = render(false)
    await page.setProps({ rows: [
      { ...channel(1), category_code: 'azure_gpt', category_name: 'Azure OpenAI', platform_code: 'azure', platform_name: 'Azure' },
      { ...channel(2), category_code: 'custom_format' },
      channel(3),
      { ...channel(4), category_code: 'azure_gpt', category_name: 'Azure OpenAI', category_display_name: 'Azure 专用', platform_name: '专用平台' },
      { ...channel(5), category_code: 'legacy_format', category_name: '历史格式' }
    ] })
    const identity = page.findAll('tbody tr').map(row => row.findAll('td').slice(3, 6).map(cell => cell.text()))
    expect(identity).toEqual([
      ['Azure GPT', 'Azure', 'shared-batch-name'],
      ['custom_format', '—', 'shared-batch-name'],
      ['—', '—', 'shared-batch-name'],
      ['Azure 专用', '专用平台', 'shared-batch-name'],
      ['历史格式', '—', 'shared-batch-name']
    ])
    page.unmount()
  })

  it('acts only on eligible selected IDs and reports partial delivery and rejection', async() => {
    const page = render()
    vi.mocked(setChannelStatus).mockResolvedValueOnce({ data: { pending_pools: [12] }} as Awaited<ReturnType<typeof setChannelStatus>>)
    vi.mocked(setChannelStatus).mockRejectedValueOnce(new Error('远端平台不允许自助禁用/删除该渠道（供应商账号权限限制），请联系平台管理员处理'))
    await page.get('thead input').setValue(true)
    await page.get('.batch-tools button:last-of-type').trigger('click')
    await flushPromises()
    expect(vi.mocked(setChannelStatus).mock.calls).toEqual([[1, 2], [2, 2]])
    expect(ElMessage).toHaveBeenCalledWith(expect.objectContaining({ type: 'warning', message: expect.stringMatching(/0.*1.*1/) }))
    expect(page.emitted('changed')).toHaveLength(1)
    expect(JSON.parse(localStorage.getItem('nasub-disable-failed')!)).toEqual([2])
    await page.setProps({ rows: [channel(4)] })
    expect((page.get('tbody input').element as HTMLInputElement).checked).toBe(false)
    expect(page.get('.batch-tools button:last-of-type').attributes('disabled')).toBeDefined()
    page.unmount()
  })
})
