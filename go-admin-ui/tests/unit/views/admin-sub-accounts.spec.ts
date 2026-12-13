import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent, type PropType } from 'vue'
import { createRequire } from 'node:module'
import SubAccounts from '@/views/nasub/admin/sub-accounts/index.vue'
import { i18n, setLocale } from '@/lang'

// The Node entry preserves async-validator's CJS default export in Vitest.
// Externalized ESM receives a nested default and can silently lose failures.
const ElementPlus = createRequire(import.meta.url)('element-plus').default as typeof import('element-plus').default

const api = vi.hoisted(() => ({
  listAdminSubAccounts: vi.fn(),
  createAdminSubAccount: vi.fn(),
  updateAdminSubAccount: vi.fn(),
  listSuppliers: vi.fn()
}))
vi.mock('@/api/nasub/admin-subs', () => ({
  listAdminSubAccounts: api.listAdminSubAccounts,
  createAdminSubAccount: api.createAdminSubAccount,
  updateAdminSubAccount: api.updateAdminSubAccount
}))
vi.mock('@/api/nasub', () => ({ listSuppliers: api.listSuppliers }))

const account = {
  userId: 27, username: 'child_a', nickName: 'Child', status: '2',
  parentId: 42, parentUsername: 'supplier_a', parentNickName: 'Supplier',
  channels: 7, usedUsd: null as number | null, madeAt: 1700000000
}
const parent = { userId: 42, username: 'supplier_a', nickName: 'Supplier', status: '2', createBy: 1, level: 2, channels: 2, madeAt: 1700000000 }
const wrappers: ReturnType<typeof mount>[] = []
const t = (key: string) => i18n.global.t(key)

const TableStub = defineComponent({
  name: 'AdminSubAccountsTableStub',
  props: {
    table: { type: Object as PropType<{ rows: (typeof account)[] }>, required: true },
    panels: Boolean
  },
  template: '<div class="table-stub"><slot /><div v-if="table.rows[0]" class="row-actions"><slot name="actions" :row="table.rows[0]" /></div></div>'
})

function mountPage() {
  const wrapper = mount(SubAccounts, {
    global: {
      plugins: [ElementPlus],
      directives: { permisaction: {}},
      stubs: {
        teleport: true,
        ProTable: TableStub,
        ElTableColumn: {
          props: ['label', 'prop'],
          setup: () => ({ account }),
          template: '<div class="column-stub" :data-prop="prop"><slot :row="account">{{ account[prop] }}</slot></div>'
        },
        ElSelect: {
          props: ['modelValue'],
          emits: ['update:modelValue'],
          template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', Number($event.target.value))"><option value="" /><slot /></select>'
        },
        ElOption: { props: ['value', 'label', 'disabled'], template: '<option :value="value" :disabled="disabled">{{ label }}</option>' }
      }
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

beforeEach(async() => {
  await setLocale('zh-CN')
  account.usedUsd = null
  api.listAdminSubAccounts.mockReset().mockResolvedValue({ code: 200, data: { list: [account], count: 1 }})
  api.createAdminSubAccount.mockReset().mockResolvedValue({ code: 200, data: 28 })
  api.updateAdminSubAccount.mockReset().mockResolvedValue({ code: 200, data: null })
  api.listSuppliers.mockReset().mockResolvedValue({ code: 200, data: { list: [parent, { ...parent, userId: 43, username: 'disabled', status: '1' }], count: 2 }})
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('admin sub-account management', () => {
  it('uses the paged admin list, shows true channel count and keeps unknown usage distinct from zero', async() => {
    const wrapper = mountPage()
    await flushPromises()
    expect(api.listAdminSubAccounts).toHaveBeenCalledWith(expect.objectContaining({ pageIndex: 1, pageSize: 10 }))
    expect(api.listSuppliers).not.toHaveBeenCalled()
    expect(wrapper.getComponent(TableStub).props('panels')).toBe(false)
    expect(wrapper.get('[data-prop="channels"]').text()).toBe('7')
    expect(wrapper.get('[data-prop="usedUsd"]').text()).toBe('—')
    expect(wrapper.get('[data-prop="parentId"]').text()).toBe('supplier_a · Supplier')
    expect(wrapper.findAll('button').some(button => button.text() === t('common.delete'))).toBe(false)
  })

  it('requires a parent and creates under the selected enabled supplier without changing roles or choosing a password', async() => {
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === t('nasub.adminSubs.createTitle'))!.trigger('click')
    await flushPromises()
    expect(api.listSuppliers).toHaveBeenCalledWith({ level: 2, username: undefined, pageIndex: 1, pageSize: 20 })
    const dialog = wrapper.find('.el-dialog')
    expect(dialog.text()).toContain('123456')
    expect(dialog.find('input[type="password"]').exists()).toBe(false)
    expect(dialog.get('option[value="43"]').attributes('disabled')).toBeDefined()
    const inputs = dialog.findAll('input')
    await inputs[0].setValue('child_new')
    await inputs[1].setValue('New child')
    await dialog.findAll('button').find(button => button.text() === t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()
    expect(api.createAdminSubAccount).not.toHaveBeenCalled()
    await expect.poll(() => dialog.text()).toContain(t('nasub.adminSubs.parentRequired'))

    await dialog.get('select').setValue('42')
    await dialog.findAll('button').find(button => button.text() === t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()
    expect(api.createAdminSubAccount).toHaveBeenCalledWith({ username: 'child_new', nickName: 'New child', parentId: 42 })
    expect(api.createAdminSubAccount.mock.calls[0][0]).not.toHaveProperty('password')
    expect(api.createAdminSubAccount.mock.calls[0][0]).not.toHaveProperty('roleId')
  })

  it('keeps parent and username read-only while updating display name, status and an explicit new password', async() => {
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.get('.row-actions').findAll('button').find(button => button.text() === t('common.edit'))!.trigger('click')
    await flushPromises()
    const dialog = wrapper.find('.el-dialog')
    const inputs = dialog.findAll('input[type="text"]')
    expect(inputs[0].attributes('disabled')).toBeDefined()
    expect(inputs[1].attributes('disabled')).toBeDefined()
    await inputs[2].setValue('Renamed child')
    await dialog.get('input[type="password"]').setValue('Changed@123')
    await dialog.get('input[type="radio"][value="1"]').setValue(true)
    await dialog.findAll('button').find(button => button.text() === t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()
    expect(api.updateAdminSubAccount).toHaveBeenCalledWith(27, { nickName: 'Renamed child', password: 'Changed@123', status: '1' })
    const sent = api.updateAdminSubAccount.mock.calls[0][1]
    expect(sent).not.toHaveProperty('parentId')
    expect(sent).not.toHaveProperty('roleId')
  })
})
