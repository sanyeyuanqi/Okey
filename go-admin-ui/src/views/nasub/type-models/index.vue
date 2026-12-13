<template>
  <PageContainer card class="model-config" :class="{ 'model-config--scroll': tab === 'models', 'model-config--mappings': tab === 'mappings' }">
    <h1>{{ t('nasub.typeModels.title') }}</h1>
    <el-tabs v-model="tab" :before-leave="beforeTabChange" class="model-config-tabs" @tab-change="syncPlatformTabUrl">
      <el-tab-pane :label="t('nasub.typeModels.listTab')" name="models" class="model-config-list">
        <template #label>
          <span class="model-config-tab"><i class="ri-layout-grid-line" aria-hidden="true" />{{ t('nasub.typeModels.listTab') }}</span>
        </template>
        <form ref="modelListForm" v-loading="loading" class="model-config-form" @submit.prevent="save">
          <div class="model-config-toolbar">
            <p>{{ t('nasub.typeModels.listHint') }}</p>
            <div class="model-config-toolbar__actions">
              <el-input
                v-if="ready"
                v-model="search"
                clearable
                :aria-label="t('nasub.typeModels.searchCatalog')"
                :placeholder="t('nasub.typeModels.searchCatalog')"
                class="model-config-search"
                @keydown.enter.prevent
              />
              <el-button v-if="ready" :disabled="saving" @click="openModelDetails">
                {{ t('nasub.typeModels.manageModels') }}
              </el-button>
              <el-button v-if="loadFailed" @click="load">{{ t('common.refresh') }}</el-button>
              <el-button
                v-else-if="canEdit"
                native-type="submit"
                :type="canSave ? 'primary' : 'default'"
                :disabled="!canSave"
                :loading="saving"
              >{{ t('common.save') }}</el-button>
            </div>
          </div>

          <el-alert
            v-if="loadFailed"
            :title="t('nasub.typeModels.loadFailed')"
            type="error"
            :closable="false"
            show-icon
          />
          <div v-if="hiddenErrors" class="model-config-hidden-errors" role="status">
            {{ t('nasub.typeModels.hiddenErrors') }}
            <el-button link type="primary" @click="search = ''">{{ t('nasub.typeModels.showAllCategories') }}</el-button>
          </div>
          <el-empty v-if="ready && !visibleProviders.length" :description="t('nasub.typeModels.noMatchingCategories')" />
          <div
            v-else-if="ready"
            class="model-config-grid model-config-scroll"
            role="region"
            :aria-label="t('nasub.typeModels.listTab')"
            tabindex="0"
          >
            <section v-for="provider in visibleProviders" :key="provider.id" class="model-config-card">
              <div class="model-config-card__header">
                <div class="model-config-card__provider">
                  <h2>{{ provider.name }}</h2>
                  <code v-if="provider.code">({{ provider.code }})</code>
                </div>
                <div class="model-config-card__status">
                  <span v-if="disabledCount(provider.id)" class="model-config-card__count">
                    {{ t('nasub.typeModels.disabledCount', { n: disabledCount(provider.id) }) }}
                  </span>
                  <div class="model-config-modes" role="group" :aria-label="t('nasub.typeModels.displayModeFor', { name: provider.name })">
                    <button type="button" :aria-pressed="!textView.has(provider.id)" @click="textView.delete(provider.id)">
                      {{ t('nasub.typeModels.tagView') }}
                    </button>
                    <button type="button" :aria-pressed="textView.has(provider.id)" @click="showTextView(provider.id)">TXT</button>
                  </div>
                </div>
              </div>
              <div class="model-config-card__body">
                <div class="model-config-card__editor">
                  <el-input
                    v-if="textView.has(provider.id)"
                    ref="textEditors"
                    v-model="drafts[provider.id]"
                    class="model-config-text-view"
                    type="textarea"
                    autosize
                    resize="none"
                    :readonly="!canEdit"
                    :disabled="saving"
                    :placeholder="t('nasub.typeModels.unconfigured')"
                    :aria-label="provider.name"
                    :aria-invalid="changes.get(provider.id)?.error ? 'true' : undefined"
                    :aria-describedby="changes.get(provider.id)?.error ? `model-error-${provider.id}` : undefined"
                  />
                  <div
                    class="model-config-tag-view"
                    :aria-hidden="textView.has(provider.id) ? true : undefined"
                    :inert="textView.has(provider.id) ? true : undefined"
                  >
                    <ul
                      v-if="tagsByProvider[provider.id]?.length"
                      class="model-config-tags"
                      role="list"
                      :aria-label="t('nasub.typeModels.tagsFor', { name: provider.name })"
                    >
                      <li v-for="name in tagsByProvider[provider.id]" :key="name" class="model-config-tag">
                        <span>{{ name }}</span>
                        <button
                          v-if="canEdit"
                          type="button"
                          :disabled="saving"
                          :aria-label="t('nasub.typeModels.removeTag', { name })"
                          @click="removeModelTag(provider.id, name)"
                        ><i class="ri-close-line" aria-hidden="true" /></button>
                      </li>
                    </ul>
                    <p v-else class="model-config-tag-empty">{{ t('nasub.typeModels.unconfigured') }}</p>
                    <div v-if="canEdit" class="model-config-tag-entry">
                      <el-input
                        v-model="pendingTags[provider.id]"
                        size="small"
                        :disabled="saving"
                        :placeholder="t('nasub.typeModels.tagEntryPlaceholder')"
                        :aria-label="t('nasub.typeModels.addTagsFor', { name: provider.name })"
                        :aria-invalid="changes.get(provider.id)?.error ? 'true' : undefined"
                        :aria-describedby="changes.get(provider.id)?.error ? `model-error-${provider.id}` : undefined"
                        @keydown.enter="tagEntryEnter($event, provider.id)"
                      />
                      <el-button size="small" :disabled="saving || !pendingTags[provider.id]?.trim()" @click="addModelTags(provider.id)">
                        {{ t('common.add') }}
                      </el-button>
                    </div>
                  </div>
                </div>
                <p
                  v-if="changes.get(provider.id)?.error"
                  :id="`model-error-${provider.id}`"
                  class="model-config-card__error"
                >{{ t(changes.get(provider.id)!.error) }}</p>
              </div>
            </section>
          </div>
        </form>
      </el-tab-pane>
      <el-tab-pane :label="t('nasub.typeModels.platformsTab')" name="platforms">
        <template #label>
          <span class="model-config-tab"><i class="ri-folder-line" aria-hidden="true" />{{ t('nasub.typeModels.platformsTab') }}</span>
        </template>
        <div v-if="tab === 'platforms'" v-loading="loading" class="model-config-platforms">
          <PlatformCategories v-if="ready" :categories="platformCategories" :can-edit="canEdit" @category-created="load" @category-renamed="categoryRenamed" />
          <div v-else-if="loadFailed" class="model-config-toolbar">
            <el-alert :title="t('nasub.typeModels.loadFailed')" type="error" :closable="false" show-icon />
            <el-button @click="load">{{ t('common.refresh') }}</el-button>
          </div>
        </div>
      </el-tab-pane>
      <el-tab-pane :label="t('nasub.awsRegions.tab')" name="aws-regions" lazy>
        <template #label>
          <span class="model-config-tab"><i class="ri-global-line" aria-hidden="true" />{{ t('nasub.awsRegions.tab') }}</span>
        </template>
        <AwsRegions :can-edit="canEdit" />
      </el-tab-pane>
      <el-tab-pane :label="t('nasub.baseAllowlist.tab')" name="base-allowlist" lazy>
        <template #label>
          <span class="model-config-tab"><i class="ri-shield-check-line" aria-hidden="true" />{{ t('nasub.baseAllowlist.tab') }}</span>
        </template>
        <BaseUrlAllowlist :can-edit="canEdit" />
      </el-tab-pane>
      <el-tab-pane :label="t('nasub.awsRedirects.tab')" name="aws-redirects" lazy>
        <template #label>
          <span class="model-config-tab"><i class="ri-route-line" aria-hidden="true" />{{ t('nasub.awsRedirects.tab') }}</span>
        </template>
        <AwsModelRedirects :can-edit="canEdit" />
      </el-tab-pane>
      <el-tab-pane :label="t('nasub.categoryModelMappings.tab')" name="mappings" lazy>
        <template #label>
          <span class="model-config-tab"><i class="ri-arrow-left-right-line" aria-hidden="true" />{{ t('nasub.categoryModelMappings.tab') }}</span>
        </template>
        <CategoryModelMappings :categories="platformCategories" :can-edit="canEdit" :active="tab === 'mappings'" />
      </el-tab-pane>
    </el-tabs>

    <el-dialog
      v-model="detailsVisible"
      :title="t('nasub.typeModels.manageModels')"
      width="min(1180px, calc(100% - 24px))"
      top="5vh"
      class="ga-dlg"
      append-to-body
      destroy-on-close
      :before-close="closeModelDetails"
      :close-on-click-modal="false"
      :close-on-press-escape="!modelDetails?.persisting"
      @closed="load"
    >
      <div class="model-config-details">
        <ChannelCategoryModels ref="modelDetails" />
      </div>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, type InputInstance } from 'element-plus'

import { listConfigurableModels, saveTypeModels, type CategoryModelItem } from '@/api/nasub'
import PageContainer from '@/components/PageContainer/index.vue'
import { useElementWidth } from '@/composables/useElementWidth'
import { CHANNEL_TYPE_CATALOG, modelCategoryName } from '@/constants/nasubChannelTypes'
import { useUserStore } from '@/stores/user'
import AwsRegions from './AwsRegions.vue'
import AwsModelRedirects from './AwsModelRedirects.vue'
import BaseUrlAllowlist from './BaseUrlAllowlist.vue'
import CategoryModelMappings from './CategoryModelMappings.vue'
import ChannelCategoryModels from './ChannelCategoryModels.vue'
import PlatformCategories from './PlatformCategories.vue'

defineOptions({ name: 'NaSubTypeModels' })

const { t } = useI18n()
const user = useUserStore()
const route = useRoute()
const router = useRouter()
const canEdit = computed(() => user.permisaction.some(permission =>
  permission === '*:*:*' || permission === 'nasub:type-models:edit'
))

type ModelListKey = number | string
type ModelList = Pick<CategoryModelItem, 'models' | 'disabled'>

const extraCategories = ref<CategoryModelItem[]>([])
const displayNames = ref(new Map<ModelListKey, string>())
const providers = computed(() => [
  ...CHANNEL_TYPE_CATALOG.filter(type => !extraCategories.value.some(item => item.code === type.code))
    .map(type => ({ id: type.id, name: modelCategoryName(type, t), code: type.code })),
  ...extraCategories.value.map(({ code, name }) => ({ id: code, name, code }))
].map(item => ({ ...item, name: displayNames.value.get(item.id) ?? item.name })))
const platformCategories = computed(() => providers.value.flatMap(({ id, code, name }) =>
  code ? [{ code, name, models: enabledModels(saved.value.get(id)) }] : []
))
const search = ref('')
const visibleProviders = computed(() => {
  const query = search.value.trim().toLowerCase()
  return providers.value.filter(({ name, code }) =>
    !query || name.toLowerCase().includes(query) || code?.includes(query)
  )
})
const tab = ref(route.query.tab === 'platforms' ? 'platforms' : 'models')
const detailsVisible = ref(false)
const modelDetails = ref<InstanceType<typeof ChannelCategoryModels>>()
const loading = ref(false)
const saving = ref(false)
const ready = ref(false)
const loadFailed = ref(false)
const saved = ref(new Map<ModelListKey, ModelList>())
const drafts = ref<Record<ModelListKey, string>>({})
const pendingTags = ref<Record<ModelListKey, string>>(Object.create(null))
const textView = ref(new Set<ModelListKey>())
const modelListForm = ref<HTMLFormElement>()
const textEditors = ref<InputInstance[]>([])
const modelListWidth = useElementWidth(modelListForm)

watch(modelListWidth, () => {
  for (const editor of textEditors.value) editor.resizeTextarea()
}, { flush: 'post' })

function modelNames(value: string) {
  return [...new Set(value.split(/[,，\r\n]+/).map(name => name.trim()).filter(Boolean))]
}

const tagsByProvider = computed(() => Object.fromEntries(
  providers.value.map(({ id }) => [id, modelNames(drafts.value[id] ?? '')])
))

function draftModelNames(id: ModelListKey) {
  return modelNames(`${drafts.value[id] ?? ''},${pendingTags.value[id] ?? ''}`)
}

function addModelTags(id: ModelListKey) {
  const input = pendingTags.value[id]
  if (!canEdit.value || saving.value || !input) return
  if (modelNames(input).length) drafts.value[id] = draftModelNames(id).join(', ')
  delete pendingTags.value[id]
}

function tagEntryEnter(event: KeyboardEvent, id: ModelListKey) {
  if (event.isComposing) return
  event.preventDefault()
  addModelTags(id)
}

function removeModelTag(id: ModelListKey, name: string) {
  if (!canEdit.value || saving.value) return
  addModelTags(id)
  drafts.value[id] = (tagsByProvider.value[id] ?? []).filter(model => model !== name).join(', ')
}

function showTextView(id: ModelListKey) {
  addModelTags(id)
  textView.value.add(id)
}

function enabledModels(item?: ModelList) {
  const disabled = new Set(modelNames(item?.disabled ?? ''))
  return modelNames(item?.models ?? '').filter(name => !disabled.has(name))
}

function disabledCount(id: ModelListKey) {
  return modelNames(saved.value.get(id)?.disabled ?? '').length
}

function resetDrafts() {
  drafts.value = Object.fromEntries(providers.value.map(({ id }) => [id, enabledModels(saved.value.get(id)).join(', ')]))
  pendingTags.value = Object.create(null)
}

const changes = computed(() => {
  const next = new Map<ModelListKey, { data: ModelList; error: string }>()
  if (!ready.value) return next
  for (const { id } of providers.value) {
    const item = saved.value.get(id)
    const names = draftModelNames(id)
    if (names.join(',') === enabledModels(item).join(',')) continue

    // Keep removed names in the catalogue so they can still be enabled in the per-model view.
    const active = new Set(names)
    const disabled = modelNames(item?.models ?? '').filter(name => !active.has(name))
    const allNames = [...names, ...disabled]
    let error = ''
    if (!names.length) error = 'nasub.typeModels.lastEnabled'
    else if (names.some(name => /[\s\p{Cc}]/u.test(name) || [...name].length > 128)) {
      error = 'nasub.typeModels.modelInvalid'
    } else if (allNames.length > 200) error = 'nasub.typeModels.modelLimit'

    next.set(id, {
      data: { models: allNames.join(','), disabled: disabled.join(',') },
      error
    })
  }
  return next
})

const canSave = computed(() => canEdit.value && !saving.value && changes.value.size > 0 &&
  [...changes.value.values()].every(change => !change.error))

const hiddenErrors = computed(() => {
  const visible = new Set(visibleProviders.value.map(({ id }) => id))
  return [...changes.value.entries()].some(([id, change]) => change.error && !visible.has(id))
})

async function load() {
  loading.value = true
  ready.value = false
  loadFailed.value = false
  try {
    const { data } = await listConfigurableModels()
    const items = data ?? []
    extraCategories.value = items.filter((item): item is CategoryModelItem => 'code' in item)
    displayNames.value = new Map(items.flatMap(item =>
      'channelType' in item && item.displayName ? [[item.channelType, item.displayName] as const] : []
    ))
    saved.value = new Map(items.map(item => ['code' in item ? item.code : item.channelType, item]))
    resetDrafts()
    ready.value = true
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

function categoryRenamed(code: string, name: string) {
  const provider = providers.value.find(item => item.code === code)
  if (provider) displayNames.value.set(provider.id, name)
}

async function save() {
  if (!canSave.value) return
  for (const { id } of providers.value) addModelTags(id)
  const entries = [...changes.value.entries()]
  saving.value = true
  try {
    const results = await Promise.allSettled(entries.map(([id, change]) => saveTypeModels(id, change.data)))
    const failed: string[] = []
    results.forEach((result, index) => {
      const [id, { data }] = entries[index]
      if (result.status === 'fulfilled') {
        const stored = result.value.data ?? data
        saved.value.set(id, stored)
        drafts.value[id] = enabledModels(stored).join(', ')
      } else {
        failed.push(providers.value.find(provider => provider.id === id)?.name ?? String(id))
      }
    })
    if (failed.length) ElMessage.error(t('nasub.typeModels.saveFailed', { types: failed.join(', ') }))
    else ElMessage.success(t('nasub.typeModels.saved'))
  } finally {
    saving.value = false
  }
}

async function confirmDiscardModels() {
  if (!changes.value.size) return true
  try {
    await ElMessageBox.confirm(t('nasub.typeModels.discardHint'), t('nasub.typeModels.discardTitle'), {
      type: 'warning',
      confirmButtonText: t('nasub.typeModels.discard'),
      cancelButtonText: t('common.dialogCancel')
    })
    resetDrafts()
    return true
  } catch {
    return false
  }
}

function beforeTabChange() {
  if (loading.value || saving.value) return false
  return tab.value !== 'models' || confirmDiscardModels()
}

function syncPlatformTabUrl(nextTab: string | number) {
  if (nextTab === 'platforms') {
    if (route.query.tab !== 'platforms') {
      void router.replace({
        query: {
          ...route.query,
          tab: 'platforms'
        }
      })
    }
    return
  }
  if (route.query.tab === 'platforms') {
    void router.replace({
      query: {
        ...route.query,
        tab: undefined,
        platform: undefined
      }
    })
  }
}

watch(() => route.query.tab, nextTab => {
  if (route.name === 'NaSubTypeModels' && nextTab === 'platforms') tab.value = 'platforms'
})

async function openModelDetails() {
  if (await confirmDiscardModels()) detailsVisible.value = true
}

function closeModelDetails(done: () => void) {
  if (!modelDetails.value?.persisting) done()
}

watch(tab, () => {
  if (!ready.value) void load()
}, { immediate: true })
</script>

<style scoped>
:global(.app-main:has(> .model-config--scroll)) {
  min-height: 0;
}

.model-config--scroll {
  height: calc(100vh - var(--ga-layout-header-h));
  height: calc(100dvh - var(--ga-layout-header-h));
}

.model-config--mappings :deep(> .page-container__body) {
  min-height: calc(100dvh - var(--ga-layout-header-h) - 24px);
}

.model-config--scroll :deep(> .page-container__body),
.model-config--scroll :deep(.page-container__body > .el-card__body),
.model-config-list,
.model-config-form {
  height: 100%;
}

.model-config--scroll :deep(.page-container__body > .el-card__body),
.model-config-tabs,
.model-config-form {
  display: flex;
  flex-direction: column;
}

.model-config--scroll .model-config-tabs,
.model-config--scroll .model-config-tabs :deep(> .el-tabs__content) {
  flex: 1;
  min-height: 0;
}

.model-config h1 {
  margin: 0 0 12px;
  font-size: 22px;
  line-height: 1.35;
  font-weight: 700;
}

.model-config-tabs :deep(> .el-tabs__header) {
  margin: 0 0 14px;
  padding-bottom: 11px;
  border-bottom: 1px solid var(--ga-border-light);
}

.model-config-tabs :deep(> .el-tabs__header .el-tabs__nav-wrap::after),
.model-config-tabs :deep(> .el-tabs__header .el-tabs__active-bar) {
  display: none;
}

.model-config-tabs :deep(> .el-tabs__header .el-tabs__nav) {
  gap: 3px;
  padding: 3px;
  border: 1px solid var(--ga-border-light);
  border-radius: var(--ga-radius-lg);
  background: var(--ga-bg-subtle);
}

.model-config-tabs :deep(> .el-tabs__header .el-tabs__nav .el-tabs__item) {
  height: 34px;
  padding: 0 12px;
  border-radius: var(--ga-radius);
  color: var(--ga-text-2);
}

.model-config-tabs :deep(> .el-tabs__header .el-tabs__item:hover) {
  background: var(--ga-bg-hover);
  color: var(--ga-text-1);
}

.model-config-tabs :deep(> .el-tabs__header .el-tabs__item.is-active) {
  background: var(--ga-bg-container);
  color: var(--el-color-primary);
  font-weight: 600;
  box-shadow: var(--ga-shadow-sm);
}

.model-config-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.model-config-tab i { font-size: 15px; }

@media (max-width: 767px) {
  .model-config--mappings :deep(> .page-container__body) { min-height: calc(100dvh - var(--ga-layout-header-h)); }
  .model-config-tabs :deep(> .el-tabs__header .el-tabs__nav .el-tabs__item) { padding: 0 8px; }
}

.model-config-form > :not(.model-config-scroll) {
  flex: none;
}

.model-config-scroll {
  min-height: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scrollbar-gutter: stable;
  align-content: start;
}

.model-config-platforms {
  min-height: 120px;
}

.model-config-details {
  max-height: 72vh;
  overflow: auto;
}

.model-config-toolbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 16px;
}

.model-config-toolbar__actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: end;
  align-items: center;
  gap: 8px;
  margin-inline-start: auto;
}

.model-config-search {
  width: 230px;
  max-width: 65vw;
}

.model-config-hidden-errors {
  margin-bottom: 12px;
  color: var(--el-color-danger);
  font-size: 13px;
}

.model-config-toolbar p {
  margin: 0;
  color: var(--ga-text-2);
  font-size: 13px;
  line-height: 1.5;
}

.model-config-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.model-config-card {
  min-width: 0;
  border: 1px solid var(--ga-border-light);
  border-radius: var(--ga-radius-lg);
  background: var(--ga-bg-container);
}

.model-config-card:focus-within {
  border-color: var(--ga-brand);
}

.model-config-card__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--ga-border-light);
  font-weight: 600;
}

.model-config-card__count {
  color: var(--ga-text-2);
  font-size: 12px;
  font-weight: 400;
}

.model-config-card__status {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: end;
  gap: 4px 8px;
  max-width: 60%;
}

.model-config-card__provider {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 2px 6px;
  min-width: 0;
}

.model-config-card__provider h2 {
  margin: 0;
  font: inherit;
  overflow-wrap: anywhere;
}

.model-config-card__provider code {
  color: var(--ga-text-2);
  font-size: 12px;
  font-weight: 400;
  overflow-wrap: anywhere;
}

.model-config-card__body {
  padding: 12px 14px;
}

.model-config-card__editor {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
}

.model-config-text-view,
.model-config-tag-view {
  grid-area: 1 / 1;
  min-width: 0;
}

.model-config-tag-view {
  align-self: start;
  min-height: 34px;
}

.model-config-tag-view[aria-hidden='true'] { visibility: hidden; }

/* The tag footprint sets the minimum track height; autosize can grow the TXT field above it. */
.model-config-card__editor > .model-config-text-view {
  display: flex;
  flex-direction: column;
}

.model-config-text-view :deep(textarea) {
  flex: 1 0 auto;
  font-family: ui-monospace, Consolas, monospace;
  line-height: 1.6;
  word-break: break-word;
}

.model-config-modes {
  display: inline-flex;
  flex-shrink: 0;
  gap: 2px;
  padding: 2px;
  border: 1px solid var(--ga-border-light);
  border-radius: var(--ga-radius);
  background: var(--ga-bg-subtle);
}

.model-config-modes button {
  padding: 3px 9px;
  border: 0;
  border-radius: var(--ga-radius-sm);
  background: transparent;
  color: var(--ga-text-2);
  font: inherit;
  font-size: 12px;
  font-weight: 500;
  line-height: 1.5;
  cursor: pointer;
}

.model-config-modes button[aria-pressed='true'] {
  background: var(--ga-bg-container);
  color: var(--el-color-primary);
  font-weight: 650;
  box-shadow: var(--ga-shadow-sm);
}

.model-config-modes button[aria-pressed='false']:hover { background: var(--ga-bg-hover); color: var(--ga-text-1); }

.model-config-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.model-config-tag {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  max-width: 100%;
  padding: 3px 7px;
  border: 1px solid var(--ga-border-light);
  border-radius: var(--ga-radius-sm);
  background: var(--ga-bg-subtle);
  color: var(--ga-text-2);
  font-family: ui-monospace, Consolas, monospace;
  font-size: 12px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.model-config-tag button {
  display: inline-grid;
  flex-shrink: 0;
  place-items: center;
  width: 18px;
  height: 18px;
  padding: 0;
  border: 0;
  border-radius: var(--ga-radius-sm);
  background: transparent;
  color: var(--ga-text-3);
  font-size: 13px;
  cursor: pointer;
}

.model-config-tag button:not(:disabled):hover { background: var(--ga-bg-hover); color: var(--ga-text-1); }
.model-config-tag button:disabled { cursor: default; }
.model-config-modes button:focus-visible,
.model-config-tag button:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 1px; }

.model-config-tag-entry {
  display: flex;
  gap: 6px;
  width: min(100%, 300px);
  margin-top: 8px;
}

.model-config-tag-empty { margin: 0; color: var(--ga-text-3); font-size: 13px; }

.model-config-card__error {
  margin: 8px 0 0;
  color: var(--el-color-danger);
  font-size: 12px;
}

@media (max-width: 1023px) {
  .model-config-grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
