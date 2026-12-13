import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createRequire } from 'node:module'
import ChangePassword from '@/components/accounts/ChangePasswordDialog.vue'
import { i18n, setLocale } from '@/lang'

// Use the package's Node entry so its real async-validator dependency has the
// same default export as in the browser bundle. The externalized ESM entry in
// Vitest receives a nested CJS default and silently loses validation failures.
const ElementPlus = createRequire(import.meta.url)('element-plus').default as typeof import('element-plus').default

const api = vi.hoisted(() => ({ updateUserPwd: vi.fn(), getUserProfile: vi.fn() }))
const session = vi.hoisted(() => ({ LogOut: vi.fn(), resetRouter: vi.fn() }))
const navigation = vi.hoisted(() => ({ replace: vi.fn() }))
const messages = vi.hoisted(() => ({ msgSuccess: vi.fn() }))
vi.mock('@/api/admin/sys-user', () => api)
vi.mock('@/stores/user', () => ({ useUserStore: () => session }))
vi.mock('@/router', () => ({ resetRouter: session.resetRouter }))
vi.mock('vue-router', () => ({ useRouter: () => navigation }))
vi.mock('@/utils/message', () => messages)

const wrappers: ReturnType<typeof mount>[] = []
const t = (key: string) => i18n.global.t(key)

async function renderDialog() {
  const wrapper = mount(ChangePassword, {
    props: { modelValue: true },
    global: { plugins: [ElementPlus], stubs: { teleport: true }}
  })
  wrappers.push(wrapper)
  await flushPromises()
  return wrapper
}

async function fillPasswords(wrapper: ReturnType<typeof mount>, oldPassword = 'Previous@123', newPassword = 'Updated@456', confirmPassword = newPassword) {
  await wrapper.get('#current-password').setValue(oldPassword)
  await wrapper.get('#new-password').setValue(newPassword)
  await wrapper.get('#confirm-password').setValue(confirmPassword)
}

async function submit(wrapper: ReturnType<typeof mount>) {
  await wrapper.get('form').trigger('submit')
  await flushPromises()
}

beforeEach(async() => {
  await setLocale('zh-CN')
  api.updateUserPwd.mockReset().mockResolvedValue({ code: 200, data: null })
  api.getUserProfile.mockReset()
  session.LogOut.mockReset().mockResolvedValue(undefined)
  session.resetRouter.mockReset()
  navigation.replace.mockReset().mockResolvedValue(undefined)
  messages.msgSuccess.mockReset()
})

afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('change-password dialog', () => {
  it('contains only the password form without fetching personal information', async() => {
    const wrapper = await renderDialog()

    expect(wrapper.findAll('input[type="password"]')).toHaveLength(3)
    expect(wrapper.get('#current-password').attributes('autocomplete')).toBe('current-password')
    expect(wrapper.get('#new-password').attributes('autocomplete')).toBe('new-password')
    expect(wrapper.get('#confirm-password').attributes('autocomplete')).toBe('new-password')
    expect(wrapper.find('.el-tabs').exists()).toBe(false)
    expect(wrapper.find('.list-group').exists()).toBe(false)
    expect(wrapper.find('input[type="file"]').exists()).toBe(false)
    expect(api.getUserProfile).not.toHaveBeenCalled()
  })

  it('blocks empty and invalid-length passwords before making a request', async() => {
    const wrapper = await renderDialog()
    await submit(wrapper)
    await vi.waitFor(() => expect(wrapper.text()).toContain(t('profile.password.rules.oldRequired')))
    expect(wrapper.text()).toContain(t('profile.password.rules.newRequired'))
    expect(api.updateUserPwd).not.toHaveBeenCalled()

    for (const newPassword of ['x', 'x'.repeat(200), '🙂'.repeat(11)]) {
      await fillPasswords(wrapper, 'Previous@123', newPassword)
      await submit(wrapper)
      await vi.waitFor(() => expect(wrapper.text()).toContain(t('profile.password.rules.length')))
      expect(api.updateUserPwd).not.toHaveBeenCalled()
    }
  })

  it('validates the confirmation against the latest new-password value', async() => {
    const wrapper = await renderDialog()
    await fillPasswords(wrapper)
    await wrapper.get('#new-password').setValue('ChangedAgain@789')
    await submit(wrapper)

    await vi.waitFor(() => expect(wrapper.text()).toContain(t('profile.password.rules.mismatch')))
    expect(api.updateUserPwd).not.toHaveBeenCalled()
    await wrapper.get('#confirm-password').setValue('ChangedAgain@789')
    await submit(wrapper)
    expect(api.updateUserPwd).toHaveBeenCalledWith('Previous@123', 'ChangedAgain@789')
  })

  it('rejects reusing the current password', async() => {
    const wrapper = await renderDialog()
    await fillPasswords(wrapper, 'SamePassword@123', 'SamePassword@123')
    await submit(wrapper)

    await vi.waitFor(() => expect(wrapper.text()).toContain(t('profile.password.rules.sameAsOld')))
    expect(api.updateUserPwd).not.toHaveBeenCalled()
  })

  it.each([3, 10])('accepts %i emoji at the UTF-16 password length boundaries', async(count) => {
    const wrapper = await renderDialog()
    const password = '🙂'.repeat(count)
    await fillPasswords(wrapper, 'Previous@123', password)
    await submit(wrapper)

    expect(api.updateUserPwd).toHaveBeenCalledWith('Previous@123', password)
    expect(messages.msgSuccess).toHaveBeenCalledTimes(1)
  })

  it('submits only current and new passwords and suppresses repeated submissions while pending', async() => {
    let finish!: (result: { code: number, data: null }) => void
    api.updateUserPwd.mockImplementation(() => new Promise(resolve => { finish = resolve }))
    const wrapper = await renderDialog()
    await fillPasswords(wrapper)
    await submit(wrapper)
    await submit(wrapper)

    expect(api.updateUserPwd).toHaveBeenCalledTimes(1)
    expect(api.updateUserPwd).toHaveBeenCalledWith('Previous@123', 'Updated@456')
    expect(messages.msgSuccess).not.toHaveBeenCalled()
    await wrapper.get('.el-dialog__headerbtn').trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect((wrapper.get('#new-password').element as HTMLInputElement).value).toBe('Updated@456')
    finish({ code: 200, data: null })
    await flushPromises()

    expect(messages.msgSuccess).toHaveBeenCalledTimes(1)
    expect((wrapper.get('#current-password').element as HTMLInputElement).value).toBe('')
    expect((wrapper.get('#new-password').element as HTMLInputElement).value).toBe('')
    expect((wrapper.get('#confirm-password').element as HTMLInputElement).value).toBe('')
    expect(session.LogOut).toHaveBeenCalledTimes(1)
    expect(session.resetRouter).toHaveBeenCalledTimes(1)
    expect(navigation.replace).toHaveBeenCalledWith('/login')
  })

  it('keeps the form retryable after a rejected password change without reporting success', async() => {
    api.updateUserPwd.mockRejectedValueOnce(new Error('Old password is incorrect'))
    const wrapper = await renderDialog()
    await fillPasswords(wrapper)
    await submit(wrapper)

    expect(messages.msgSuccess).not.toHaveBeenCalled()
    expect(session.LogOut).not.toHaveBeenCalled()
    expect(navigation.replace).not.toHaveBeenCalled()
    await wrapper.get('#current-password').setValue('CorrectPrevious@123')
    await submit(wrapper)

    expect(api.updateUserPwd).toHaveBeenCalledTimes(2)
    expect(api.updateUserPwd).toHaveBeenLastCalledWith('CorrectPrevious@123', 'Updated@456')
    expect(messages.msgSuccess).toHaveBeenCalledTimes(1)
  })
})
