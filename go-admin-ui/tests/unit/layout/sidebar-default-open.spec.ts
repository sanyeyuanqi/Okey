import { describe, it, expect } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import { createPinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import Sidebar from '@/layout/components/Sidebar/index.vue'
import { useAppStore } from '@/stores/app'
import { usePermissionStore } from '@/stores/permission'

const routes = [
  {
    path: '/',
    children: [{ path: 'dashboard', name: 'Dashboard', meta: { titleKey: 'route.dashboard' }}]
  },
  {
    path: '/admin',
    meta: { title: '系统管理', menuGroup: true },
    children: [
      { path: 'sys-user', meta: { title: '用户管理' }, children: [] },
      {
        path: 'settings',
        meta: { title: '配置', menuGroup: true },
        children: [
          { path: 'models', meta: { title: '模型配置' }},
          { path: '/audit', meta: { title: '审计日志' }},
          { path: '/hidden', meta: { title: '隐藏项目' }, hidden: true }
        ]
      }
    ]
  },
  {
    path: '/empty',
    meta: { title: '空目录', menuGroup: true },
    children: []
  }
]

async function mountSidebar() {
  const pinia = createPinia()
  usePermissionStore(pinia).setSidebarRouters(routes as never)
  const app = useAppStore(pinia)
  app.sidebar.opened = true
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{
      path: '/:pathMatch(.*)*',
      component: { template: '<div />' }
    }, {
      path: '/user-details',
      component: { template: '<div />' },
      meta: { activeMenu: '/admin/sys-user' }
    }]
  })
  await router.push('/user-details')
  const wrapper = mount(Sidebar, {
    global: { plugins: [ElementPlus, pinia, router], stubs: { SvgIcon: true }}
  })
  return { wrapper, app, router }
}

describe('grouped sidebar', () => {
  it('renders non-interactive headings and visible links, including nested groups', async() => {
    const { wrapper, router } = await mountSidebar()
    expect(wrapper.findAll('.el-menu-item-group__title').map(heading => heading.text()))
      .toEqual(['概览', '系统管理', '配置'])
    expect(wrapper.findAll('[role="menuitem"]').map(item => item.attributes('aria-label')))
      .toEqual(['控制台', '用户管理', '模型配置', '审计日志'])
    expect(wrapper.get('[aria-current="page"]').text()).toBe('用户管理')
    await wrapper.get('[aria-label="模型配置"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/admin/settings/models')
    await wrapper.get('[aria-label="审计日志"]').trigger('keydown.enter')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/audit')
    wrapper.unmount()
  })

  it('retains the menu items after collapsing and expanding the desktop sidebar', async() => {
    const { wrapper, app } = await mountSidebar()
    app.toggleSideBar()
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.el-menu--collapse').exists()).toBe(true)
    expect(wrapper.findAll('.el-menu-tooltip__trigger')).toHaveLength(4)

    app.toggleSideBar()
    await wrapper.vm.$nextTick()
    expect(wrapper.find('.el-menu--collapse').exists()).toBe(false)
    expect(wrapper.get('[aria-label="审计日志"]').text()).toBe('审计日志')
    wrapper.unmount()
  })

  it('keeps the mobile drawer out of the tab order while closed', async() => {
    const { wrapper, app } = await mountSidebar()
    app.toggleDevice('mobile')
    app.closeSideBar({ withoutAnimation: true })
    await wrapper.vm.$nextTick()
    expect(wrapper.attributes('inert')).toBeDefined()
    expect(wrapper.find('.el-menu--collapse').exists()).toBe(false)
    app.toggleSideBar()
    await wrapper.vm.$nextTick()
    expect(wrapper.attributes('inert')).toBeUndefined()
    wrapper.unmount()
  })
})
