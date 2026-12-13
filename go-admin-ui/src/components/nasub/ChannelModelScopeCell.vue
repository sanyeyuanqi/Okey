<template>
  <div v-if="verifiedBuckets.length" class="model-scope">
    <div class="bucket-buttons">
      <button
        v-for="bucket in verifiedBuckets"
        :key="bucket.code"
        type="button"
        class="bucket-chip"
        :aria-label="$t('nasub.flat.verifiedBucketModels', { bucket: bucket.code, count: bucket.models.length })"
        :aria-expanded="openBucket === bucket.code"
        :aria-controls="openBucket === bucket.code ? listId : undefined"
        :disabled="!bucket.models.length"
        @click="openBucket = openBucket === bucket.code ? undefined : bucket.code"
      >{{ bucket.code }}({{ bucket.models.length }})</button>
    </div>
    <ul v-if="visibleBucket" :id="listId" class="model-list">
      <li v-for="model in visibleBucket.models" :key="model" class="model-chip">{{ model }}</li>
    </ul>
  </div>
  <div v-else class="model-scope">
    <div v-if="row.deployment_regions?.length" class="regions">
      <el-icon aria-hidden="true"><Location /></el-icon>
      <span>{{ row.deployment_regions.join(', ') }}</span>
    </div>
    <span v-if="row.model_scope === 'all'" class="model-all">ALL</span>
    <template v-else-if="models.length">
      <ul :id="listId" class="model-list">
        <li v-for="model in visibleModels" :key="model" class="model-chip">{{ model }}</li>
      </ul>
      <button
        v-if="models.length > previewLimit"
        type="button"
        class="model-toggle"
        :aria-expanded="expanded"
        :aria-controls="listId"
        :aria-label="expanded ? $t('components.cards.collapse') : $t('nasub.flat.moreModels', { count: models.length - previewLimit })"
        @click="expanded = !expanded"
      >{{ expanded ? $t('components.cards.collapse') : '+' + (models.length - previewLimit) }}</button>
    </template>
    <span v-else-if="!row.deployment_regions?.length" class="empty-models">—</span>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { Location } from '@element-plus/icons-vue'
import type { AwsRegionBucket, ChannelItem } from '@/api/nasub'

const props = defineProps<{ row: ChannelItem }>()
const listId = useId()
const bucketCodes = ['us', 'eu', 'global'] as const
const openBucket = ref<AwsRegionBucket['code']>()
const verifiedBuckets = computed(() => {
  if (props.row.type !== 33) return []
  const groups = props.row.aws_verified_models_by_bucket
  return bucketCodes.flatMap(code => {
    const names = groups?.[code]
    return names ? [{ code, models: names }] : []
  })
})
const visibleBucket = computed(() => verifiedBuckets.value.find(bucket => bucket.code === openBucket.value))
const expanded = ref(false)
const previewLimit = 2
const models = computed(() => {
  const row = props.row
  const names = row.model_scope === 'selected'
    ? row.selected_models ?? (row.supply_config?.models ?? '').split(',')
    : (row.synced_models || row.models || row.uploaded_models || '').split(',')
  return [...new Set(names.map(name => name.trim()).filter(Boolean))]
})
const visibleModels = computed(() => expanded.value ? models.value : models.value.slice(0, previewLimit))
</script>

<style scoped>
.model-scope {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 5px;
  inline-size: max-content;
  margin-inline: auto;
  max-inline-size: clamp(10rem, 12vw, 15rem);
  white-space: normal;
}
.regions {
  display: flex;
  align-items: baseline;
  gap: 4px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.regions .el-icon { align-self: flex-start; margin-top: 2px; }
.bucket-buttons { display: flex; align-items: center; justify-content: center; gap: 4px; }
.bucket-chip {
  padding: 2px 6px;
  border: 1px solid var(--el-color-primary-light-7);
  border-radius: 4px;
  background: var(--el-color-primary-light-9);
  color: var(--el-color-primary);
  font: inherit;
  font-size: 12px;
  line-height: 1.5;
  cursor: pointer;
}
.bucket-chip:hover, .bucket-chip[aria-expanded="true"] { border-color: var(--el-color-primary); }
.bucket-chip:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 1px; }
.bucket-chip:disabled { color: var(--el-text-color-secondary); cursor: default; }
.model-all, .model-chip {
  padding: 2px 7px;
  border-radius: 4px;
  font-size: 12px;
  line-height: 1.45;
}
.model-all {
  color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
  font-weight: 600;
  letter-spacing: .04em;
}
.model-list {
  display: grid;
  justify-items: center;
  gap: 4px;
  max-inline-size: 100%;
  margin: 0;
  padding: 0;
  list-style: none;
}
.model-chip {
  background: var(--el-fill-color-light);
  color: var(--el-text-color-regular);
  overflow-wrap: anywhere;
}
.model-toggle {
  padding: 1px 5px;
  background: transparent;
  border: 1px solid var(--el-border-color);
  border-radius: 4px;
  color: var(--el-color-primary);
  font: inherit;
  font-size: 12px;
  cursor: pointer;
}
.model-toggle:hover, .model-toggle:focus-visible { background: var(--el-color-primary-light-9); }
.empty-models { color: var(--el-text-color-secondary); }
</style>
