<template>
  <section v-if="tasks.length || error || refreshFailed" class="upload-tasks" :aria-label="t('nasub.upload.tasksTitle')">
    <h2>{{ t('nasub.upload.tasksTitle') }}</h2>
    <p v-if="error" class="task-error" role="alert">{{ error }}</p>
    <p v-if="refreshFailed" class="task-notice" role="status">
      {{ t('nasub.upload.tasksUnavailable') }}
      <el-button link type="primary" @click="emit('refresh')">{{ t('common.refresh') }}</el-button>
    </p>
    <div v-if="tasks.length" class="table-scroll">
      <table class="task-list" :aria-label="t('nasub.upload.tasksTitle')">
        <colgroup>
          <col>
          <col class="format-column">
          <col class="count-column">
          <col class="time-column">
          <col class="state-column">
        </colgroup>
        <thead>
          <tr>
            <th scope="col">{{ t('nasub.upload.label') }}</th>
            <th scope="col">{{ t('nasub.upload.keyFormat') }}</th>
            <th scope="col" class="center">{{ t('nasub.supplies.viewKeys') }}</th>
            <th scope="col">{{ t('nasub.upload.submittedAt') }}</th>
            <th scope="col" class="center">{{ t('nasub.channels.status') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="{ task, state } in rows" :key="task.request_id" class="upload-task">
            <th scope="row" class="task-name">{{ task.result?.label || task.label || t('nasub.upload.autoName') }}</th>
            <td>{{ categoryName(task) }}</td>
            <td class="center numeric">{{ task.key_count }}</td>
            <td class="numeric">
              <time v-if="task.submitted_at" :datetime="task.submitted_at">
                <DateCell :value="task.submitted_at" pattern="{y}-{m}-{d} {h}:{i}:{s}" />
              </time>
              <span v-else>—</span>
            </td>
            <td class="center">
              <span class="task-state" :class="state" role="status">
                <i aria-hidden="true" />{{ t('nasub.upload.taskState.' + state) }}
              </span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DateCell from '@/components/DateCell/index.vue'
import type { ChannelUploadTask } from '@/api/nasub'

const props = defineProps<{
  tasks: ChannelUploadTask[]
  categories: Record<string, string>
  error: string
  refreshFailed: boolean
}>()
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
const categoryName = (task: ChannelUploadTask) =>
  props.categories[task.category_code] || task.category_code || '—'
function taskState(task: ChannelUploadTask) {
  if (task.status === 'failed' && task.precheck_failed) return 'precheckFailed'
  if (task.status === 'succeeded' && task.result?.matches?.some(match => !match.ok)) return 'partial'
  return task.status
}
const rows = computed(() => props.tasks.map(task => ({ task, state: taskState(task) })))
</script>

<style scoped>
.upload-tasks {
  margin-top: 16px;
  padding: 18px 24px;
  color: var(--el-text-color-primary);
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--ga-radius);
}
h2 { margin: 0; font-size: 16px; font-weight: 600; }
.table-scroll {
  margin-top: 12px;
  overflow-x: auto;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 6px;
}
.task-list {
  width: 100%;
  min-width: 660px;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 13px;
  line-height: 1.5;
  color: var(--el-text-color-regular);
}
.format-column { width: 14%; }
.count-column { width: 88px; }
.time-column { width: 166px; }
.state-column { width: 156px; }
.task-list th, .task-list td {
  padding: 10px 12px;
  text-align: start;
  vertical-align: middle;
  overflow-wrap: anywhere;
}
.task-list thead th {
  background: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
  font-weight: 500;
}
.upload-task > * { border-top: 1px solid var(--el-border-color-lighter); }
.task-name { font-weight: 500; color: var(--el-text-color-primary); }
.task-list .center { text-align: center; }
.numeric { white-space: nowrap; font-variant-numeric: tabular-nums; }
.task-state {
  display: inline-flex; align-items: center; gap: 6px; max-width: 100%; box-sizing: border-box; vertical-align: middle;
  padding: 2px 8px; border-radius: 5px; font-size: 12px; line-height: 1.6;
  background: var(--el-fill-color-light); color: var(--el-text-color-regular);
}
.task-state i { flex: none; width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.running { background: var(--el-color-primary-light-9); color: var(--el-color-primary); }
.succeeded { background: var(--el-color-success-light-9); color: var(--el-color-success-dark-2); }
.partial { background: var(--el-color-warning-light-9); color: var(--el-color-warning-dark-2); }
.failed, .precheckFailed { background: var(--el-color-danger-light-9); color: var(--el-color-danger); }
.task-error { color: var(--el-color-danger); overflow-wrap: anywhere; }
.task-notice, .upload-tasks > .task-error { margin: 8px 0 0; font-size: 13px; }
@media (max-width: 600px) { .upload-tasks { padding: 16px; } }
</style>
