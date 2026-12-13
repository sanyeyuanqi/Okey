import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import ElementPlus from 'element-plus'
import Accounts from '@/views/admin/sys-user/index.vue'
import { useUserStore } from '@/stores/user'
import { setLocale } from '@/lang'

const wrappers: ReturnType<typeof mount>[] = []

async function renderAccounts(admin: boolean) {
  const user = useUserStore()
  user.roles = admin ? ['admin'] : ['ops']
  user.permisaction = admin ? ['*:*:*'] : []
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/admin/sys-user', name: 'SysUserManage', component: Accounts },
      { path: '/nasub/users', name: 'NaSubUsers', component: { template: '<div />' }},
      ...(admin ? [{ path: '/admin/sys-role', name: 'SysRoleManage', component: { template: '<div />' }}] : [])
    ]
  })
  await router.push('/admin/sys-user')
  const wrapper = mount(Accounts, {
    global: {
      plugins: [router, ElementPlus],
      stubs: {
        AdminAccountsPanel: { template: '<div data-testid="admin-panel" />' }
      }
    }
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

beforeEach(async() => {
  setActivePinia(createPinia())
  await setLocale('zh-CN')
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('legacy account management route', () => {
  it('keeps access to authorized administrator controls for older menus', async() => {
    const wrapper = await renderAccounts(true)
    expect(wrapper.find('[data-testid="admin-panel"]').exists()).toBe(true)
    expect(wrapper.find('[role="tablist"]').exists()).toBe(false)
  })

  it('does not expose administrator or permission controls to a supplier-only grant', async() => {
    const wrapper = await renderAccounts(false)
    expect(wrapper.find('[data-testid="admin-panel"]').exists()).toBe(false)
    expect(wrapper.find('.accounts-header button').exists()).toBe(false)
  })
})
