<template>
  <section v-loading="loading" class="model-platforms" :aria-busy="loading">
    <header v-if="viewingPlatform" class="model-platforms__detail-header">
      <div class="model-platforms__detail-title">
        <RouterLink class="model-platforms__back" :to="overviewLocation" :aria-label="t('nasub.modelPlatforms.backToPlatforms')">
          <i class="ri-arrow-left-line" aria-hidden="true" />
          {{ t('nasub.modelPlatforms.back') }}
        </RouterLink>
        <h2 v-if="selectedPlatform">{{ selectedPlatform.name }}</h2>
      </div>
      <el-button v-if="selectedPlatform && canEdit" :disabled="busy || loadFailed" @click="openEdit(selectedPlatform, true)">
        {{ t('nasub.modelPlatforms.chooseCategories') }}
      </el-button>
    </header>
    <header v-else-if="!viewingPlatform" class="model-platforms__header">
      <div>
        <h2>{{ t('nasub.modelPlatforms.title') }}</h2>
        <p>{{ t('nasub.modelPlatforms.hint') }}</p>
      </div>
      <el-button v-if="canEdit" type="primary" :disabled="busy" @click="openCreate">
        <i class="ri-add-line" aria-hidden="true" />
        {{ t('nasub.modelPlatforms.add') }}
      </el-button>
    </header>

    <el-alert v-if="loadFailed" :title="t('nasub.modelPlatforms.loadFailed')" type="error" :closable="false" show-icon class="model-platforms__error">
      <el-button link type="primary" :disabled="loading" @click="load">{{ t('common.refresh') }}</el-button>
    </el-alert>

    <template v-if="viewingPlatform">
      <div v-if="selectedPlatform" class="model-platforms__toolbar">
        <el-input
          v-model="search"
          clearable
          :aria-label="t('nasub.modelPlatforms.searchCategories')"
          :placeholder="t('nasub.modelPlatforms.searchCategories')"
        >
          <template #prefix><i class="ri-search-line" aria-hidden="true" /></template>
        </el-input>
        <el-button v-if="canEdit" type="primary" :disabled="busy || loadFailed" @click="categoryDialog?.openCreate()">
          {{ t('nasub.modelPlatforms.createCategory') }}
        </el-button>
      </div>
      <el-table
        v-if="selectedPlatform"
        :data="filteredCategories"
        row-key="code"
        :empty-text="t(search.trim() ? 'nasub.typeModels.noMatchingCategories' : 'nasub.modelPlatforms.noCategories')"
      >
        <el-table-column prop="name" :label="t('nasub.modelPlatforms.categoryName')" min-width="155" />
        <el-table-column prop="code" :label="t('nasub.modelPlatforms.categoryCode')" min-width="155">
          <template #default="{ row }"><code>{{ row.code }}</code></template>
        </el-table-column>
        <el-table-column :label="t('nasub.modelPlatforms.categoryModels')" min-width="220">
          <template #default="{ row }">
            <details v-if="row.models.length > 3" :key="row.code" class="model-platforms__models">
              <summary>{{ row.models.slice(0, 2).join(', ') }} <small>+{{ row.models.length - 2 }}</small></summary>
              <span>{{ row.models.slice(2).join(', ') }}</span>
            </details>
            <span v-else class="model-platforms__models">{{ row.models.join(', ') || '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canEdit" :label="t('common.actions')" width="120" align="center">
          <template #default="{ row }">
            <el-button link type="primary" :disabled="busy || loadFailed" @click="categoryDialog?.openEdit(row)">
              {{ t('nasub.modelPlatforms.editRow') }}
            </el-button>
            <el-button link type="danger" :disabled="busy || loadFailed" @click="detachCategory(selectedPlatform, row)">
              {{ t('nasub.modelPlatforms.detachCategory') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>
      <el-empty
        v-else-if="!loading && !loadFailed"
        :description="t('nasub.modelPlatforms.platformNotFound')"
      />
      <PlatformCategoryForm
        v-if="selectedPlatform && canEdit"
        :key="selectedPlatform.id"
        ref="categoryDialog"
        :platform-id="selectedPlatform.id"
        @created="categoryCreated"
        @renamed="(code, name) => emit('categoryRenamed', code, name)"
      />
    </template>
    <div v-else-if="platforms.length" class="model-platforms__grid">
      <article v-for="platform in platforms" :key="platform.id" class="model-platform-card" :aria-label="platform.name">
        <div class="model-platform-card__header">
          <div class="model-platform-card__identity">
            <h3>
              <RouterLink
                class="model-platform-card__link"
                :to="platformLocation(platform.id)"
                :aria-label="t('nasub.modelPlatforms.viewNamed', { name: platform.name })"
              >
                {{ platform.name }} <i class="ri-arrow-right-s-line" aria-hidden="true" />
              </RouterLink>
            </h3>
            <code v-if="platform.code">{{ platform.code }}</code>
          </div>
          <div class="model-platform-card__actions">
            <el-switch
              class="model-platform-card__switch"
              :model-value="platform.enabled !== false"
              :aria-label="t('nasub.modelPlatforms.statusNamed', { name: platform.name })"
              :disabled="!canEdit || busy || loadFailed"
              :loading="statusUpdating === platform.id"
              @update:model-value="(enabled: boolean) => changePlatformStatus(platform, enabled)"
            >
              <template #active>
                <span aria-hidden="true">{{ t(platform.enabled === false ? 'nasub.modelPlatforms.disabled' : 'nasub.modelPlatforms.enabled') }}</span>
              </template>
            </el-switch>
            <el-button
              v-if="canEdit"
              text
              :disabled="busy"
              :aria-label="t('nasub.modelPlatforms.editNamed', { name: platform.name })"
              :title="t('nasub.modelPlatforms.edit')"
              @click="openEdit(platform)"
            ><i class="ri-edit-line" aria-hidden="true" /></el-button>
            <el-button
              v-if="canEdit"
              text
              type="danger"
              :disabled="busy"
              :aria-label="t('nasub.modelPlatforms.deleteNamed', { name: platform.name })"
              :title="t('common.delete')"
              @click="removePlatform(platform)"
            ><i class="ri-delete-bin-line" aria-hidden="true" /></el-button>
          </div>
        </div>
        <p class="model-platform-card__count">{{ t('nasub.modelPlatforms.categoryCount', { count: platform.categoryCodes.length }) }}</p>
        <ul v-if="platform.categoryCodes.length" class="model-platform-card__categories">
          <li v-for="code in platform.categoryCodes" :key="code">
            <span>{{ categoriesByCode.get(code)?.name ?? code }}</span>
            <code>({{ code }})</code>
          </li>
        </ul>
        <p v-else class="model-platform-card__empty">{{ t('nasub.modelPlatforms.noCategories') }}</p>
      </article>
    </div>
    <el-empty v-else-if="!loading && !loadFailed" :description="t('nasub.modelPlatforms.empty')" />

    <el-dialog
      v-model="form.visible"
      :title="choosingCategories ? t('nasub.modelPlatforms.chooseCategories') : form.title"
      width="min(600px, calc(100vw - 32px))"
      append-to-body
      :close-on-click-modal="false"
      :close-on-press-escape="!form.submitting"
      :show-close="!form.submitting"
      class="ga-dlg model-platform-dialog"
      @closed="form.reset"
    >
      <el-form :ref="form.bindFormRef" :model="form.model" :rules="form.rules" :disabled="form.submitting || loading || !canEdit" label-position="top" @submit.prevent="submit">
        <el-form-item v-if="!choosingCategories" :label="t('nasub.modelPlatforms.name')" prop="name">
          <el-input v-model="form.model.name" :aria-label="t('nasub.modelPlatforms.name')" :placeholder="t('nasub.modelPlatforms.namePlaceholder')" maxlength="80" show-word-limit />
        </el-form-item>
        <el-form-item v-if="!choosingCategories" :label="t('nasub.modelPlatforms.code')" prop="code">
          <el-input
            v-model="form.model.code"
            :aria-label="t('nasub.modelPlatforms.code')"
            :placeholder="t(form.isEdit ? 'nasub.modelPlatforms.codeEditPlaceholder' : 'nasub.modelPlatforms.codePlaceholder')"
            maxlength="64"
            show-word-limit
          />
        </el-form-item>
        <el-form-item :label="t('nasub.modelPlatforms.categories')" prop="categoryCodes">
          <div class="model-platform-picker">
            <p class="model-platform-picker__count">{{ t('nasub.modelPlatforms.selectedCount', { count: form.model.categoryCodes.length, total: categories.length }) }}</p>
            <el-checkbox-group v-model="form.model.categoryCodes" :aria-label="t('nasub.modelPlatforms.categories')" class="model-platform-picker__list">
              <section v-for="group in categoryGroups" :key="group.key" :aria-label="group.label" class="model-platform-picker__section">
                <h3 v-if="group.label">{{ group.label }}</h3>
                <div v-if="group.categories.length" class="model-platform-picker__options">
                  <el-checkbox
                    v-for="category in group.categories"
                    :id="`${pickerId}-${category.code}`"
                    :key="category.code"
                    :value="category.code"
                    class="model-platform-picker__option"
                  >
                    <span>{{ category.name }}</span>
                    <code>({{ category.code }})</code>
                  </el-checkbox>
                </div>
                <p v-else class="model-platform-card__empty">{{ group.empty }}</p>
              </section>
            </el-checkbox-group>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button :disabled="form.submitting" @click="form.close">{{ t('common.cancel') }}</el-button>
        <el-button v-if="canEdit" type="primary" :loading="form.submitting" :disabled="loading" @click="submit">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onActivated, onMounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import {
  createModelPlatform, deleteModelPlatform, listModelPlatforms, removePlatformCategory, updateModelPlatform,
  updateModelPlatformStatus, type ModelPlatformItem
} from '@/api/nasub'
import { useForm, useRemove } from '@/composables'
import PlatformCategoryForm from './PlatformCategoryForm.vue'

const props = defineProps<{
  categories: { code: string; name: string; models: string[] }[]
  canEdit: boolean
}>()
const emit = defineEmits<{ categoryCreated: []; categoryRenamed: [code: string, name: string] }>()
const { t } = useI18n()
const route = useRoute()
const pickerId = useId()
const platforms = ref<ModelPlatformItem[]>([])
const loading = ref(false)
const loadFailed = ref(false)
const statusUpdating = ref<number>()
const categoryDialog = ref<InstanceType<typeof PlatformCategoryForm>>()
const choosingCategories = ref(false)
const search = ref('')
const categoriesByCode = computed(() => new Map(props.categories.map(category => [category.code, category])))
const viewingPlatform = computed(() => route.query.platform !== undefined)
const selectedPlatform = computed(() => platforms.value.find(platform => String(platform.id) === route.query.platform))
const detailCategories = computed(() => selectedPlatform.value?.categoryCodes.map(code =>
  categoriesByCode.value.get(code) ?? { code, name: code, models: [] }) ?? [])
const filteredCategories = computed(() => {
  const query = search.value.trim().toLowerCase()
  if (!query) return detailCategories.value
  return detailCategories.value.filter(({ name, code, models }) =>
    [name, code, ...models].some(text => text.toLowerCase().includes(query)))
})
watch(() => route.query.platform, () => { search.value = '' })
let loadRequest: Promise<void> | undefined

function categoryCreated() {
  search.value = ''
  emit('categoryCreated')
}

function platformLocation(id?: number) {
  return {
    path: route.path,
    query: { ...route.query, tab: 'platforms', platform: id === undefined ? undefined : String(id) }
  }
}

const overviewLocation = computed(() => platformLocation())

function load() {
  if (loadRequest) return loadRequest
  loading.value = true
  loadFailed.value = false
  loadRequest = (async() => {
    try {
      const { data } = await listModelPlatforms()
      platforms.value = data ?? []
    } catch {
      loadFailed.value = true
    } finally {
      loading.value = false
      loadRequest = undefined
    }
  })()
  return loadRequest
}

interface PlatformDraft { id?: number; name: string; code: string; categoryCodes: string[] }

function platformInput({ name, code, categoryCodes }: PlatformDraft) {
  return { name: name.trim(), code: code.trim().toLowerCase(), categoryCodes: [...new Set(categoryCodes)] }
}

const form = useForm<PlatformDraft, number>({
  defaultModel: () => ({ id: undefined, name: '', code: '', categoryCodes: [] }),
  idKey: 'id',
  rules: computed(() => ({
    name: [{
      validator: (_rule: unknown, value: string) => {
        const length = [...value.trim()].length
        return (length > 0 && length <= 80) || new Error(t('nasub.modelPlatforms.nameInvalid'))
      },
      trigger: 'blur'
    }],
    code: [{
      validator: (_rule: unknown, value: string) => {
        const code = value.trim()
        return !code || /^[a-z0-9][a-z0-9_-]{0,63}$/i.test(code) || new Error(t('nasub.modelPlatforms.codeInvalid'))
      },
      trigger: 'blur'
    }]
  })),
  title: {
    create: computed(() => t('nasub.modelPlatforms.add')),
    edit: computed(() => t('nasub.modelPlatforms.edit'))
  },
  api: {
    add: model => createModelPlatform(platformInput(model)),
    update: model => updateModelPlatform(model.id!, platformInput(model))
  },
  successMessage: () => t('nasub.modelPlatforms.saved'),
  onSuccess: load
})

const categoryGroups = computed(() => {
  if (!form.isEdit) {
    return [{ key: 'all', label: undefined, categories: props.categories, empty: t('nasub.modelPlatforms.categoriesEmpty') }]
  }
  const selected = new Set(form.model.categoryCodes)
  return [
    {
      key: 'added',
      label: t('nasub.modelPlatforms.addedCategories'),
      categories: props.categories.filter(category => selected.has(category.code)),
      empty: t('nasub.modelPlatforms.noCategories')
    },
    {
      key: 'unadded',
      label: t('nasub.modelPlatforms.unaddedCategories'),
      categories: props.categories.filter(category => !selected.has(category.code)),
      empty: t('nasub.modelPlatforms.noUnaddedCategories')
    }
  ]
})

watch(() => form.model.categoryCodes, async() => {
  const focused = document.activeElement
  if (!form.isEdit || !focused?.id.startsWith(`${pickerId}-`) || !focused.matches(':focus-visible')) return
  // Moving to another section remounts the focused checkbox.
  await nextTick()
  document.getElementById(focused.id)?.focus()
})

const deleteName = ref('')
const { remove, removing } = useRemove({
  api: ids => deleteModelPlatform(Number(ids[0])),
  confirmText: () => t('nasub.modelPlatforms.deleteConfirm', { name: deleteName.value }),
  onSuccess: load
})
const detachTarget = ref<{ platform: ModelPlatformItem; name: string }>()
const { remove: detach, removing: detaching } = useRemove({
  api: ids => removePlatformCategory(detachTarget.value!.platform.id, String(ids[0])),
  confirmText: () => t('nasub.modelPlatforms.detachConfirm', {
    platform: detachTarget.value?.platform.name, category: detachTarget.value?.name
  }),
  successMessage: null,
  onSuccess: load
})
const busy = computed(() => loading.value || form.submitting || removing.value || detaching.value || statusUpdating.value !== undefined)

async function detachCategory(platform: ModelPlatformItem, category: { code: string; name: string }) {
  if (!props.canEdit || busy.value || detachTarget.value) return
  detachTarget.value = { platform, name: category.name }
  try {
    await detach(category.code)
  } finally {
    detachTarget.value = undefined
  }
}

async function changePlatformStatus(platform: ModelPlatformItem, enabled: boolean) {
  if (!props.canEdit || busy.value || loadFailed.value || (platform.enabled !== false) === enabled) return
  statusUpdating.value = platform.id
  try {
    const { data } = await updateModelPlatformStatus(platform.id, enabled)
    const current = platforms.value.find(item => item.id === platform.id)
    if (current) current.enabled = data.enabled
  } catch {
    // The request interceptor shows the error. Leave the switch at its last confirmed value.
  } finally {
    statusUpdating.value = undefined
  }
}

async function openCreate() {
  if (!props.canEdit || busy.value) return
  await load()
  if (!loadFailed.value) {
    choosingCategories.value = false
    form.openCreate()
  }
}

async function openEdit(platform: ModelPlatformItem, categoriesOnly = false) {
  if (!props.canEdit || busy.value) return
  await load()
  const current = platforms.value.find(item => item.id === platform.id)
  if (!loadFailed.value && current) {
    choosingCategories.value = categoriesOnly
    await form.openEdit({ id: current.id, name: current.name, code: current.code ?? '', categoryCodes: [...current.categoryCodes] })
  }
}

async function submit() {
  if (!props.canEdit || removing.value || loading.value) return
  await form.submit()
}

async function removePlatform(platform: ModelPlatformItem) {
  if (!props.canEdit || busy.value) return
  deleteName.value = platform.name
  await remove(platform.id)
}

onMounted(load)
onActivated(load)
</script>

<style scoped>
.model-platforms__header { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; margin-bottom: 20px; }
.model-platforms__header h2 { margin: 0; color: var(--ga-text-1); font-size: 18px; font-weight: 650; }
.model-platforms__header p { margin: 6px 0 0; color: var(--ga-text-3); font-size: 13px; line-height: 1.6; }
.model-platforms__header > .el-button { flex-shrink: 0; }
.model-platforms__header > .el-button i { margin-inline-end: 6px; font-size: 16px; }
.model-platforms__error { margin-bottom: 18px; }
.model-platforms__detail-header, .model-platforms__toolbar { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: center; gap: 12px; margin-bottom: 14px; }
.model-platforms__detail-title { display: flex; align-items: center; gap: 12px; min-width: 0; }
.model-platforms__detail-title h2 { margin: 0; color: var(--ga-text-1); font-size: 16px; overflow-wrap: anywhere; }
.model-platforms__back { display: inline-flex; flex-shrink: 0; align-items: center; gap: 6px; padding: 5px 12px; border: 1px solid var(--el-border-color); border-radius: var(--ga-radius); color: var(--ga-text-2); }
.model-platforms__back:hover { border-color: var(--el-color-primary); color: var(--el-color-primary); }
.model-platforms__toolbar .el-input { width: min(220px, 100%); }
.model-platforms__models { overflow-wrap: anywhere; }
.model-platforms__models summary { cursor: pointer; }
.model-platforms__models small { color: var(--el-color-primary); white-space: nowrap; }
.model-platforms__grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(280px, 100%), 1fr)); gap: 16px; }
.model-platform-card { position: relative; min-width: 0; padding: 18px; border: 1px solid var(--ga-border-light); border-radius: var(--ga-radius-lg); background: var(--ga-bg-container); }
.model-platform-card:hover { border-color: var(--el-color-primary-light-5); }
.model-platform-card__link { color: inherit; }
.model-platform-card__link i { color: var(--ga-text-3); vertical-align: middle; }
.model-platform-card__link:hover, .model-platform-card__link:focus-visible { color: var(--el-color-primary); }
.model-platform-card__link::after { content: ''; position: absolute; inset: 0; border-radius: var(--ga-radius-lg); }
.model-platform-card__link:focus-visible::after { outline: 2px solid var(--el-color-primary); outline-offset: 2px; }
.model-platform-card__header { display: flex; justify-content: space-between; align-items: flex-start; gap: 12px; }
.model-platform-card__identity { display: flex; flex-wrap: wrap; align-items: baseline; gap: 0 8px; min-width: 0; }
.model-platform-card__identity code { color: var(--ga-text-3); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.model-platform-card__header h3 { margin: 3px 0; color: var(--ga-text-1); font-size: 16px; font-weight: 600; line-height: 1.5; overflow-wrap: anywhere; }
.model-platform-card__actions { position: relative; z-index: 1; display: flex; align-items: center; gap: 2px; flex-shrink: 0; }
.model-platform-card__switch {
  --el-switch-off-color: var(--ga-text-3);
  height: 30px;
  margin-inline-end: 6px;
}
.model-platform-card__switch :deep(.el-switch__core) { min-width: 36px; }
.model-platform-card__switch :deep(.el-switch__label--right) {
  display: inline-flex;
  align-items: center;
  min-inline-size: 2em;
  margin-inline-start: 6px;
  color: var(--ga-text-2);
  font-size: 12px;
}
.model-platform-card__switch :deep(.el-switch__label--right > span) { font-size: inherit; }
.model-platform-card__actions .el-button { width: 30px; height: 30px; margin: 0; padding: 0; }
.model-platform-card__actions i { font-size: 16px; }
.model-platform-card__count { margin: 12px 0 10px; color: var(--ga-text-3); font-size: 12px; }
.model-platform-card__categories { display: flex; flex-wrap: wrap; gap: 6px; margin: 0; padding: 0; list-style: none; }
.model-platform-card__categories li { max-width: 100%; padding: 4px 8px; border-radius: 6px; background: var(--ga-bg-subtle); color: var(--ga-text-2); font-size: 12px; line-height: 1.5; overflow-wrap: anywhere; }
.model-platform-card__categories code { margin-inline-start: 4px; color: var(--ga-text-3); font-size: 11px; }
.model-platform-card__empty { margin: 8px 0 0; color: var(--ga-text-3); font-size: 12px; line-height: 1.6; }
.model-platform-picker { width: 100%; min-width: 0; }
.model-platform-picker__count { margin: 0 0 10px; color: var(--ga-text-3); font-size: 12px; line-height: 1.5; }
.model-platform-picker__list { max-height: 340px; padding: 3px; overflow-y: auto; }
.model-platform-picker__section + .model-platform-picker__section { margin-top: 14px; padding-top: 12px; border-top: 1px solid var(--ga-border-light); }
.model-platform-picker__section h3 { margin: 0 0 8px; color: var(--ga-text-1); font-size: 13px; font-weight: 600; line-height: 1.5; }
.model-platform-picker__options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px; }
.model-platform-picker__option { height: auto; min-height: 38px; margin: 0; padding: 7px 8px; border: 1px solid var(--ga-border-light); border-radius: 7px; background: var(--ga-bg-container); }
.model-platform-picker__option :deep(.el-checkbox__label) { min-width: 0; white-space: normal; overflow-wrap: anywhere; line-height: 1.5; }
.model-platform-picker__option code { display: block; color: var(--ga-text-3); font-size: 11px; }
.model-platform-picker__option.is-disabled { background: var(--ga-bg-subtle); }
:global(.model-platform-dialog) { max-width: min(600px, calc(100vw - 32px)); }
@media (max-width: 575px) {
  .model-platforms__header { align-items: stretch; flex-direction: column; gap: 12px; }
  .model-platforms__header > .el-button { align-self: flex-end; }
  .model-platform-picker__options { grid-template-columns: minmax(0, 1fr); }
}
</style>
