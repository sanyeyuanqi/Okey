import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import { createPinia, setActivePinia } from 'pinia'
import { useUserStore } from '@/stores/user'
import { setLocale } from '@/lang'
import Roles from '@/views/admin/sys-role/index.vue'

const api = vi.hoisted(() => ({
  listRole: vi.fn(), getRole: vi.fn(), addRole: vi.fn(), updateRole: vi.fn(), roleMenuTreeselect: vi.fn(), confirm: vi.fn()
}))
vi.mock('@/api/admin/sys-role', () => ({
  listRole: api.listRole, getRole: api.getRole, addRole: api.addRole, updateRole: api.updateRole,
  roleMenuTreeselect: api.roleMenuTreeselect
}))
vi.mock('element-plus', async original => ({
  ...await original<typeof import('element-plus')>(), ElMessageBox: { confirm: api.confirm }
}))
vi.mock('@/utils/message', () => ({ msgSuccess: vi.fn() }))

const roles = [
  { roleId: 1, roleName: '超级管理员', roleKey: 'admin', dataScope: '1', status: '2', menuIds: [1, 2], userCount: 1 },
  { roleId: 2, roleName: '运营管理员', roleKey: 'ops', dataScope: '5', status: '2', menuIds: [1], userCount: 3 },
  { roleId: 3, roleName: '供应商', roleKey: 'nasub_portal', dataScope: '5', status: '2', menuIds: [2], userCount: 5 },
  { roleId: 4, roleName: '子账户', roleKey: 'nasub_portal_sub', dataScope: '5', status: '2', menuIds: [], userCount: 2 }
]
const wrappers: ReturnType<typeof mount>[] = []
function render() {
  const wrapper = mount(Roles, {
    global: {
      plugins: [ElementPlus],
      directives: { permisaction: {}, loading: {}},
      stubs: {
        teleport: true,
        'el-select': { props: ['modelValue', 'disabled'], emits: ['update:modelValue'], template: '<select :value="modelValue" :disabled="disabled" @change="$emit(\'update:modelValue\', $event.target.value)"><slot /></select>' },
        'el-option': { props: ['value', 'label'], template: '<option :value="value">{{ label }}</option>' }
      }
    }
  })
  wrappers.push(wrapper)
  return wrapper
}
function roleButton(wrapper: ReturnType<typeof mount>, name: string) {
  return wrapper.findAll('.role-card').find(button => button.get('strong').text() === name)!
}
function action(wrapper: ReturnType<typeof mount>, text: string) {
  return wrapper.findAll('.permission-actions button').find(button => button.text() === text)!
}
beforeEach(async() => {
  vi.clearAllMocks()
  await setLocale('zh-CN')
  setActivePinia(createPinia())
  useUserStore().permisaction = ['admin:sysRole:edit']
  api.listRole.mockResolvedValue({ data: { list: roles }})
  api.getRole.mockImplementation(async(id: number) => ({ data: { ...roles.find(role => role.roleId === id) }}))
  api.roleMenuTreeselect.mockResolvedValue({ data: { menus: [{ id: 1, label: '系统管理', children: [{ id: 2, label: '用户管理', children: [] }] }] }})
  api.addRole.mockResolvedValue({ code: 200, data: 6 })
  api.updateRole.mockResolvedValue({ code: 200 })
  api.confirm.mockResolvedValue('confirm')
})
afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('role permission workspace', () => {
  it('excludes retired system pages from stale grants and the page picker', async() => {
    const pages = [
      { id: 51, menuName: 'SysMenuManage', label: '菜单管理' },
      { id: 528, menuName: 'SysApiManage', label: '接口管理' },
      { id: 9543, menuName: 'NaSubAdminAnomalies', label: '同步异常' },
      { id: 9531, menuName: 'NaSubAdminAuditLogs', label: '操作日志' }
    ]
    api.roleMenuTreeselect.mockResolvedValue({ data: { menus: pages }})
    api.listRole.mockResolvedValueOnce({ data: { list: roles.map(role => ({
      ...role, sysMenu: pages.map(page => ({ menuType: 'C', menuId: page.id, menuName: page.menuName }))
    })) }})
    const wrapper = render()
    await flushPromises()
    expect(wrapper.findAll('.page-option')).toHaveLength(1)
    expect(wrapper.get('.page-option').text()).toContain('操作日志')
    expect(roleButton(wrapper, '运营管理员').text()).toContain('1 个页面')
  })

  it('offers the relevant menu domain for each fixed role', async() => {
    api.roleMenuTreeselect.mockResolvedValue({ data: { menus: [
      { id: 9500, label: '后台总览' },
      { id: 9600, label: '供应商渠道' },
      { id: 9630, label: '供应商消费' },
      { id: 9631, label: '子账户管理' }
    ] }})
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '运营管理员').trigger('click')
    await flushPromises()
    expect(wrapper.get('.permission-pages').text()).toContain('后台总览')
    expect(wrapper.get('.permission-pages').text()).not.toContain('供应商渠道')

    await roleButton(wrapper, '供应商').trigger('click')
    await flushPromises()
    expect(wrapper.get('.permission-pages').text()).toContain('子账户管理')
    expect(wrapper.get('.permission-pages').text()).not.toContain('后台总览')

    await roleButton(wrapper, '子账户').trigger('click')
    await flushPromises()
    expect(wrapper.get('.permission-pages').text()).toContain('供应商渠道')
    expect(wrapper.get('.permission-pages').text()).not.toContain('子账户管理')
    expect(api.updateRole).not.toHaveBeenCalled()
  })
  it('opens the real four roles and shows admin read-only without changing grants', async() => {
    const wrapper = render()
    await flushPromises()
    expect(wrapper.findAll('.role-card')).toHaveLength(4)
    expect(roleButton(wrapper, '超级管理员').attributes('aria-pressed')).toBe('true')
    expect(roleButton(wrapper, '运营管理员').text()).toContain('3 人在用')
    expect(wrapper.find('.permission-panel').text()).toContain('超级管理员为系统固定角色')
    const page = wrapper.get<HTMLInputElement>('.page-option input')
    expect(page.element.checked).toBe(true)
    expect(page.element.disabled).toBe(true)
    expect(wrapper.get('.roles-header').text()).not.toContain('新建角色')
    expect(wrapper.find('.el-tree').exists()).toBe(false)
    expect(wrapper.find('.permission-actions').exists()).toBe(false)
    expect(api.updateRole).not.toHaveBeenCalled()
  })

  it('creates another custom role and opens its permission editor', async() => {
    useUserStore().roles = ['admin']
    const existing = {
      ...roles[1], roleId: 5, roleName: '质检', roleKey: 'nasub_custom_first',
      sysMenu: [{ menuType: 'M' }, { menuType: 'C' }, { menuType: 'F' }]
    }
    const created = { ...roles[1], roleId: 6, roleName: '财务审核', roleKey: 'nasub_custom_second', menuIds: [] }
    api.listRole.mockResolvedValueOnce({ data: { list: [...roles, existing] }})
      .mockResolvedValueOnce({ data: { list: [...roles, existing, created] }})
    api.getRole.mockImplementation(async(id: number) => ({ data: { ...[...roles, existing, created].find(role => role.roleId === id) }}))
    const wrapper = render()
    await flushPromises()
    await wrapper.get('.roles-header-actions button:last-child').trigger('click')
    await flushPromises()

    const dialog = wrapper.get('.el-dialog')
    const input = dialog.get('input')
    await input.setValue('   ')
    await dialog.get('form').trigger('submit')
    await flushPromises()
    expect(api.addRole).not.toHaveBeenCalled()
    await vi.waitFor(() => expect(dialog.text()).toContain('角色名称须为 1 至 40 个字符'))

    await input.setValue('长'.repeat(41))
    await dialog.get('form').trigger('submit')
    await flushPromises()
    expect(api.addRole).not.toHaveBeenCalled()

    await input.setValue('  财务审核  ')
    await dialog.get('form').trigger('submit')
    await flushPromises()
    expect(api.addRole).toHaveBeenCalledExactlyOnceWith({ roleName: '财务审核' })
    expect(roleButton(wrapper, '财务审核').attributes('aria-pressed')).toBe('true')
    expect(roleButton(wrapper, '质检').text()).toContain('1 个页面')
    expect(wrapper.get('.permission-panel__identity h3').text()).toBe('财务审核')
    expect(wrapper.findAll('.role-card')).toHaveLength(6)
    expect(api.roleMenuTreeselect).toHaveBeenLastCalledWith(6)
    expect(api.updateRole).not.toHaveBeenCalled()
  })

  it('shows custom role permissions read-only to a non-super administrator', async() => {
    useUserStore().roles = ['ops']
    useUserStore().permisaction = ['admin:sysRole:edit', 'admin:sysRole:add']
    const custom = { ...roles[1], roleId: 5, roleName: '质检', roleKey: 'nasub_custom_first' }
    api.listRole.mockResolvedValue({ data: { list: [...roles, custom] }})
    api.getRole.mockResolvedValueOnce({ data: roles[0] }).mockResolvedValueOnce({ data: custom })
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '质检').trigger('click')
    await flushPromises()

    expect(wrapper.get('.roles-header').text()).not.toContain('新建角色')
    expect(wrapper.get('select').attributes('disabled')).toBeDefined()
    expect(wrapper.get('.page-option input').attributes('disabled')).toBeDefined()
    expect(wrapper.find('.permission-actions').exists()).toBe(false)
    expect(api.roleMenuTreeselect).toHaveBeenLastCalledWith(5)
  })

  it('keeps unsaved permissions when the user cancels before creating a role', async() => {
    useUserStore().roles = ['admin']
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '运营管理员').trigger('click')
    await flushPromises()
    await wrapper.get('select').setValue('1')
    api.confirm.mockRejectedValueOnce(new Error('cancel'))
    await wrapper.get('.roles-header-actions button:last-child').trigger('click')
    await flushPromises()

    expect(wrapper.find('.el-dialog').exists()).toBe(false)
    expect(wrapper.get('.unsaved-mark').text()).toBe('有未保存的修改')
    expect(wrapper.get<HTMLSelectElement>('select').element.value).toBe('1')
    expect(api.addRole).not.toHaveBeenCalled()
    expect(api.updateRole).not.toHaveBeenCalled()
  })

  it('shows effective pages for legacy button grants, without listing buttons', async() => {
    api.getRole.mockResolvedValueOnce({ data: roles[0] })
      .mockResolvedValueOnce({ data: { ...roles[1], menuIds: [11] }})
    api.roleMenuTreeselect.mockResolvedValue({ data: { menus: [{
      id: 1, label: '系统管理', menuType: 'M', children: [
        { id: 2, label: '用户管理', menuType: 'C', children: [{ id: 11, label: '新增用户', menuType: 'F' }] },
        { id: 3, label: '操作日志', menuType: 'C' }
      ]
    }] }})
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '运营管理员').trigger('click')
    await flushPromises()

    const pages = wrapper.get('.permission-pages')
    expect(pages.text()).toContain('用户管理')
    expect(pages.text()).not.toContain('新增用户')
    expect(pages.get<HTMLInputElement>('[data-page-id="2"] input').element.checked).toBe(true)
    expect(wrapper.get('.pages-title').text()).toContain('已选 1 个页面')
    await pages.get('[data-page-id="3"] input').setValue(true)
    expect(wrapper.get('.pages-title').text()).toContain('已选 2 个页面')
    await action(wrapper, '保存权限').trigger('click')
    await flushPromises()
    const [saved] = api.updateRole.mock.calls[0]
    expect(saved.pageIds).toEqual([2, 3])
    expect(saved).not.toHaveProperty('menuIds')
  })

  it('does not turn a directory grant into a page when changing data scope', async() => {
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '运营管理员').trigger('click')
    await flushPromises()
    await wrapper.get('select').setValue('1')
    await action(wrapper, '保存权限').trigger('click')
    await flushPromises()
    expect(api.confirm).toHaveBeenCalledOnce()
    expect(api.updateRole).toHaveBeenCalledWith(expect.objectContaining({
      roleId: 2, roleKey: 'ops', status: '2', dataScope: '1', pageIds: []
    }), 2)
    expect(action(wrapper, '保存权限').attributes('disabled')).toBeDefined()
  })

  it('ignores the slower previous role request after switching', async() => {
    let finishOps!: (value: unknown) => void
    api.getRole.mockImplementation((id: number) => id === 2
      ? new Promise(resolve => { finishOps = resolve })
      : Promise.resolve({ data: { ...roles.find(role => role.roleId === id) }}))
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '运营管理员').trigger('click')
    await flushPromises()
    await roleButton(wrapper, '供应商').trigger('click')
    await flushPromises()
    finishOps({ data: roles[1] })
    await flushPromises()
    expect(wrapper.get('.permission-panel__identity h3').text()).toBe('供应商')
    expect(roleButton(wrapper, '供应商').attributes('aria-pressed')).toBe('true')
    expect(api.updateRole).not.toHaveBeenCalled()
  })

  it('clears the previous page list if the next detail request fails', async() => {
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '运营管理员').trigger('click')
    await flushPromises()
    expect(wrapper.find('.permission-pages').exists()).toBe(true)
    api.getRole.mockRejectedValueOnce(new Error('offline'))
    await roleButton(wrapper, '供应商').trigger('click')
    await flushPromises()
    expect(wrapper.find('.permission-pages').exists()).toBe(false)
    expect(wrapper.get('.permission-panel').text()).toContain('该角色权限加载失败')
    expect(wrapper.find('.permission-actions').exists()).toBe(false)
  })

  it('saves only visible page ids when selecting a whole section', async() => {
    api.roleMenuTreeselect.mockResolvedValue({ data: { menus: [
      { id: 9600, label: '渠道管理', children: [{ id: 9601, label: '我的渠道' }] }
    ] }})
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '子账户').trigger('click')
    await flushPromises()
    await wrapper.get('.page-group header .el-checkbox input').setValue(true)
    await action(wrapper, '保存权限').trigger('click')
    await flushPromises()
    expect(api.updateRole).toHaveBeenCalledWith(expect.objectContaining({ pageIds: [9601] }), 4)
  })
  it('keeps dashboard independent and limits bulk selection to matching visible pages', async() => {
    api.roleMenuTreeselect.mockResolvedValue({ data: { menus: [{
      id: 9500, label: '总览与账户', menuType: 'M', children: [
        { id: 3, label: '旧账户', menuType: 'C', visible: '1' },
        { id: 4, label: '子账户管理', sort: 5, menuType: 'C' },
        { id: 5, label: '供应商管理', sort: 2, menuType: 'C', children: [{ id: 6, label: '修改', menuType: 'F' }] }
      ]
    }] }})
    const wrapper = render()
    await flushPromises()
    await roleButton(wrapper, '运营管理员').trigger('click')
    await flushPromises()
    expect(wrapper.findAll('.page-option').map(row => row.text())).toEqual(['控制台', '供应商管理', '子账户管理'])
    await wrapper.get('.page-search input').setValue('供应商')
    await wrapper.get('.page-group header input').setValue(true)
    await wrapper.get('.page-search input').setValue('')
    expect(wrapper.get('.pages-title').text()).toContain('已选 1 个页面')
    expect(wrapper.get<HTMLInputElement>('[data-page-id="9500"] input').element.checked).toBe(false)
    await action(wrapper, '保存权限').trigger('click')
    await flushPromises()
    expect(api.updateRole).toHaveBeenCalledWith(expect.objectContaining({ pageIds: [5] }), 2)
    await wrapper.get('[data-page-id="5"] input').setValue(false)
    await action(wrapper, '放弃修改').trigger('click')
    expect(wrapper.get<HTMLInputElement>('[data-page-id="5"] input').element.checked).toBe(true)
  })
})
