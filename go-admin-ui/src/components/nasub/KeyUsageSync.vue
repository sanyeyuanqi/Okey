<template>
  <el-button :icon="Refresh" :loading="starting || running" :disabled="checking" @click="start">
    {{ running && job ? t('nasub.keys.syncProgress', { done: job.done_pages, total: job.pages }) : t('nasub.keys.syncUsage') }}
  </el-button>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import { getResyncStatus, startResync, type ResyncJob } from '@/api/nasub'
import { useVisiblePolling } from '@/composables/useVisiblePolling'

const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const job = ref<ResyncJob | null>(null)
const running = computed(() => job.value?.state === 'running')
const checking = ref(false)
const starting = ref(false)

async function checkProgress() {
  if (checking.value || starting.value) return
  checking.value = true
  try {
    const previous = job.value
    const { data } = await getResyncStatus()
    job.value = data.job
    if (previous?.state !== 'running' || !data.job || running.value) return
    emit('changed')
    if (data.job.state === 'failed') ElMessage.error(t('nasub.keys.syncFailed'))
    else if (data.job.failed_pages || data.job.skipped_pages) ElMessage.warning(t('nasub.keys.syncPartial'))
    else ElMessage.success(t('nasub.keys.syncDone', { count: data.job.refreshed }))
  } catch { /* The interceptor reports request errors. */ } finally {
    checking.value = false
  }
}

async function start() {
  if (starting.value || checking.value || running.value) return
  starting.value = true
  try {
    await ElMessageBox.confirm(t('nasub.keys.syncHint'), t('nasub.keys.syncUsage'), {
      confirmButtonText: t('nasub.keys.confirmSync'), cancelButtonText: t('common.cancel')
    })
    const { data } = await startResync()
    job.value = data.job
  } catch(error) {
    if (error !== 'cancel' && error !== 'close') {
      // A concurrent operator may have already started the same job.
      starting.value = false
      void checkProgress()
    }
  } finally {
    starting.value = false
  }
}

void checkProgress()
useVisiblePolling(5000, () => { if (running.value) void checkProgress() }, checkProgress)
</script>
