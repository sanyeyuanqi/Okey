import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createRequire } from 'node:module'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, ref } from 'vue'
import AdminAccountsPanel from '@/components/accounts/AdminAccountsPanel.vue'
import { useUserStore } from '@/stores/user'
import { i18n, setLocale } from '@/lang'

const ElementPlus = createRequire(import.meta.url)('element-plus').default as typeof import('element-plus').default
const api = vi.hoisted(() => ({
  listRole: vi.fn(), listUser: vi.fn(), getUser: vi.fn(), addUser: vi.fn(), updateUser: vi.fn(),
  delUser: vi.fn(), resetUserPwd: vi.fn(), changeUserStatus: vi.fn()
}))
vi.mock('@/api/admin/sys-role', () => ({ listRole: api.listRole }))
vi.mock('@/api/admin/sys-user', () => api)
vi.mock('@/utils/message', () => ({ msgSuccess: vi.fn() }))

const baseRoles = [
  { roleId: 1, roleKey: 'admin', roleName: 'Super admin', status: '2' },
  { roleId: 2, roleKey: 'ops', roleName: 'Operations', status: '2' },
  { roleId: 3, roleKey: 'nasub_portal', roleName: 'Supplier', status: '2' },
  { roleId: 4, roleKey: 'nasub_portal_sub', roleName: 'Subaccount', status: '2' }
]
const customRoles = [
  ...baseRoles,
  { roleId: 10, roleKey: 'nasub_custom_support', roleName: 'Support', status: '2' },
  { roleId: 11, roleKey: 'nasub_custom_audit', roleName: 'Audit', status: '1' },
  { roleId: 12, roleKey: 'nasub_custom_', roleName: 'Invalid prefix only', status: '2' },
  { roleId: 13, roleKey: 'editor', roleName: 'Legacy editor', status: '2' },
  { roleId: 14, roleKey: 'nasubXcustomYwrong', roleName: 'Wrong prefix', status: '2' }
]
const row = { userId: 7, username: 'operator', nickName: 'Operator', roleId: 10, status: '2' }
const wrappers: ReturnType<typeof mount>[] = []
const t = (key: string) => i18n.global.t(key)
const host = defineComponent({
  components: { AdminAccountsPanel },
  setup: () => ({ shown: ref(true) }),
  template: '<button id="toggle-panel" @click="shown = !shown">toggle</button><KeepAlive><AdminAccountsPanel v-if="shown" /></KeepAlive>'
})
function render(cached = false) {
  const wrapper = mount(cached ? host : AdminAccountsPanel, {
    global: {
      plugins: [ElementPlus],
      directives: { permisaction: {}, loading: {}},
      stubs: {
        teleport: true,
        ProTable: {
          props: ['table'],
          setup: () => ({ row }),
          template: '<div><slot name="toolbar" /><div class="row-actions"><slot name="actions" :row="row" /></div></div>'
        },
        'el-dialog': {
          props: ['modelValue', 'title'],
          template: '<section v-if="modelValue" class="account-dialog"><h2>{{ title }}</h2><slot /><slot name="footer" /></section>'
        },
        'el-select': {
          props: ['modelValue', 'disabled'],
          emits: ['update:modelValue'],
          template: '<select :value="modelValue" :disabled="disabled" @change="$emit(\'update:modelValue\', Number($event.target.value))"><slot /></select>'
        },
        'el-option': { props: ['value', 'label', 'disabled'], template: '<option :value="value" :disabled="disabled">{{ label }}</option>' }
      }
    }
  })
  wrappers.push(wrapper)
  return wrapper
}
function button(wrapper: ReturnType<typeof mount>, text: string) {
  return wrapper.findAll('button').find(item => item.text() === text)!
}
beforeEach(async() => {
  vi.clearAllMocks()
  setActivePinia(createPinia())
  useUserStore().permisaction = ['*:*:*']
  await setLocale('zh-CN')
  api.listRole.mockResolvedValue({ data: { list: baseRoles }})
  api.listUser.mockResolvedValue({ data: { list: [row], count: 1 }})
  api.getUser.mockResolvedValue({ data: { ...row }})
  api.addUser.mockResolvedValue({ data: {}})
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('administrator account role assignment', () => {
  it('refreshes options on create, includes valid custom roles, and keeps operations as the default', async() => {
    const wrapper = render()
    await flushPromises()
    api.listRole.mockResolvedValue({ data: { list: customRoles }})
    await button(wrapper, t('common.add')).trigger('click')
    await flushPromises()
    const dialog = wrapper.get('.account-dialog')
    const select = dialog.get('select')
    expect(api.listRole).toHaveBeenCalledTimes(2)
    expect(select.findAll('option').map(option => option.text())).toEqual(['Super admin', 'Operations', 'Support', 'Audit'])
    expect((select.element as HTMLSelectElement).value).toBe('2')
    expect(select.get('option[value="11"]').attributes('disabled')).toBeDefined()
    await select.setValue('10')
    await dialog.get('input[placeholder="' + t('admin.sysUser.nickNamePlaceholder') + '"]').setValue('New staff')
    await dialog.get('input[placeholder="' + t('admin.sysUser.usernamePlaceholder') + '"]').setValue('new_staff')
    await dialog.findAll('button').find(item => item.text() === t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()
    expect(api.addUser).toHaveBeenCalledWith(expect.objectContaining({ roleId: 10, username: 'new_staff' }))
    expect(api.addUser.mock.calls[0][0]).not.toHaveProperty('password')
  })

  it('refreshes role options when editing an existing custom-role account', async() => {
    const wrapper = render()
    await flushPromises()
    api.listRole.mockResolvedValue({ data: { list: customRoles }})
    await wrapper.get('.row-actions').findAll('button').find(item => item.text() === t('common.edit'))!.trigger('click')
    await flushPromises()
    expect(api.listRole).toHaveBeenCalledTimes(2)
    expect(api.getUser).toHaveBeenCalledWith(7)
    const select = wrapper.get('.account-dialog select')
    expect((select.element as HTMLSelectElement).value).toBe('10')
    expect(select.text()).toContain('Support')
    expect(select.text()).not.toContain('Supplier')
  })

  it('reloads newly created roles when a cached account panel is activated again', async() => {
    const wrapper = render(true)
    await flushPromises()
    expect(api.listRole).toHaveBeenCalledTimes(1)
    await wrapper.get('#toggle-panel').trigger('click')
    await flushPromises()
    api.listRole.mockResolvedValue({ data: { list: customRoles }})
    await wrapper.get('#toggle-panel').trigger('click')
    await flushPromises()
    expect(api.listRole).toHaveBeenCalledTimes(2)
  })

  it('does not default a new account to a disabled operations role', async() => {
    api.listRole.mockResolvedValue({ data: { list: customRoles.map(role => role.roleKey === 'ops' ? { ...role, status: '1' } : role) }})
    const wrapper = render()
    await flushPromises()
    await button(wrapper, t('common.add')).trigger('click')
    await flushPromises()
    const select = wrapper.get('.account-dialog select')
    expect((select.element as HTMLSelectElement).value).toBe('')
    expect(select.get('option[value="2"]').attributes('disabled')).toBeDefined()
    expect(select.get('option[value="11"]').attributes('disabled')).toBeDefined()
  })

  it('does not open a form with stale role choices after the refresh fails', async() => {
    const wrapper = render()
    await flushPromises()
    api.listRole.mockRejectedValueOnce(new Error('lookup failed'))
    await button(wrapper, t('common.add')).trigger('click')
    await flushPromises()
    expect(wrapper.find('.account-dialog').exists()).toBe(false)
    expect(api.addUser).not.toHaveBeenCalled()
  })
})
