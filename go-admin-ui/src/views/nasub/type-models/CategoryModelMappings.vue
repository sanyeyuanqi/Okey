<template>
  <div v-loading="loading" class="category-mappings">
    <div v-if="loadFailed" class="category-mappings__heading">
      <el-alert :title="t('nasub.categoryModelMappings.loadFailed')" type="error" :closable="false" show-icon />
      <el-button @click="load">{{ t('common.refresh') }}</el-button>
    </div>
    <div v-if="groups.length" class="category-mappings__workspace">
      <nav class="category-mappings__nav" :aria-label="t('nasub.categoryModelMappings.navigation')">
        <section v-for="group in groups" :key="group.id" :aria-label="group.name" class="category-mappings__platform">
          <div class="category-mappings__platform-title">
            <h3>{{ group.name }}</h3>
            <code v-if="group.code">{{ group.code }}</code>
            <el-tag v-if="!group.enabled" type="info" size="small">{{ t('nasub.modelPlatforms.disabled') }}</el-tag>
          </div>
          <div v-if="group.categories.length" class="category-mappings__tiles">
            <button
              v-for="category in group.categories"
              :key="category.code"
              type="button"
              class="category-mappings__item"
              :aria-current="selectedGroupId === group.id && selectedCode === category.code ? 'true' : undefined"
              :disabled="loading || saving || loadFailed"
              @click="selectCategory(group.id, category.code)"
            >
              <span>{{ category.name }}</span>
              <code v-if="category.name !== category.code">({{ category.code }})</code>
            </button>
          </div>
          <p v-else class="category-mappings__no-categories">
            {{ t('nasub.categoryModelMappings.noCategories') }}
          </p>
        </section>
      </nav>

      <section v-if="selectedCategory" class="category-mappings__form" :class="{ 'is-invalid': showValidation }">
        <header class="category-mappings__card-header">
          <div class="category-mappings__heading">
            <div class="category-mappings__category">
              <h2>{{ selectedCategory.name }}</h2>
              <code v-if="selectedCategory.name !== selectedCategory.code">({{ selectedCategory.code }})</code>
            </div>
            <el-button
              v-if="canEdit"
              :form="mappingFormId"
              native-type="submit"
              :type="canSave ? 'primary' : 'default'"
              :disabled="!canSave"
              :loading="saving"
            >{{ t('common.save') }}</el-button>
          </div>
          <p class="category-mappings__hint">
            {{ t('nasub.categoryModelMappings.direction') }} ·
            {{ t(selectedCategory.code === 'aws_bedrock' ? 'nasub.categoryModelMappings.bedrockHint' : 'nasub.categoryModelMappings.hint', { empty: '{}' }) }}
          </p>
        </header>
        <form :id="mappingFormId" @submit.prevent="save">
          <KeepAlive>
            <CodeJsonEditor
              :key="selectedCategory.code"
              :model-value="drafts[selectedCategory.code]"
              class="category-mappings__editor"
              :name="t('nasub.categoryModelMappings.editor')"
              :example="MAPPING_EXAMPLE"
              :key-options="selectedCategory.models"
              :error="validation.error ? t(validation.error) : ''"
              :show-validation="showValidation"
              :readonly="!canEdit"
              :disabled="loading || saving || loadFailed"
              :rows="8"
              mapping
              strict-rows
              field="category-model-mapping"
              @update:model-value="updateDraft"
            />
          </KeepAlive>
        </form>
      </section>
      <el-empty v-else-if="!loading" :description="t('nasub.categoryModelMappings.empty')" />
    </div>
    <el-empty v-else-if="!loading && !loadFailed" :description="t('nasub.categoryModelMappings.empty')" />
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'

import { listCategoryModelMappings, listModelPlatforms, saveCategoryModelMappings, type ModelMappingPair, type ModelPlatformItem } from '@/api/nasub'
import CodeJsonEditor from '@/components/nasub/CodeJsonEditor.vue'
import { MAPPING_EXAMPLE, parseJsonField, sameJsonField } from '@/constants/jsonField'

interface MappingCategory { code: string; name: string; models: string[] }

const props = defineProps<{
  categories: MappingCategory[]
  canEdit: boolean
  active: boolean
}>()

const { t } = useI18n()
const loading = ref(false)
const loadFailed = ref(false)
const saving = ref(false)
const selectedCode = ref('')
const selectedGroupId = ref<number>()
const mappingFormId = useId()
const showValidation = ref(false)
const saved = ref(new Map<string, string>())
const drafts = ref<Record<string, string>>(Object.create(null))
const platforms = ref<ModelPlatformItem[]>([])

const categoriesByCode = computed(() => {
  const categories = new Map(props.categories.map(category => [category.code, category]))
  return new Map([...saved.value.keys()].map(code => [code, categories.get(code) ?? { code, name: code, models: [] }]))
})
const selectedCategory = computed(() => categoriesByCode.value.get(selectedCode.value))

const groups = computed(() => {
  const remaining = new Map(categoriesByCode.value)
  const grouped = platforms.value.map(({ id, name, code, enabled, categoryCodes }) => {
    const categories: MappingCategory[] = []
    for (const categoryCode of categoryCodes) {
      const category = categoriesByCode.value.get(categoryCode)
      if (!category) continue
      categories.push(category)
      remaining.delete(categoryCode)
    }
    return { id, name, code, enabled: enabled !== false, categories }
  })
  if (remaining.size) {
    grouped.push({ id: 0, name: t('nasub.categoryModelMappings.unassigned'), code: '', enabled: true, categories: [...remaining.values()] })
  }
  return grouped
})

function selectCategory(groupId: number | undefined, code: string) {
  selectedGroupId.value = groupId
  selectedCode.value = code
}

watch(groups, items => {
  const matches = items.filter(group => group.categories.some(category => category.code === selectedCode.value))
  if (matches.some(group => group.id === selectedGroupId.value)) return
  const group = matches[0] ?? items.find(item => item.categories.length)
  selectCategory(group?.id, matches.length ? selectedCode.value : group?.categories[0]?.code ?? '')
})

watch(selectedCode, () => { showValidation.value = false })

function updateDraft(text: string) {
  drafts.value[selectedCode.value] = text
  showValidation.value = false
}

function mappingText(mappings: ModelMappingPair[]) {
  return JSON.stringify(Object.fromEntries(mappings.map(({ model, upstreamModel }) => [model, upstreamModel])), null, 2)
}

const invalidMapping = 'nasub.categoryModelMappings.invalidMapping'
const mappingLimits = 'nasub.categoryModelMappings.mappingLimits'
const invalidName = /[\p{White_Space}\p{Cc},]/u

const validation = computed<{ mappings?: ModelMappingPair[]; error?: string }>(() => {
  const text = drafts.value[selectedCode.value]
  if (text === undefined) return {}
  const parsed = parseJsonField(text)
  if (!parsed.ok) return { error: invalidMapping }

  const entries = Object.entries(parsed.value)
  if (entries.length > 200) return { error: mappingLimits }
  const mappings: ModelMappingPair[] = []
  for (const [model, upstreamModel] of entries) {
    if (!model || invalidName.test(model) || typeof upstreamModel !== 'string' || !upstreamModel || invalidName.test(upstreamModel)) {
      return { error: invalidMapping }
    }
    if ([...model].length > 128 || [...upstreamModel].length > 512) return { error: mappingLimits }
    mappings.push({ model, upstreamModel })
  }
  return { mappings }
})

const canSave = computed(() => {
  const code = selectedCode.value
  return props.canEdit && !loading.value && !loadFailed.value && !saving.value &&
    !sameJsonField(saved.value.get(code) ?? '{}', drafts.value[code] ?? '{}')
})

async function load() {
  if (loading.value) return
  loading.value = true
  loadFailed.value = false
  try {
    const [platformResponse, mappingsResponse] = await Promise.all([
      listModelPlatforms(),
      listCategoryModelMappings()
    ])
    platforms.value = platformResponse.data ?? []
    const entries = (mappingsResponse.data ?? [])
      .map(({ categoryCode, mappings }) => [categoryCode, mappingText(mappings)] as const)
    for (const [code, text] of entries) {
      if (drafts.value[code] === saved.value.get(code)) drafts.value[code] = text
    }
    saved.value = new Map(entries)
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

async function save() {
  if (!canSave.value) return
  const { mappings } = validation.value
  showValidation.value = mappings === undefined
  if (!mappings) return

  const code = selectedCode.value
  saving.value = true
  try {
    const { data } = await saveCategoryModelMappings(code, mappings)
    const text = mappingText(data.mappings)
    saved.value.set(code, text)
    drafts.value[code] = text
    ElMessage.success(t('nasub.categoryModelMappings.saved'))
  } catch {
    // Keep the draft and let the request handler display the error.
  } finally {
    saving.value = false
  }
}

watch(() => props.active, active => {
  if (active) void load()
}, { immediate: true })
</script>

<style scoped>
.category-mappings {
  --mapping-card-padding: 18px;
  min-height: 160px;
  container-type: inline-size;
}

.category-mappings__workspace {
  display: grid;
  grid-template-columns: clamp(268px, 28%, 418px) minmax(0, 1fr);
  align-items: start;
  gap: 20px;
}

.category-mappings__nav {
  display: grid;
  align-content: start;
  gap: 10px;
  min-width: 0;
}

.category-mappings__platform,
.category-mappings__form {
  min-width: 0;
  border: 1px solid var(--ga-border-light);
  border-radius: var(--ga-radius-lg);
  background: var(--ga-bg-container);
  box-shadow: var(--ga-shadow-sm);
}

.category-mappings__platform { padding: 10px 12px; }
.category-mappings__platform-title { display: flex; flex-wrap: wrap; align-items: baseline; gap: 2px 8px; margin-bottom: 7px; overflow-wrap: anywhere; }
.category-mappings__platform-title h3 { margin: 0; color: var(--ga-text-1); font-size: 14px; font-weight: 650; }
.category-mappings code { color: var(--ga-text-3); font-size: 11px; font-weight: 400; overflow-wrap: anywhere; }

.category-mappings__tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(112px, 100%), 1fr));
  gap: 7px;
}

.category-mappings__item {
  display: grid;
  align-content: center;
  justify-items: start;
  gap: 2px;
  min-width: 0;
  min-height: 48px;
  padding: 6px 9px;
  text-align: start;
  border: 1px solid var(--ga-border-light);
  border-radius: var(--ga-radius);
  background: var(--ga-bg-subtle);
  color: var(--ga-text-1);
  font: inherit;
  font-size: 13px;
  font-weight: 500;
  line-height: 1.4;
  cursor: pointer;
  overflow-wrap: anywhere;
}

.category-mappings__item:not(:disabled, [aria-current='true']):hover { border-color: var(--el-color-primary-light-5); }
.category-mappings__item:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 1px; }
.category-mappings__item[aria-current='true'] { border-color: var(--el-color-primary-light-5); background: var(--el-color-primary-light-9); color: var(--el-color-primary); font-weight: 600; }
.category-mappings__item:disabled { cursor: default; }
.category-mappings__no-categories { margin: 0; color: var(--ga-text-3); font-size: 12px; }

.category-mappings__form.is-invalid { border-color: var(--el-color-danger-light-5); }
.category-mappings__card-header { padding: 14px var(--mapping-card-padding) 12px; border-bottom: 1px solid var(--ga-border-light); }
.category-mappings__form .category-mappings__editor { padding: 14px var(--mapping-card-padding) var(--mapping-card-padding); border: 0; background: transparent; }
.category-mappings__heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; min-height: 34px; }
.category-mappings > .category-mappings__heading { margin-bottom: 12px; }
.category-mappings__heading > .el-button { flex-shrink: 0; }
.category-mappings__category { display: flex; flex-wrap: wrap; align-items: center; gap: 4px 8px; min-width: 0; }
.category-mappings__category h2 { margin: 0; color: var(--ga-text-1); font-size: 18px; font-weight: 650; overflow-wrap: anywhere; }
.category-mappings__hint { margin: 5px 0 0; color: var(--ga-text-2); font-size: 13px; line-height: 1.6; }

@container (max-width: 760px) {
  .category-mappings__workspace { grid-template-columns: minmax(0, 1fr); gap: 14px; }
  .category-mappings__nav { grid-template-columns: repeat(auto-fit, minmax(min(160px, 100%), 1fr)); align-items: start; }
  .category-mappings__form { --mapping-card-padding: 12px; }
}
</style>
