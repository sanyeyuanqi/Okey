import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import SubAccounts from '@/views/nasub/portal/subs/index.vue'
import { DEFAULT_ACCOUNT_PASSWORD } from '@/constants/accounts'
import { i18n, setLocale } from '@/lang'

const api = vi.hoisted(() => ({
  listSubSuppliers: vi.fn(),
  createSubSupplier: vi.fn(),
  updateSubSupplier: vi.fn()
}))
vi.mock('@/api/nasub', () => api)

const wrappers: ReturnType<typeof mount>[] = []
const account = { userId: 8, username: 'child_a', nickName: 'Child', level: 3, madeAt: 1700000000, channels: 0 }
const t = (key: string) => i18n.global.t(key)

function mountPage() {
  const wrapper = mount(SubAccounts, {
    global: {
      plugins: [ElementPlus],
      directives: { permisaction: {}},
      stubs: {
        teleport: true,
        SupplierSuppliesDialog: true,
        ProTable: {
          setup: () => ({ account }),
          template: '<div><slot name="toolbar" /><slot name="actions" :row="account" /></div>'
        }
      }
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

beforeEach(async() => {
  await setLocale('zh-CN')
  api.listSubSuppliers.mockReset().mockResolvedValue({ code: 200, data: { list: [account], count: 1 }})
  api.createSubSupplier.mockReset().mockResolvedValue({ code: 200, data: { id: 9 }})
  api.updateSubSupplier.mockReset().mockResolvedValue({ code: 200, data: null })
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('sub-account initial password', () => {
  it('shows the shared initial password and creates without sending a password field', async() => {
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === t('nasub.subs.createTitle'))!.trigger('click')
    await flushPromises()
    const dialog = wrapper.find('.el-dialog')
    expect(dialog.text()).toContain(i18n.global.t('common.initialPasswordHint', { password: DEFAULT_ACCOUNT_PASSWORD }))
    expect(dialog.find('input[type="password"]').exists()).toBe(false)
    const inputs = dialog.findAll('input')
    await inputs[0].setValue('child_new')
    await inputs[1].setValue('New child')
    await dialog.findAll('button').find(button => button.text() === t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()

    expect(api.createSubSupplier).toHaveBeenCalledWith({ username: 'child_new', nickName: 'New child' })
    expect(api.createSubSupplier.mock.calls[0][0]).not.toHaveProperty('password')
  })

  it('keeps the password edit field and sends an explicitly changed password', async() => {
    const wrapper = mountPage()
    await flushPromises()
    await wrapper.findAll('button').find(button => button.text() === t('common.edit'))!.trigger('click')
    await flushPromises()
    const dialog = wrapper.find('.el-dialog')
    expect(dialog.text()).not.toContain(i18n.global.t('common.initialPasswordHint', { password: DEFAULT_ACCOUNT_PASSWORD }))
    await dialog.get('input[type="password"]').setValue('Changed@123')
    await dialog.findAll('button').find(button => button.text() === t('common.dialogConfirm'))!.trigger('click')
    await flushPromises()

    expect(api.updateSubSupplier).toHaveBeenCalledWith(8, { nickName: 'Child', password: 'Changed@123' })
  })
})
