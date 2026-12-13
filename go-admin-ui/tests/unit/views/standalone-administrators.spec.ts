import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ElementPlus from 'element-plus'
import Administrators from '@/views/admin/admin-accounts/index.vue'
import AdminAccountsPanel from '@/components/accounts/AdminAccountsPanel.vue'
import permisaction from '@/directive/permission/permisaction'
import { useUserStore } from '@/stores/user'
import { i18n, setLocale } from '@/lang'

const api = vi.hoisted(() => ({
  listRole: vi.fn(), listAdministrators: vi.fn(), getUser: vi.fn(), addUser: vi.fn(), updateUser: vi.fn(),
  delUser: vi.fn(), resetUserPwd: vi.fn(), changeUserStatus: vi.fn()
}))
vi.mock('@/api/admin/sys-role', () => ({ listRole: api.listRole }))
vi.mock('@/api/admin/sys-user', () => api)

const wrappers: ReturnType<typeof mount>[] = []
const t = (key: string) => i18n.global.t(key)
function render(standalone = true) {
  const wrapper = mount(standalone ? Administrators : AdminAccountsPanel, {
    global: {
      plugins: [ElementPlus],
      directives: { permisaction, loading: {}},
      stubs: {
        teleport: true,
        ProTable: { props: ['table'], template: '<div class="admin-list"><slot name="toolbar" /></div>' },
        'el-dialog': {
          props: ['modelValue', 'title'],
          template: '<section v-if="modelValue" class="account-dialog"><h2>{{ title }}</h2><slot /><slot name="footer" /></section>'
        },
        'el-select': { props: ['modelValue', 'disabled'], template: '<select :value="modelValue" :disabled="disabled"><slot /></select>' },
        'el-option': { props: ['value', 'label', 'disabled'], template: '<option :value="value" :disabled="disabled">{{ label }}</option>' }
      }
    }
  })
  wrappers.push(wrapper)
  return wrapper
}
beforeEach(async() => {
  vi.clearAllMocks()
  setActivePinia(createPinia())
  useUserStore().permisaction = ['*:*:*']
  await setLocale('zh-CN')
  api.listAdministrators.mockResolvedValue({ data: { list: [], count: 0 }})
  api.listRole.mockResolvedValue({ data: { list: [
    { roleId: 1, roleKey: 'admin', roleName: 'Admin', status: '2' },
    { roleId: 2, roleKey: 'ops', roleName: 'Operations', status: '2' }
  ] }})
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('standalone administrators page', () => {
  it('uses the real administrator filter and opens the administrator form without creating an account', async() => {
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('.administrator-header h1').text()).toBe(t('admin.accounts.admins'))
    expect(wrapper.find('.el-tabs').exists()).toBe(false)
    expect(api.listAdministrators).toHaveBeenCalledWith(expect.objectContaining({ pageIndex: 1 }))
    await wrapper.findAll('.admin-list button').find(button => button.text() === t('admin.accounts.createAdmin'))!.trigger('click')
    await flushPromises()
    expect(wrapper.get('.account-dialog h2').text()).toBe(t('admin.accounts.createAdmin'))
    expect((wrapper.get('.account-dialog select').element as HTMLSelectElement).value).toBe('2')
    expect(wrapper.find('.account-dialog input[type="password"]').exists()).toBe(false)
    expect(api.addUser).not.toHaveBeenCalled()
    expect(api.updateUser).not.toHaveBeenCalled()
  })

  it('does not expose administrator creation without its existing permission', async() => {
    useUserStore().permisaction = ['admin:sysUser:list']
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('.administrator-header h1').text()).toBe(t('admin.accounts.admins'))
    expect(wrapper.findAll('.admin-list button').some(button => button.text() === t('admin.accounts.createAdmin'))).toBe(false)
    expect(wrapper.find('.account-dialog').exists()).toBe(false)
    expect(api.addUser).not.toHaveBeenCalled()
  })

  it('keeps the existing account-tab panel labels and form behavior', async() => {
    const wrapper = render(false)
    await flushPromises()
    expect(wrapper.find('.administrator-header').exists()).toBe(false)
    await wrapper.findAll('button').find(button => button.text() === t('common.add'))!.trigger('click')
    await flushPromises()
    expect(wrapper.get('.account-dialog h2').text()).toBe(t('admin.sysUser.addTitle'))
    expect(api.addUser).not.toHaveBeenCalled()
  })
})
