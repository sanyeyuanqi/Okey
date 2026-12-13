<template>
  <div>
    <div class="entry-mode">
      <span>{{ t('nasub.upload.jsonEntryMode') }}</span>
      <el-segmented
        :model-value="entry"
        :options="entryOptions"
        :aria-label="t('nasub.upload.jsonEntryMode')"
        @update:model-value="setEntry"
      />
    </div>

    <template v-if="entry === 'file'">
      <input ref="picker" type="file" accept=".json,application/json" :multiple="!single" hidden @change="pickFiles">
      <button
        type="button"
        class="json-drop"
        :class="{ 'is-dragging': dragging }"
        :aria-label="t('nasub.upload.jsonDropTitle')"
        :aria-describedby="hintId"
        @click="picker?.click()"
        @dragover.prevent="dragging = true"
        @dragleave="dragging = false"
        @drop.prevent="dropFiles"
      >
        <el-icon :size="40" aria-hidden="true"><MessageBox /></el-icon>
        <span class="drop-title">{{ t('nasub.upload.jsonDropTitle') }}</span>
        <span :id="hintId" class="drop-hint">{{ t(single ? 'nasub.upload.jsonDropSingleHint' : 'nasub.upload.jsonDropBatchHint') }}</span>
      </button>
      <p v-if="error" role="alert" class="file-error">{{ error }}</p>
      <div v-if="reading || selectedFiles" class="file-status">
        <span role="status">{{ reading ? t('nasub.upload.jsonFileReading') : t('nasub.upload.jsonFileSelected', { n: selectedFiles }) }}</span>
        <el-button v-if="selectedFiles" link @click="clearFiles">{{ t('nasub.upload.jsonFileClear') }}</el-button>
      </div>
    </template>
    <el-input
      v-else
      type="textarea"
      :rows="single ? 4 : 6"
      :model-value="content"
      :aria-label="label"
      :aria-invalid="invalid"
      :placeholder="placeholder"
      @update:model-value="emit('update:content', $event)"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { MessageBox } from '@element-plus/icons-vue'
import { vertexCredentialStats } from '@/constants/channelKeyMode'

const props = defineProps<{
  content: string
  single: boolean
  label: string
  placeholder: string
  invalid?: boolean
}>()
const emit = defineEmits<{
  'update:content': [value: string]
  'reading-change': [value: boolean]
}>()
const { t } = useI18n()
const hintId = useId()
const entry = ref<'file' | 'paste'>('file')
const entryOptions = computed(() => [
  { label: t('nasub.upload.jsonEntryFile'), value: 'file' },
  { label: t('nasub.upload.jsonEntryPaste'), value: 'paste' }
])
const picker = ref<HTMLInputElement>()
const dragging = ref(false)
const error = ref('')
const reading = ref(false)
const selectedFiles = ref(0)
const maxFileBytes = 64 * 1024
const maxBatchFiles = 200
let readVersion = 0

function setReading(value: boolean) {
  if (reading.value !== value) {
    reading.value = value
    emit('reading-change', value)
  }
}

function cancelRead() {
  readVersion++
  setReading(false)
}

function clearFiles() {
  cancelRead()
  dragging.value = false
  selectedFiles.value = 0
  error.value = ''
  emit('update:content', '')
}

function setEntry(value: unknown) {
  if ((value === 'file' || value === 'paste') && value !== entry.value) {
    clearFiles()
    entry.value = value
  }
}

watch(() => props.content, content => {
  if (!content) selectedFiles.value = 0
})
onBeforeUnmount(cancelRead)

function pickFiles(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  input.value = ''
  void readFiles(files)
}

function dropFiles(event: DragEvent) {
  dragging.value = false
  void readFiles(Array.from(event.dataTransfer?.files ?? []))
}

async function readFiles(files: File[]) {
  if (!files.length) return
  const previous = props.single || reading.value ? '' : props.content
  const fileCount = (previous ? selectedFiles.value : 0) + files.length
  clearFiles()
  const version = readVersion
  const limit = props.single ? 1 : maxBatchFiles
  if (fileCount > limit) {
    error.value = t('nasub.upload.jsonFileLimit', { n: limit })
    return
  }
  if (files.some(file => file.size > maxFileBytes)) {
    error.value = t('nasub.upload.jsonFileSize')
    return
  }
  setReading(true)
  const entries = previous ? previous.split('\n') : []
  try {
    for (const file of files) {
      if (!/\.json$/i.test(file.name)) {
        error.value = t('nasub.channels.tf.keyFileBad', { name: file.name })
        return
      }
      let decoded: unknown
      try {
        const text = await file.text()
        if (version !== readVersion) return
        decoded = JSON.parse(text.trim())
      } catch {
        if (version === readVersion) error.value = t('nasub.channels.tf.keyFileBad', { name: file.name })
        return
      }
      const accounts = Array.isArray(decoded) ? decoded : [decoded]
      if (!accounts.length) {
        error.value = t('nasub.channels.tf.keyFileBad', { name: file.name })
        return
      }
      if (props.single && accounts.length !== 1) {
        error.value = t('nasub.upload.singleKeyLimit')
        return
      }
      for (const account of accounts) {
        const compact = JSON.stringify(account)
        if (vertexCredentialStats(compact, true).firstBad) {
          error.value = t('nasub.upload.vertexClaudeCredentialBad', { n: entries.length + 1 })
          return
        }
        entries.push(compact)
      }
    }
    selectedFiles.value = fileCount
    emit('update:content', entries.join('\n'))
  } finally {
    if (version === readVersion) setReading(false)
  }
}
</script>

<style lang="scss" scoped>
.entry-mode {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 8px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  .el-segmented {
    --el-segmented-item-selected-bg-color: var(--el-bg-color);
    --el-segmented-item-selected-color: var(--el-color-primary);
    max-width: 100%;
  }
  :deep(.el-segmented__item-selected) { box-shadow: var(--el-box-shadow-lighter); }
  :deep(.el-segmented__item-selected.is-focus-visible::before) { outline-color: var(--el-color-primary); }
}

.json-drop {
  display: flex;
  width: 100%;
  min-height: 172px;
  padding: 24px 16px;
  flex-direction: column;
  justify-content: center;
  align-items: center;
  gap: 10px;
  border: 1px dashed var(--el-border-color);
  border-radius: var(--el-border-radius-base);
  background: var(--el-fill-color-lighter);
  font: inherit;
  text-align: center;
  cursor: pointer;

  > * { pointer-events: none; }
  .el-icon { color: var(--el-color-primary); }
  .drop-title { color: var(--el-text-color-primary); font-size: 14px; }
  .drop-hint { color: var(--el-text-color-secondary); font-size: 12px; }

  &:hover, &:focus-visible, &.is-dragging {
    border-color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
  }
  &:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 2px; }
}

.file-error { margin: 6px 0 0; font-size: 13px; color: var(--el-color-danger); }
.file-status {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-top: 6px;
  font-size: 13px;
  color: var(--el-text-color-regular);
}
</style>
