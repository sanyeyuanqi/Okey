<template>
  <section class="direct-test">
    <el-alert type="info" :title="$t('nasub.channels.testDirectNote')" :closable="false" show-icon />
    <el-input
      v-model="content"
      :maxlength="4096"
      :aria-label="$t('nasub.channels.testDirectContent')"
      :placeholder="$t('nasub.channels.testDirectContentPh')"
    />
    <div class="direct-controls">
      <el-select
        v-model="model"
        filterable
        :aria-label="$t('nasub.channels.testModelsTitle')"
        :placeholder="$t('nasub.channels.testModelsTitle')"
      >
        <el-option v-for="name in models" :key="name" :label="name" :value="name" />
      </el-select>
      <el-button type="primary" :loading="pending" :disabled="!model || pending" @click="run">
        {{ $t('nasub.channels.testDirectAction') }}
      </el-button>
    </div>
    <div role="status" aria-live="polite" class="direct-result">
      <span v-if="pending">{{ $t('nasub.channels.testTesting') }}</span>
      <template v-else-if="outcome">
        <el-tag :type="statuses[outcome.status].type">
          {{ $t(statuses[outcome.status].label) }}
        </el-tag>
        <span>{{ outcome.model }}</span>
        <span v-if="outcome.secs > 0">{{ $t('nasub.channels.testDirectElapsed', { time: elapsed }) }}</span>
        <p v-if="outcome.msg">{{ outcome.msg }}</p>
      </template>
      <template v-else-if="requestError">
        <el-tag type="warning">{{ $t('nasub.channels.testDirectUnavailable') }}</el-tag>
        <span>{{ $t('nasub.channels.testDirectRequestError') }}</span>
      </template>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { testChannelDirect, type ChannelDirectTestResult } from '@/api/nasub'

const props = defineProps<{ channelId: number; models: string[] }>()
const statuses = {
  success: { type: 'success', label: 'nasub.channels.testOk' },
  failed: { type: 'danger', label: 'nasub.channels.testFail' },
  unavailable: { type: 'warning', label: 'nasub.channels.testDirectUnavailable' }
} as const
const model = ref('')
const content = ref('')
const outcome = ref<ChannelDirectTestResult | null>(null)
const requestError = ref(false)
const pending = ref(false)
let active: AbortController | undefined

const elapsed = computed(() => {
  const secs = outcome.value?.secs || 0
  return secs < 1 ? `${Math.round(secs * 1000)}ms` : `${secs.toFixed(2)}s`
})

function clearResult() {
  active?.abort()
  active = undefined
  pending.value = false
  outcome.value = null
  requestError.value = false
}

watch(() => props.models, names => {
  if (!names.includes(model.value)) model.value = names[0] || ''
}, { immediate: true })
watch([model, content], clearResult, { flush: 'sync' })
onBeforeUnmount(clearResult)

async function run() {
  if (!model.value || pending.value) return
  const request = new AbortController()
  active = request
  pending.value = true
  requestError.value = false
  outcome.value = null
  try {
    const res = await testChannelDirect(props.channelId, model.value, content.value.trim(), request.signal)
    if (active !== request) return
    const rows = res.data?.results
    const row = rows?.[0]
    if (rows?.length === 1 && row?.model === model.value && Object.hasOwn(statuses, row.status)) {
      outcome.value = row
    } else {
      requestError.value = true
    }
  } catch {
    if (active === request) requestError.value = true
  } finally {
    if (active === request) {
      active = undefined
      pending.value = false
    }
  }
}
</script>

<style scoped>
.direct-test {
  display: grid;
  gap: 12px;
}

.direct-controls, .direct-result {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
}

.direct-controls .el-select {
  width: min(100%, 360px);
}

.direct-result {
  font-size: 14px;
  overflow-wrap: anywhere;
}

.direct-result:empty { display: none; }

.direct-result p {
  width: 100%;
  margin: 0;
}
</style>
