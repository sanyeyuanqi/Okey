<template>
  <div class="picker">
    <div :id="platformLabelId" class="picker-label">{{ $t('nasub.upload.platformPicker') }}</div>
    <div class="type-grid" role="group" :aria-labelledby="platformLabelId">
      <button
        v-for="platform in platforms"
        :key="platform.id"
        type="button"
        class="type-card"
        :style="{ '--category-accent': accents[platform.code] }"
        :aria-label="platform.name"
        :aria-pressed="platform.id === selectedPlatform?.id"
        @click="emit('selectPlatform', platform)"
      >
        <span class="type-avatar" aria-hidden="true">{{ platform.name.charAt(0).toUpperCase() }}</span>
        <span class="type-name">{{ platform.name }}</span>
      </button>
    </div>
    <div
      v-if="selectedPlatform?.categories.length"
      class="format-field"
      role="group"
      :aria-labelledby="formatLabelId"
      :style="{ '--category-accent': accents[selectedPlatform.code] }"
    >
      <span :id="formatLabelId" class="picker-label">{{ $t('nasub.upload.keyType') }}</span>
      <div class="category-options">
        <button
          v-for="category in selectedPlatform.categories"
          :key="category.code"
          type="button"
          class="category-option"
          :aria-label="category.name"
          :aria-describedby="notReceiving(category) ? statusId(category.code) : undefined"
          :aria-pressed="category.code === categoryCode"
          @click="emit('update:categoryCode', category.code)"
        >
          <span class="format-text">
            {{ category.name }}
            <small v-if="notReceiving(category)" :id="statusId(category.code)">{{ $t('nasub.upload.categoryNotReceiving') }}</small>
          </span>
          <span class="format-marker" aria-hidden="true">
            <el-icon v-if="category.code === categoryCode"><Check /></el-icon>
          </span>
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useId } from 'vue'
import { Check } from '@element-plus/icons-vue'
import type { UploadPlatform } from '@/api/nasub'

const props = defineProps<{
  platforms: UploadPlatform[]
  selectedPlatform?: UploadPlatform
  categoryCode: string
  availableTypes: Set<number>
  receiving: boolean
}>()

const emit = defineEmits<{
  selectPlatform: [platform: UploadPlatform]
  'update:categoryCode': [value: string]
}>()

const pickerId = useId()
const platformLabelId = `${pickerId}-platform-label`
const formatLabelId = `${pickerId}-format-label`
const statusId = (code: string) => `${pickerId}-${code}`
function notReceiving(category: UploadPlatform['categories'][number]) {
  return props.receiving && !(category.upload_supported && props.availableTypes.has(category.channel_type ?? 0))
}

const accents: Record<string, string> = {
  aws: '#ff9900', anthropic: '#d97757', openai: '#10a37f', azure: '#0078d4',
  google: '#4285f4', openrouter: '#6467f2', vercel: '#232323'
}
</script>

<style scoped lang="scss">
.picker {
  --category-accent: var(--ga-brand);
  width: 100%;
  min-width: 0;
  container-type: inline-size;
}

.picker-label {
  margin-bottom: 8px;
  color: var(--ga-text-1);
  font-size: 13px;
  font-weight: 600;
}

.type-grid {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 10px;
}

.type-card {
  box-sizing: border-box;
  min-width: 0;
  margin: 0;
  border: 1px solid var(--ga-border);
  background: var(--ga-bg-container);
  font: inherit;
  cursor: pointer;
  transition: border-color .18s ease, box-shadow .18s ease, background-color .18s ease;
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 12px 6px 10px;
  border-radius: 14px;
  box-shadow: 0 1px 3px rgb(0 0 0 / 5%);
  text-align: center;

  &:hover, &[aria-pressed='true'] { border-color: var(--category-accent); }
  &[aria-pressed='true'] {
    background: linear-gradient(140deg, color-mix(in srgb, var(--category-accent) 11%, var(--ga-bg-container)), var(--ga-bg-container) 85%);
    box-shadow: 0 4px 14px color-mix(in srgb, var(--category-accent) 18%, transparent);
  }
  &[aria-pressed='true'] .type-name { color: color-mix(in srgb, var(--category-accent) 55%, var(--ga-text-1)); }
}

.type-avatar {
  display: grid;
  width: 36px;
  height: 36px;
  margin-bottom: 7px;
  place-items: center;
  border-radius: 11px;
  background: linear-gradient(135deg, color-mix(in srgb, var(--category-accent) 86%, #18222c), var(--category-accent));
  box-shadow: inset 0 -2px 6px rgb(0 0 0 / 12%), 0 2px 6px color-mix(in srgb, var(--category-accent) 25%, transparent);
  color: #fff;
  font-size: 16px;
  font-weight: 700;
  line-height: 1;
}

.type-name {
  max-width: 100%;
  overflow-wrap: anywhere;
  color: var(--ga-text-1);
  font-size: 13px;
  font-weight: 600;
  line-height: 1.3;
}

.format-field {
  --format-ink: color-mix(in srgb, var(--category-accent) 48%, var(--ga-text-1));
  display: grid;
  gap: 8px;
  margin-top: 16px;

  .picker-label { margin: 0; }
  small { color: var(--ga-text-2); font-size: 12px; font-weight: 400; }
}
.category-options {
  display: flex;
  flex-wrap: wrap;
  min-width: 0;
  gap: 8px;
}
.category-option {
  display: inline-grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  box-sizing: border-box;
  min-width: 0;
  max-width: 100%;
  min-height: 44px;
  padding: 9px 12px;
  border: 1px solid var(--ga-border);
  border-radius: 8px;
  background: var(--ga-bg-container);
  color: var(--ga-text-2);
  font: inherit;
  font-size: 13px;
  line-height: 1.45;
  text-align: start;
  cursor: pointer;

  &:hover { border-color: var(--format-ink); }
  &[aria-pressed='true'] {
    border-color: color-mix(in srgb, var(--format-ink) 70%, var(--ga-bg-container));
    background: color-mix(in srgb, var(--category-accent) 9%, var(--ga-bg-container));
    color: var(--format-ink);
    font-weight: 600;

    .format-marker {
      border-color: var(--format-ink);
      background: var(--format-ink);
      color: var(--ga-bg-container);
    }
  }
}
.format-text {
  min-width: 0;
  overflow-wrap: anywhere;

  small { display: block; }
}
.format-marker {
  display: grid;
  place-items: center;
  box-sizing: border-box;
  width: 17px;
  height: 17px;
  border: 1px solid var(--ga-border);
  border-radius: 50%;
  font-size: 13px;
}
.type-card:focus-visible, .category-option:focus-visible { outline: 2px solid var(--ga-brand); outline-offset: 2px; }

@container (max-width: 450px) {
  .type-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 8px; }
  .type-card { padding: 10px 5px 8px; }
  .type-avatar { width: 30px; height: 30px; font-size: 14px; }
}

@media (prefers-reduced-motion: reduce) {
  .type-card { transition: none; }
}
</style>
