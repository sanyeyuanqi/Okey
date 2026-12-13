import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick } from 'vue'
import ThemePicker from '@/components/ThemePicker/index.vue'
import { useSettingsStore } from '@/stores/settings'
import { setLocale } from '@/lang'

const wrappers: ReturnType<typeof mount>[] = []

function renderTheme(color: string) {
  const settings = useSettingsStore()
  settings.changeSetting({ key: 'theme', value: color })
  const wrapper = mount(ThemePicker, {
    attrs: { id: 'theme-color' },
    props: { onChange: (value: string) => settings.changeSetting({ key: 'theme', value }) },
    global: {
      stubs: {
        ElPopover: { template: '<div><slot name="reference" /><slot /></div>' }
      }
    }
  })
  wrappers.push(wrapper)
  return { wrapper, settings }
}

beforeEach(async() => {
  await setLocale('zh-CN')
  setActivePinia(createPinia())
  document.documentElement.style.cssText = ''
})

afterEach(() => wrappers.splice(0).forEach(wrapper => wrapper.unmount()))

describe('preset theme picker', () => {
  it('replaces an old custom colour with a truthful selected default', async() => {
    const { wrapper, settings } = renderTheme('#123456')
    await nextTick()

    expect(settings.theme.toLowerCase()).toBe('#1d4e89')
    expect(wrapper.get('button[aria-label="深海墨蓝"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.findAll('button[aria-pressed="true"]')).toHaveLength(1)
    expect(document.documentElement.style.getPropertyValue('--el-color-primary').toLowerCase()).toBe('#1d4e89')
    expect(wrapper.get('#theme-color').element.tagName).toBe('BUTTON')
  })

  it('retains a current preset when opening the picker', async() => {
    const { wrapper, settings } = renderTheme('#5b47d6')
    await nextTick()

    expect(settings.theme.toLowerCase()).toBe('#5b47d6')
    expect(wrapper.get('button[aria-label="极光紫"]').attributes('aria-pressed')).toBe('true')
    expect(document.documentElement.style.getPropertyValue('--ga-brand').toLowerCase()).toBe('#5b47d6')
  })

  it('applies a chosen colour, updates its check, and follows later store updates', async() => {
    const { wrapper, settings } = renderTheme('#1D4E89')
    await wrapper.get('button[aria-label="松石青"]').trigger('click')

    expect(settings.theme.toLowerCase()).toBe('#0f7c7a')
    expect(wrapper.emitted('change')?.at(-1)).toEqual(['#0F7C7A'])
    expect(document.documentElement.style.getPropertyValue('--el-color-primary').toLowerCase()).toBe('#0f7c7a')
    expect(document.documentElement.style.getPropertyValue('--ga-brand').toLowerCase()).toBe('#0f7c7a')
    expect(wrapper.get('button[aria-label="松石青"]').attributes('aria-pressed')).toBe('true')

    settings.changeSetting({ key: 'theme', value: '#B7791F' })
    await nextTick()
    expect(wrapper.get('button[aria-label="琥珀金"]').attributes('aria-pressed')).toBe('true')
    expect(wrapper.get('button[aria-label="松石青"]').attributes('aria-pressed')).toBe('false')
  })
})
