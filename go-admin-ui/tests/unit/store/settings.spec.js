import { setActivePinia, createPinia } from 'pinia'
import { useSettingsStore } from '@/stores/settings'
import defaultSettings from '@/settings'

/**
 * Shared layout preferences and their guarded update API.
 */
describe('stores/settings', () => {
  let store

  beforeEach(() => {
    setActivePinia(createPinia())
    store = useSettingsStore()
  })

  it('seeds its state from src/settings.js', () => {
    expect(store.tagsView).toBe(defaultSettings.tagsView)
    expect(store.fixedHeader).toBe(defaultSettings.fixedHeader)
    expect(store.themeStyle).toBe(defaultSettings.themeStyle)
  })

  it('updates a known setting', () => {
    store.changeSetting({ key: 'fixedHeader', value: false })

    expect(store.fixedHeader).toBe(false)
  })

  /**
   * changeSetting is guarded by hasOwnProperty, so unknown keys are dropped
   * instead of extending the state, keeping layout preferences a closed set.
   */
  it('ignores keys that do not already exist on the state', () => {
    store.changeSetting({ key: 'notARealSetting', value: 1 })

    expect(store.notARealSetting).toBeUndefined()
  })

  it('updates supported layout preferences', () => {
    for (const key of ['theme', 'sidebarLogo', 'themeStyle']) {
      store.changeSetting({ key, value: 'changed' })
      expect(store[key]).toBe('changed')
    }
  })
})
