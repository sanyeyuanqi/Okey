import { createRequire } from 'node:module'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { PoolRuleHistoryEntry, PoolRuleSnapshot } from '@/api/nasub'
import { setLocale } from '@/lang'
import PoolRuleHistory from '@/views/nasub/pools/PoolRuleHistory.vue'

const ElementPlus = createRequire(import.meta.url)('element-plus').default as typeof import('element-plus').default
const history = vi.hoisted(() => vi.fn())
vi.mock('@/api/nasub', () => ({ getPoolRuleHistory: history }))

const categories = [{ code: 'aws', name: 'AWS' }, { code: 'anthropic', name: 'Anthropic' }, { code: 'openai', name: 'OpenAI' }]
const base: PoolRuleSnapshot = {
  accept_new: true, intake_configured: true, accepted_categories: null, push_priority: null, push_weight: null, category_rules: {}
}
function entry(id: number, before: Partial<PoolRuleSnapshot> | null, after: Partial<PoolRuleSnapshot>): PoolRuleHistoryEntry {
  return {
    id, revision: id, changed_at: '2026-12-10T02:00:00Z', changed_by: 'editor-' + id,
    before: before && { ...base, ...before }, after: { ...base, ...after }
  }
}
let wrapper: VueWrapper
async function open() {
  wrapper = mount(PoolRuleHistory, { props: { poolId: 7, categories }, global: { plugins: [ElementPlus] }})
  await flushPromises()
}

beforeEach(async() => { await setLocale('zh-CN') })
afterEach(() => {
  wrapper?.unmount()
  history.mockReset()
})

it('shows only the added and removed category or group names, keeping legacy names intact', async() => {
  const before = {
    accepted_categories: ['aws', 'anthropic'], push_priority: null, push_weight: 7,
    category_rules: {
      aws: { upstream_groups: ['primary', 'east,west'], discount: 0.85 },
      anthropic: { upstream_group: 'legacy,manual', discount: 1 }
    }
  }
  const after = {
    accepted_categories: ['openai', 'aws'], push_priority: 12, push_weight: null,
    category_rules: {
      aws: { upstream_groups: ['east,west', 'secondary'], discount: 0.95, rejectDuplicateKey: true },
      anthropic: { upstream_groups: [], discount: 1 }
    }
  }
  history.mockResolvedValue({ data: { count: 1, list: [entry(4, before, after)] }})
  await open()
  const rows = wrapper.findAll('.history-change')
  function row(...labels: string[]) {
    const match = rows.find(item => labels.every(label => item.text().includes(label)))
    expect(match, labels.join(' / ')).toBeDefined()
    return match!
  }
  function expectDelta(labels: string[], added: string[], removed: string[]) {
    const tokens = row(...labels).findAll('.history-token')
    expect(tokens).toHaveLength(added.length + removed.length)
    for (const [sign, names, action] of [['+', added, '新增'], ['−', removed, '移除']] as const) {
      for (const name of names) {
        const token = tokens.find(item => item.text().includes(name))
        expect(token?.text()).toContain(sign)
        expect(token?.attributes('aria-label')).toContain(action)
        expect(token?.attributes('aria-label')).toContain(name)
      }
    }
  }
  expect(wrapper.get('ol.history-list').text()).toContain('editor-4')
  expect(wrapper.get('.history-list time').attributes('datetime')).toBe('2026-12-10T02:00:00Z')
  expectDelta(['接收分类'], ['OpenAI'], ['Anthropic'])
  expectDelta(['AWS', '上游分组'], ['secondary'], ['primary'])
  expectDelta(['Anthropic', '上游分组'], [], ['legacy,manual'])
  expect(row('AWS', '重复密钥').findAll('.history-value').map(value => value.text())).toEqual(['接收', '拒绝'])
  expect(rows.filter(change => change.text().includes('重复密钥'))).toHaveLength(1)
  for (const [field, original, next] of [
    ['优先级', '继承默认值', '12'], ['权重', '7', '继承默认值'], ['折扣', '0.85', '0.95']
  ]) {
    const change = row(field)
    expect(change.get('.history-field span').text()).toBe(field)
    const text = change.text()
    expect(text).toContain(original)
    expect(text.indexOf(next)).toBeGreaterThan(text.indexOf(original))
  }
})

it('shows only changed excluded model IDs per category, including additions to legacy rules and cleared rules', async() => {
  const before = { category_rules: {
    aws: { discount: 1, excluded_models: ['old-model', 'kept-model'] },
    anthropic: { discount: 1, excluded_models: ['retired-model'] },
    openai: { discount: 1 }
  }}
  const after = { category_rules: {
    aws: { discount: 1, excluded_models: ['kept-model', 'new-model'] },
    openai: { discount: 1, excluded_models: ['gpt-example'] }
  }}
  history.mockResolvedValue({ data: { count: 1, list: [entry(5, before, after)] }})
  await open()
  const changes = wrapper.findAll('.history-change')
  expect(changes.map(change => change.get('.history-field strong').text())).toEqual(['AWS', 'Anthropic', 'OpenAI'])
  for (const change of changes) expect(change.get('.history-field span').text()).toBe('不推送模型')
  expect(changes.map(change => change.findAll('.history-token').map(token => token.text()))).toEqual([
    ['+new-model', '−old-model'], ['−retired-model'], ['+gpt-example']
  ])
})

it('distinguishes all current and future categories from empty and explicit category selections', async() => {
  const list = [
    entry(4, { accepted_categories: [] }, { accepted_categories: null }),
    entry(3, { accepted_categories: null }, { accepted_categories: [] }),
    entry(2, { accepted_categories: null }, { accepted_categories: ['aws'] }),
    entry(1, { accepted_categories: ['aws'] }, { accepted_categories: null })
  ]
  history.mockResolvedValue({ data: { list, count: list.length }})
  await open()
  const historyRows = wrapper.findAll('.history-list > li')
  expect(historyRows).toHaveLength(list.length)
  for (const [index, [original, next]] of [['不接收', '全部接收'], ['全部接收', '不接收'], ['全部接收', 'AWS'], ['AWS', '全部接收']].entries()) {
    const line = historyRows[index].findAll('.history-change').find(item => item.text().includes('接收分类'))!
    expect(line.text()).toContain(original)
    expect(line.text().indexOf(next)).toBeGreaterThan(line.text().indexOf(original))
  }
})

it('keeps paginated history, error recovery and the empty state available', async() => {
  history.mockRejectedValueOnce(new Error('unavailable'))
    .mockResolvedValueOnce({ data: { count: 11, list: [entry(11, null, { accept_new: true })] }})
    .mockResolvedValueOnce({ data: { count: 11, list: [entry(1, { accept_new: true }, { accept_new: false })] }})
    .mockResolvedValueOnce({ data: { count: 0, list: [] }})
  await open()
  expect(wrapper.text()).toContain('修改记录加载失败')
  await wrapper.get('button').trigger('click')
  await flushPromises()
  expect(wrapper.text()).toContain('editor-11')
  expect(wrapper.text()).toContain('创建站点规则')
  const pagination = wrapper.getComponent({ name: 'ElPagination' })
  pagination.vm.$emit('current-change', 2)
  await flushPromises()
  expect(history).toHaveBeenLastCalledWith(7, { pageIndex: 2, pageSize: 10 })
  expect(wrapper.text()).toContain('editor-1')
  expect(wrapper.text()).not.toContain('editor-11')
  expect(wrapper.text()).toContain('上传开关')
  pagination.vm.$emit('current-change', 1)
  await flushPromises()
  expect(wrapper.text()).toContain('暂无修改记录')
  expect(wrapper.find('.history-list').exists()).toBe(false)
})
