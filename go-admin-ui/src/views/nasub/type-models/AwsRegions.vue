<template>
  <form v-loading="loading" class="aws-regions" @submit.prevent="save">
    <div v-if="loadFailed" class="aws-regions__toolbar">
      <el-alert type="error" :title="t('nasub.awsRegions.loadFailed')" :closable="false" show-icon />
      <el-button @click="load">{{ t('common.refresh') }}</el-button>
    </div>
    <template v-else-if="drafts.length">
      <div class="aws-regions__toolbar">
        <el-alert type="info" :title="t('nasub.awsRegions.hint')" :description="t('nasub.awsRegions.probeHint')" :closable="false" show-icon />
        <el-button
          v-if="canEdit"
          native-type="submit"
          :type="canSave ? 'primary' : 'default'"
          :disabled="!canSave"
          :loading="saving"
        >{{ t('common.save') }}</el-button>
      </div>
      <div class="aws-regions__grid">
        <section
          v-for="bucket in drafts"
          :key="bucket.code"
          class="aws-regions__card"
          :aria-labelledby="`aws-bucket-${bucket.code}`"
        >
          <header>
            <h2 :id="`aws-bucket-${bucket.code}`">{{ names[bucket.code] }} <code>({{ bucket.code }})</code></h2>
            <el-switch
              v-model="bucket.enabled"
              class="aws-regions__switch"
              :aria-label="t('nasub.awsRegions.statusFor', { name: names[bucket.code] })"
              :disabled="!canEdit || saving"
            >
              <template #inactive>
                <span class="aws-regions__state" aria-hidden="true">{{ t(bucket.enabled ? 'nasub.typeModels.statusOn' : 'nasub.typeModels.statusOff') }}</span>
              </template>
            </el-switch>
          </header>
          <div class="aws-regions__body">
            <el-input
              v-model="bucket.text"
              type="textarea"
              :autosize="{ minRows: 3 }"
              resize="none"
              :readonly="!canEdit"
              :disabled="saving"
              :aria-label="t('nasub.awsRegions.regionsFor', { name: names[bucket.code] })"
              :aria-invalid="errors[bucket.code] ? 'true' : undefined"
              :aria-describedby="errors[bucket.code] ? `aws-error-${bucket.code}` : undefined"
            />
            <p v-if="errors[bucket.code]" :id="`aws-error-${bucket.code}`" class="aws-regions__error" role="alert">
              {{ errors[bucket.code] }}
            </p>
          </div>
        </section>
      </div>
    </template>
  </form>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import { getAwsRegions, updateAwsRegions, type AwsRegionBucket } from '@/api/nasub'

const props = defineProps<{ canEdit: boolean }>()
const { t } = useI18n()
const names = computed(() => ({
  us: t('nasub.awsRegions.us'),
  eu: t('nasub.awsRegions.eu'),
  global: t('nasub.awsRegions.global')
}))

type BucketDraft = Omit<AwsRegionBucket, 'regions'> & { text: string }
const drafts = ref<BucketDraft[]>([])
const saved = ref<AwsRegionBucket[]>([])
const loading = ref(false)
const saving = ref(false)
const loadFailed = ref(false)
const submitted = ref(false)

const buckets = computed<AwsRegionBucket[]>(() => drafts.value.map(({ code, enabled, text }) => ({
  code, enabled, regions: text.split(/[,，\r\n]+/).map(region => region.trim()).filter(Boolean)
})))
const canSave = computed(() => props.canEdit && !saving.value &&
  JSON.stringify(buckets.value) !== JSON.stringify(saved.value))

function expectedGroup(region: string): AwsRegionBucket['code'] {
  if (/^(?:us|ca|mx)-/.test(region)) return 'us'
  if (region.startsWith('eu-')) return 'eu'
  return 'global'
}

const errors = computed(() => {
  const messages: Partial<Record<AwsRegionBucket['code'], string>> = {}
  if (!submitted.value) return messages
  const seen = new Set<string>()
  for (const { code, regions, enabled } of buckets.value) {
    if (enabled && !regions.length) messages[code] = t('nasub.awsRegions.required')
    if (regions.length > 100) messages[code] = t('nasub.awsRegions.limit')
    for (const region of regions) {
      if (region.length > 63 || !/^[a-z]{2}(?:-[a-z0-9]+)+-[0-9]+$/.test(region)) {
        messages[code] ??= t('nasub.awsRegions.invalid')
      } else if (seen.has(region)) {
        messages[code] ??= t('nasub.awsRegions.duplicate', { region })
      } else if (expectedGroup(region) !== code) {
        messages[code] ??= t('nasub.awsRegions.wrongGroup', { region, group: names.value[expectedGroup(region)] })
      }
      seen.add(region)
    }
  }
  return messages
})

function setBuckets(items: AwsRegionBucket[]) {
  saved.value = items.map(({ code, enabled, regions }) => ({ code, enabled, regions }))
  drafts.value = items.map(({ code, enabled, regions }) => ({ code, enabled, text: regions.join(', ') }))
  submitted.value = false
}

async function load() {
  if (loading.value) return
  loading.value = true
  loadFailed.value = false
  try {
    const { data } = await getAwsRegions()
    setBuckets(data.buckets)
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!canSave.value) return
  submitted.value = true
  if (Object.keys(errors.value).length) return
  saving.value = true
  try {
    const { data } = await updateAwsRegions({ buckets: buckets.value })
    setBuckets(data.buckets)
    ElMessage.success(t('nasub.awsRegions.saved'))
  } catch {
    // The request handler reports the error; retain the draft for retry.
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<style scoped>
.aws-regions { min-height: 140px; }
.aws-regions__toolbar { display: flex; align-items: flex-start; gap: 14px; margin-bottom: 12px; }
.aws-regions__toolbar .el-button { flex-shrink: 0; }
.aws-regions__toolbar :deep(.el-alert--info) { background: var(--el-color-primary-light-9); color: var(--ga-text-1); }
.aws-regions__toolbar :deep(.el-alert--info .el-alert__icon) { color: var(--el-color-primary); }
.aws-regions__grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(280px, 100%), 1fr)); gap: 14px; }
.aws-regions__card { min-width: 0; border: 1px solid var(--ga-border-light); border-radius: var(--ga-radius-lg); }
.aws-regions__card header { display: flex; align-items: center; flex-wrap: wrap; gap: 6px 12px; padding: 8px 14px; border-bottom: 1px solid var(--ga-border-light); }
.aws-regions__card h2 { margin: 0; color: var(--ga-text-1); font-size: 15px; font-weight: 650; }
.aws-regions__card code { color: var(--ga-text-2); font-size: 12px; font-weight: 400; }
.aws-regions__switch {
  --el-switch-off-color: var(--ga-text-3);
  flex: none;
  margin-inline-start: auto;
}
.aws-regions__state { color: var(--ga-text-2); font-size: 13px; white-space: nowrap; }
.aws-regions__body { padding: 12px 14px; }
.aws-regions__body :deep(textarea) { font-family: ui-monospace, Consolas, monospace; }
.aws-regions__error { margin: 6px 0 0; color: var(--el-color-danger); font-size: 12px; overflow-wrap: anywhere; }
</style>
