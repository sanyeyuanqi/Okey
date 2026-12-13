import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { h, nextTick } from 'vue'
import ElementPlus, { ElButton, ElFormItem } from 'element-plus'
import ProTable from '@/components/ProTable/index.vue'
import type { UseTableReturn } from '@/composables/useTable'
import { i18n } from '@/lang'

enableAutoUnmount(afterEach)
afterEach(() => vi.unstubAllGlobals())

function mountTable(options: {
  compactSearch?: boolean
  phone?: boolean
  showToolbar?: boolean
  refresh?: () => Promise<void>
  reset?: () => Promise<void>
} = {}) {
  const { compactSearch, phone = false, showToolbar = true, refresh, reset } = options
  vi.stubGlobal('ResizeObserver', class {
    observe() { /* no layout in jsdom */ }
    unobserve() { /* no layout in jsdom */ }
    disconnect() { /* no layout in jsdom */ }
  })
  vi.stubGlobal('matchMedia', () => ({
    matches: phone,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn()
  }))

  const table = {
    rows: [],
    total: 0,
    loading: false,
    query: { pageIndex: 1, pageSize: 10 },
    selection: [],
    selectedIds: [],
    single: true,
    multiple: true,
    getList: vi.fn(async() => {}),
    search: vi.fn(async() => {}),
    resetQuery: vi.fn(async() => {}),
    handleSelectionChange: vi.fn(),
    handleSortChange: vi.fn(async() => {}),
    handlePagination: vi.fn(async() => {})
  } satisfies UseTableReturn<object, object>
  const addSite = vi.fn()
  const wrapper = mount(ProTable, {
    attachTo: document.body,
    props: { table, compactSearch, refresh, reset, paginated: false },
    global: { plugins: [ElementPlus] },
    slots: {
      search: () => h(ElFormItem, { label: 'Site', labelWidth: 80 }, () => h('input', { type: 'text' })),
      ...(showToolbar && {
        toolbar: () => h(ElButton, { 'data-test': 'add-site', onClick: addSite }, () => 'Add site')
      })
    }
  })
  return { wrapper, table, addSite }
}

describe('ProTable compact search', () => {
  it('places Refresh immediately after Add beside Search and Reset', async() => {
    const { wrapper, table, addSite } = mountTable()
    const form = wrapper.get<HTMLFormElement>('form.pro-table__search--compact')
    const [search, reset] = form.findAll<HTMLButtonElement>('.pro-table__search-actions button')
    expect(search.text()).toBe(i18n.global.t('common.search'))
    expect(reset.text()).toBe(i18n.global.t('common.reset'))
    expect(form.get('input').element.closest('form')).toBe(form.element)
    expect(form.findAll('button[type="submit"]').map(button => button.element)).toEqual([search.element])

    const toolbar = wrapper.get('.pro-table__search-toolbar')
    expect(form.element.nextElementSibling).toBe(toolbar.element)
    const action = toolbar.get('[data-test="add-site"]')
    const refresh = toolbar.get('.pro-table__refresh')
    expect(refresh.text()).toBe(i18n.global.t('common.refresh'))
    expect(action.element.nextElementSibling).toBe(refresh.element)
    expect(wrapper.findAll('[data-test="add-site"]')).toHaveLength(1)
    expect(wrapper.findAll('.pro-table__refresh, .pro-table__fab-refresh')).toHaveLength(1)
    expect(wrapper.find('.pro-table__toolbar').exists()).toBe(false)
    await action.trigger('click')
    expect(addSite).toHaveBeenCalledTimes(1)
    await refresh.trigger('click')
    expect(table.getList).toHaveBeenCalledTimes(1)
    expect(table.search).not.toHaveBeenCalled()

    form.element.requestSubmit(search.element)
    expect(table.search).toHaveBeenCalledTimes(1)
    await reset.trigger('click')
    expect(table.resetQuery).toHaveBeenCalledTimes(1)
    expect(table.search).toHaveBeenCalledTimes(1)
  })

  it('allows dialogs to opt out of the compact layout', () => {
    const { wrapper } = mountTable({ compactSearch: false })
    const form = wrapper.get('form.pro-table__search')
    expect(form.classes()).not.toContain('pro-table__search--compact')
    expect(form.findAll('.pro-table__search-actions button').map(button => button.text())).toEqual([
      i18n.global.t('common.reset'),
      i18n.global.t('common.search')
    ])
    const toolbar = wrapper.get('.pro-table__toolbar')
    expect(toolbar.find('[data-test="add-site"]').exists()).toBe(true)
    expect(toolbar.find('.pro-table__refresh').exists()).toBe(true)
  })

  it('provides a refresh button on a list with only filters', async() => {
    const { wrapper, table } = mountTable({ showToolbar: false })
    const toolbar = wrapper.get('.pro-table__search-toolbar')
    expect(toolbar.findAll('button').map(button => button.text())).toEqual([i18n.global.t('common.refresh')])
    await toolbar.get('button').trigger('click')
    expect(table.getList).toHaveBeenCalledTimes(1)
  })

  it('uses page-specific refresh and reset handlers', async() => {
    const refresh = vi.fn(async() => {})
    const reset = vi.fn(async() => {})
    const { wrapper, table } = mountTable({ refresh, reset })
    await wrapper.get('.pro-table__refresh').trigger('click')
    await wrapper.get('.pro-table__search-actions button[type="button"]').trigger('click')
    expect(refresh).toHaveBeenCalledTimes(1)
    expect(reset).toHaveBeenCalledTimes(1)
    expect(table.getList).not.toHaveBeenCalled()
    expect(table.resetQuery).not.toHaveBeenCalled()
  })

  it('keeps mobile page actions in the floating menu when compact search is enabled', async() => {
    const { wrapper, table, addSite } = mountTable({ phone: true })
    await nextTick()
    expect(wrapper.find('.pro-table__search-toolbar').exists()).toBe(false)
    await wrapper.get('.pro-table__fab-btn').trigger('click')
    const menu = wrapper.get('.pro-table__fab-menu')
    await menu.get('[data-test="add-site"]').trigger('click')
    expect(addSite).toHaveBeenCalledTimes(1)
    expect(wrapper.findAll('.pro-table__refresh, .pro-table__fab-refresh')).toHaveLength(1)
    await menu.get('.pro-table__fab-refresh').trigger('click')
    expect(table.getList).toHaveBeenCalledTimes(1)
    expect(table.search).not.toHaveBeenCalled()
  })
})
