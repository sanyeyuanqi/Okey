import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h, type PropType } from 'vue'
import ElementPlus from 'element-plus'
import Users from '@/views/nasub/users/index.vue'
import { readCardColumns } from '@/components/ProTable/columns'
import { useUserStore } from '@/stores/user'
import { i18n, setLocale } from '@/lang'
import type { SupplierView } from '@/api/nasub'

const api = vi.hoisted(() => ({ listSuppliers: vi.fn() }))
vi.mock('@/api/nasub', async importOriginal => ({
  ...(await importOriginal<typeof import('@/api/nasub')>()),
  listSuppliers: api.listSuppliers
}))
vi.mock('@/api/nasub/supplier-groups', () => ({
  listSupplierGroups: vi.fn(async() => ({ code: 200, data: [] })),
  assignSupplierGroup: vi.fn(), createSupplierGroup: vi.fn(), updateSupplierGroup: vi.fn()
}))

// Use the same column slots as the real desktop/mobile lists without mounting
// the table's resize/virtual-scroll machinery in jsdom.
const FieldsTable = defineComponent({
  props: { table: { type: Object as PropType<{ rows: SupplierView[] }>, required: true }},
  setup: (props, { slots }) => () => {
    const columns = readCardColumns(slots.default)
    return h('table', { class: 'supplier-fields' }, [
      h('thead', h('tr', columns.map(column => h('th', column.label)))),
      h('tbody', props.table.rows.map((row: SupplierView) => h('tr', columns.map(column =>
        h('td', { 'data-field': column.prop }, column.render
          ? column.render({ row })
          : String(row[column.prop as keyof SupplierView] ?? ''))
      ))))
    ])
  }
})

const supplier: SupplierView = {
  userId: 7, username: 'supplier_login_42', nickName: '真实昵称 42',
  roleId: 2, roleKey: 'ops', roleName: '运营管理员',
  status: '2', createBy: 0, level: 2, madeAt: 1700000000, channels: 2
}
const wrappers: ReturnType<typeof mount>[] = []
function render() {
  const wrapper = mount(Users, {
    global: {
      plugins: [ElementPlus],
      directives: { permisaction: {}, loading: {}},
      stubs: {
        teleport: true,
        ProTable: FieldsTable,
        SupplierSuppliesDialog: true,
        SettlementDetailDialog: true,
        SettleBillChannelsDialog: true,
        Pagination: true,
        'el-dialog': true,
        'el-select': true,
        'el-option': true,
        'el-date-picker': true
      }
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

beforeEach(async() => {
  setActivePinia(createPinia())
  useUserStore().permisaction = []
  await setLocale('zh-CN')
  api.listSuppliers.mockReset().mockResolvedValue({ code: 200, data: { list: [{ ...supplier }], count: 1 }})
})
afterEach(async() => {
  wrappers.splice(0).forEach(wrapper => wrapper.unmount())
  await setLocale('zh-CN')
})

describe('supplier account fields', () => {
  it('labels and renders the real username, nickname and authorization role', async() => {
    const wrapper = render()
    await flushPromises()
    const headings = wrapper.findAll('th').map(cell => cell.text())
    expect(headings.slice(0, 4)).toEqual(['ID', '用户名', '昵称', '角色'])
    expect(wrapper.get('td[data-field="username"]').text()).toBe('supplier_login_42')
    expect(wrapper.get('td[data-field="nickName"]').text()).toBe('真实昵称 42')
    // Business level 2 must not turn an operations role into "Supplier".
    expect(wrapper.get('td[data-field="roleName"]').text()).toBe('运营管理员')
    expect(wrapper.find('input[placeholder="搜索 ID / 用户名 / 昵称"]').exists()).toBe(true)
  })

  it('translates fixed-role labels and headings while preserving account field values', async() => {
    const wrapper = render()
    await flushPromises()
    await setLocale('en-US')
    await flushPromises()
    expect(wrapper.findAll('th').slice(0, 4).map(cell => cell.text())).toEqual(['ID', 'Username', 'Nickname', 'Role'])
    expect(wrapper.get('td[data-field="roleName"]').text()).toBe('Operations Administrator')
    expect(wrapper.get('td[data-field="username"]').text()).toBe(supplier.username)
    expect(wrapper.get('td[data-field="nickName"]').text()).toBe(supplier.nickName)
    expect(wrapper.find(`input[placeholder="${i18n.global.t('nasub.users.searchPlaceholder')}"]`).exists()).toBe(true)
  })

  it('keeps custom role names and does not infer missing roles from business level', async() => {
    api.listSuppliers.mockResolvedValue({ code: 200, data: { list: [
      { ...supplier, roleId: 12, roleKey: 'nasub_custom_audit', roleName: '合作审计员' },
      { ...supplier, userId: 8, roleId: undefined, roleKey: '', roleName: '' }
    ], count: 2 }})
    const wrapper = render()
    await flushPromises()
    expect(wrapper.findAll('td[data-field="roleName"]').map(cell => cell.text())).toEqual(['合作审计员', '未配置角色'])
    await setLocale('en-US')
    await flushPromises()
    expect(wrapper.findAll('td[data-field="roleName"]').map(cell => cell.text())).toEqual(['合作审计员', 'Role not configured'])
  })
})
