<template>
  <form v-loading="loading" class="settings-panel" @submit.prevent="save">
    <div v-if="loadFailed" class="settings-toolbar">
      <el-alert :title="t('nasub.awsRedirects.loadFailed')" type="error" :closable="false" show-icon />
      <el-button @click="load">{{ t('common.refresh') }}</el-button>
    </div>
    <template v-else-if="drafts.length">
      <div class="settings-toolbar">
        <el-alert :title="t('nasub.awsRedirects.hint')" type="info" :closable="false" show-icon />
        <el-button v-if="canEdit" native-type="submit" :type="canSave ? 'primary' : 'default'" :disabled="!canSave" :loading="saving">
          {{ t('common.save') }}
        </el-button>
      </div>
      <div class="settings-grid">
        <section v-for="draft in drafts" :key="draft.code" class="settings-card" :aria-labelledby="`redirect-title-${draft.code}`">
          <header>
            <h2 :id="`redirect-title-${draft.code}`">{{ t(`nasub.awsRegions.${draft.code}`) }}</h2>
            <code>{{ draft.code }}</code>
          </header>
          <div class="settings-body">
            <el-input
              v-model="draft.text"
              type="textarea"
              :autosize="{ minRows: 6 }"
              resize="none"
              :readonly="!canEdit"
              :disabled="saving"
              :aria-label="t('nasub.awsRedirects.forRegion', { region: t(`nasub.awsRegions.${draft.code}`) })"
              :aria-invalid="errorCodes.has(draft.code) ? 'true' : undefined"
              :aria-describedby="errorCodes.has(draft.code) ? `redirect-error-${draft.code}` : undefined"
              @input="errorCodes.delete(draft.code)"
            />
            <p v-if="errorCodes.has(draft.code)" :id="`redirect-error-${draft.code}`" role="alert" class="settings-error">
              {{ t('nasub.categoryModelMappings.invalidMapping') }}
            </p>
          </div>
        </section>
      </div>
    </template>
  </form>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { getAwsRedirects, updateAwsRedirects, type AwsRedirectBucket } from '@/api/nasub'
import { parseJsonField, sameJsonField } from '@/constants/jsonField'

const props = defineProps<{ canEdit: boolean }>()
const { t } = useI18n()
type Code = AwsRedirectBucket['code']
const drafts = ref<{ code: Code; text: string; saved: string }[]>([])
const errorCodes = ref(new Set<Code>())
const loading = ref(false)
const loadFailed = ref(false)
const saving = ref(false)
const canSave = computed(() => props.canEdit && !saving.value && drafts.value.some(row => !sameJsonField(row.text, row.saved)))

function setBuckets(items: AwsRedirectBucket[]) {
  drafts.value = items.map(({ code, mappings }) => {
    const text = JSON.stringify(mappings, null, 2)
    return { code, text, saved: text }
  })
  errorCodes.value.clear()
}

async function load() {
  if (loading.value) return
  loading.value = true
  loadFailed.value = false
  try {
    const { data } = await getAwsRedirects()
    setBuckets(data.buckets)
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

function parseMapping(text: string): Record<string, string> | undefined {
  const parsed = parseJsonField(text)
  if (!parsed.ok) return
  const validName = (s: unknown): s is string => typeof s === 'string' && !!s && !/[\p{White_Space}\p{Cc},]/u.test(s)
  const entries: [string, string][] = []
  for (const [name, target] of Object.entries(parsed.value)) {
    if (!validName(name) || !validName(target)) return
    entries.push([name, target])
  }
  return Object.fromEntries(entries)
}

async function save() {
  if (!canSave.value) return
  const buckets: AwsRedirectBucket[] = []
  errorCodes.value.clear()
  for (const { code, text } of drafts.value) {
    const mappings = parseMapping(text)
    if (mappings) buckets.push({ code, mappings })
    else errorCodes.value.add(code)
  }
  if (errorCodes.value.size) return
  saving.value = true
  try {
    const { data } = await updateAwsRedirects(buckets)
    setBuckets(data.buckets)
    ElMessage.success(t('nasub.awsRedirects.saved'))
  } catch {
    // The request interceptor reports failures. Keep all three drafts for retry.
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<style scoped src="./region-settings.css"></style>
