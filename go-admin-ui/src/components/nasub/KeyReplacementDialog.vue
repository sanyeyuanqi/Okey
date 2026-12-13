<template>
  <el-dialog
    :model-value="true"
    :title="t('nasub.keys.replace')"
    width="min(520px, 94vw)"
    append-to-body
    :close-on-click-modal="false"
    :close-on-press-escape="!saving"
    :show-close="!saving"
    @close="close"
  >
    <p class="target">#{{ channel.id }} · {{ channel.name }}</p>
    <el-alert :closable="false" type="warning" show-icon :title="t('nasub.keys.replaceHint')" />
    <el-input
      v-model="value"
      class="key-input"
      type="textarea"
      :rows="5"
      :aria-label="t('nasub.keys.newKey')"
      :placeholder="t('nasub.keys.newKey')"
      autocomplete="off"
      :spellcheck="false"
      :disabled="saving"
    />
    <template #footer>
      <el-button :disabled="saving" @click="close">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="!value.trim()" @click="save">{{ t('nasub.keys.confirmReplace') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { onDeactivated, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { setChannelKey, type ChannelItem } from '@/api/nasub'
import { normalizeVertexUpload, scanKeys } from '@/constants/channelKeyMode'

const props = defineProps<{ channel: ChannelItem }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const value = ref('')
const saving = ref(false)

function close() {
  value.value = ''
  emit('close')
}
onDeactivated(close)

async function save() {
  if (saving.value || !value.value.trim()) return
  const { id, type, spec_mode: mode } = props.channel
  let key = value.value.trim()
  if ((type === 41 || type === 10041) && (key.startsWith('{') || key.startsWith('['))) key = normalizeVertexUpload(key)
  if (mode !== 'multi_to_single' && scanKeys(key).count > 1) {
    ElMessage.warning(t('nasub.keys.singleKey'))
    return
  }
  saving.value = true
  try {
    // Omit models, extra and relay settings so replacement preserves the channel configuration.
    const { data } = await setChannelKey(id, key, undefined)
    if (data?.pending_pools?.length) ElMessage.warning(t('nasub.keys.replacePending', { count: data.pending_pools.length }))
    else ElMessage.success(t('nasub.channels.keyOk'))
    emit('saved')
    close()
  } catch { /* Keep the dialog open for correction. The API interceptor reports the error. */ } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.target { margin: 0 0 12px; overflow-wrap: anywhere; font-weight: 600; }
.key-input { margin-top: 14px; }
</style>
