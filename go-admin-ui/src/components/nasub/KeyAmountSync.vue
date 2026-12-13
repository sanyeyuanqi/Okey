<template>
  <span :title="sync?.available ? undefined : t('nasub.keys.amountOff')">
    <el-button :icon="Refresh" :loading="running || starting" :disabled="!sync?.available || checking" @click="start">
      {{ t(running ? 'nasub.keys.syncing' : 'nasub.keys.amount') }}
    </el-button>
  </span>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import { amountSync, type AmountSync } from '@/api/nasub/key-management'
import { useVisiblePolling } from '@/composables/useVisiblePolling'

const sync = defineModel<AmountSync>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const running = computed(() => sync.value?.state === 'running' || sync.value?.state === 'queued')
const checking = ref(false)
const starting = ref(false)

function receive(data: AmountSync, notify: boolean) {
  sync.value = data
  if (!notify || running.value) return
  if (data.state === 'failed') ElMessage.error(t('nasub.keys.amountFailed'))
  if (data.state === 'done') ElMessage.success(t('nasub.keys.amountDone'))
  emit('changed')
}

async function check() {
  if (checking.value || starting.value) return
  checking.value = true
  try {
    const { data } = await amountSync('get')
    receive(data, running.value)
  } catch { /* The API interceptor handles request failures. */ } finally {
    checking.value = false
  }
}

async function start() {
  if (starting.value || checking.value || running.value || !sync.value?.available) return
  starting.value = true
  try {
    await ElMessageBox.confirm(t('nasub.keys.amountPrompt'), t('nasub.keys.amount'), {
      confirmButtonText: t('nasub.keys.confirmSync'), cancelButtonText: t('common.cancel')
    })
    const { data } = await amountSync('post')
    receive(data, true)
  } catch { /* User cancellation or request failure. */ } finally {
    starting.value = false
  }
}

let ticks = 0
void check()
useVisiblePolling(3000, () => { if (running.value || ++ticks % 20 === 0) void check() }, check)
</script>
