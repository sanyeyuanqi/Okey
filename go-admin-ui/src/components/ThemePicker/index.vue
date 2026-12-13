<template>
  <div class="theme-picker">
    <el-popover
      v-model:visible="visible"
      :width="360"
      placement="bottom-end"
      trigger="click"
      popper-class="theme-picker-dropdown"
      :show-arrow="false"
    >
      <template #reference>
        <button
          :aria-label="t('layout.themeColor')"
          v-bind="attrs"
          type="button"
          class="theme-picker-trigger"
          :aria-expanded="visible"
        >
          <i class="ri-palette-line" aria-hidden="true" />
        </button>
      </template>
      <div class="theme-palette" role="group" :aria-label="t('layout.themePaletteTitle')">
        <div class="theme-palette-title">{{ t('layout.themePaletteTitle') }}</div>
        <div class="theme-preset-options">
          <button
            v-for="preset in presets"
            :key="preset.key"
            type="button"
            class="theme-preset-option"
            :aria-label="t(`layout.themePresets.${preset.key}`)"
            :aria-pressed="currentColor === preset.color"
            :style="{ '--theme-preset-color': preset.color }"
            @click="selectPreset(preset.color)"
          >
            <span class="theme-preset-swatch">
              <i v-if="currentColor === preset.color" class="ri-check-line" aria-hidden="true" />
            </span>
            <span class="theme-preset-label">{{ t(`layout.themePresets.${preset.key}`) }}</span>
          </button>
        </div>
      </div>
    </el-popover>
  </div>
</template>

<script setup lang="ts">
import { ref, useAttrs, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useSettingsStore } from '@/stores/settings'
import { applyThemeColor } from '@/utils/theme-color'

defineOptions({ name: 'ThemePickerComponent', inheritAttrs: false })

const emit = defineEmits<{ change: [value: string] }>()
const attrs = useAttrs()
const { t } = useI18n()
const settings = useSettingsStore()
const visible = ref(false)
const presets = [
  { key: 'ocean', color: '#1D4E89' },
  { key: 'teal', color: '#0F7C7A' },
  { key: 'amber', color: '#B7791F' },
  { key: 'violet', color: '#5B47D6' },
  { key: 'charcoal', color: '#2B3445' }
] as const
const currentColor = ref<string>(presets[0].color)

watch(() => settings.theme, (color) => {
  const preset = presets.find(item => item.color.toLowerCase() === color?.toLowerCase())
  currentColor.value = (preset ?? presets[0]).color
  applyThemeColor(currentColor.value)
  if (!preset) emit('change', currentColor.value)
}, { immediate: true })

function selectPreset(color: string) {
  currentColor.value = color
  applyThemeColor(color)
  emit('change', color)
}
</script>

<style lang="scss">
.theme-picker {
  display: flex;
  width: 100%;
  height: 100%;
  align-items: center;
  justify-content: center;
  border-radius: inherit;
}

.theme-picker-trigger {
  display: inline-flex;
  width: 100%;
  height: 100%;
  padding: 0;
  align-items: center;
  justify-content: center;
  color: inherit;
  font-size: 19px;
  line-height: 1;
  background: transparent;
  border: 0;
  border-radius: inherit;
  cursor: pointer;

  &:focus-visible {
    outline: 2px solid var(--el-color-primary);
    outline-offset: 2px;
  }
}

.theme-picker-dropdown.el-popover.el-popper {
  max-width: calc(100vw - 24px);
  padding: 18px 14px 16px;
  background: var(--el-bg-color-overlay, #fff);
  border: 1px solid var(--el-border-color-extra-light, #edf0f4);
  border-radius: 14px;
  box-shadow: 0 8px 32px rgb(15 23 42 / 12%), 0 2px 8px rgb(15 23 42 / 5%);
  box-sizing: border-box;
}

.theme-palette-title {
  margin: 0 2px 18px;
  color: var(--el-text-color-primary);
  font-size: 14px;
  font-weight: 600;
  line-height: 20px;
}

.theme-preset-options {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 4px;
}

.theme-preset-option {
  display: flex;
  min-width: 0;
  padding: 7px 0 5px;
  align-items: center;
  flex-direction: column;
  color: var(--el-text-color-regular);
  font: inherit;
  background: transparent;
  border: 0;
  border-radius: 8px;
  cursor: pointer;

  &:hover {
    background: var(--el-fill-color-light);
  }

  &:focus-visible {
    outline: 2px solid var(--theme-preset-color);
    outline-offset: 1px;
  }

  &[aria-pressed='true'] {
    color: var(--el-text-color-primary);

    .theme-preset-swatch::after {
      position: absolute;
      inset: -5px;
      border: 2px solid var(--theme-preset-color);
      border-radius: 50%;
      content: '';
    }

    .theme-preset-label {
      font-weight: 600;
    }
  }
}

.theme-preset-swatch {
  position: relative;
  display: inline-flex;
  width: 32px;
  height: 32px;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  color: #fff;
  font-size: 20px;
  line-height: 1;
  background: var(--theme-preset-color);
  border-radius: 50%;
}

.theme-preset-label {
  margin-top: 12px;
  font-size: 12px;
  line-height: 18px;
  text-align: center;
}
</style>
