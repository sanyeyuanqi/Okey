<template>
  <el-drawer
    :model-value="true"
    :title="pool.name"
    size="min(100%, max(1200px, 68.25%))"
    class="pool-rules-drawer"
    append-to-body
    :before-close="beforeClose"
    :show-close="!saving"
    @closed="emit('close')"
  >
    <template #header="{ titleId }">
      <h2 :id="titleId" class="drawer-title">{{ pool.name }} <small>#{{ pool.id }}</small></h2>
    </template>
    <el-tabs v-model="tab" class="rule-tabs" :class="{ 'show-summary': tab === 'rules' }">
      <div v-if="tab === 'rules'" class="rule-summary">
        <span>{{ t('nasub.pools.acceptedCount', { count: accepted.length }) }}</span>
        <span v-if="pool.intake_updated_at">
          {{ t('nasub.pools.lastChange') }} · <DateCell :value="pool.intake_updated_at" pattern="{y}-{m}-{d} {h}:{i}" /> {{ pool.intake_updated_by }}
        </span>
      </div>
      <el-tab-pane :label="t('nasub.pools.pushRules')" name="rules">
        <div class="rule-order">
          <label>
            {{ t('nasub.pools.priority') }}
            <el-input-number
              v-model="priority"
              :aria-label="t('nasub.pools.priority')"
              :disabled="!editable || saving || awaitingReload"
              :placeholder="t('nasub.pools.inherit')"
              :min="1"
              :max="2147483647"
              :precision="0"
              :controls="false"
              :value-on-clear="null"
            />
          </label>
          <label>
            {{ t('nasub.pools.weight') }}
            <el-input-number
              v-model="weight"
              :aria-label="t('nasub.pools.weight')"
              :disabled="!editable || saving || awaitingReload"
              :placeholder="t('nasub.pools.inherit')"
              :min="1"
              :max="2147483647"
              :precision="0"
              :controls="false"
              :value-on-clear="null"
            />
          </label>
        </div>

        <div class="category-heading">
          <h3>{{ t('nasub.pools.receiving') }} <small>{{ accepted.length }}</small></h3>
          <div class="category-controls">
            <el-radio-group v-model="mode" size="small" :disabled="!editable || saving || awaitingReload" :aria-label="t('nasub.pools.receiving')" @change="changeMode">
              <el-radio value="all">{{ t('nasub.pools.receiveAll') }}</el-radio>
              <el-radio value="selected">{{ t('nasub.pools.selectCategories') }}</el-radio>
            </el-radio-group>
            <el-dropdown v-if="editable" trigger="click" :disabled="saving || awaitingReload || !available.length" @command="addCategory">
              <el-button size="small" :disabled="saving || awaitingReload || !available.length" :icon="Plus">{{ t('nasub.pools.addCategory') }}</el-button>
              <template #dropdown>
                <el-dropdown-menu class="rule-add-menu">
                  <el-dropdown-item v-for="item in available" :key="item.code" :command="item.code">{{ item.name }}</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </div>
        <div class="category-scroll">
          <table class="category-table" :aria-label="t('nasub.pools.receiving')">
            <thead><tr>
              <th scope="col">{{ t('nasub.pools.category') }}</th>
              <th scope="col">{{ t('nasub.pools.buildMode') }}</th>
              <th scope="col">{{ t('nasub.pools.duplicateKeys') }}</th>
              <th scope="col" class="group-column">{{ t('nasub.pools.upstreamGroup') }}</th>
              <th scope="col" class="model-column">
                <el-tooltip :content="t('nasub.pools.excludedModelsHint')" placement="top">
                  <span class="exclusions-label" tabindex="0">
                    {{ t('nasub.pools.excludedModels') }}<el-icon aria-hidden="true"><QuestionFilled /></el-icon>
                  </span>
                </el-tooltip>
              </th>
              <th scope="col" class="centered-cell">{{ t('nasub.pools.discount') }}</th>
              <th v-if="editable" scope="col"><span class="sr-only">{{ t('common.delete') }}</span></th>
            </tr></thead>
            <tbody>
              <tr v-for="item in accepted" :key="item.code">
                <th scope="row">{{ item.name }}</th>
                <td><span class="fixed-rule"><el-icon aria-hidden="true"><Lock /></el-icon>{{ t('nasub.pools.aggregate') }}</span></td>
                <td>
                  <div class="duplicate-policy">
                    <el-switch
                      v-if="editable"
                      v-model="rules[item.code].rejectDuplicateKey"
                      :active-value="false"
                      :inactive-value="true"
                      :disabled="saving || awaitingReload"
                      :aria-label="t('nasub.pools.acceptDuplicateFor', { name: item.name })"
                      size="small"
                    />
                    <span>{{ t(rules[item.code].rejectDuplicateKey ? 'nasub.pools.rejectDuplicate' : 'nasub.pools.acceptDuplicate') }}</span>
                  </div>
                </td>
                <td>
                  <el-select
                    v-if="editable"
                    :model-value="rules[item.code].upstream_groups"
                    multiple
                    filterable
                    allow-create
                    default-first-option
                    :reserve-keyword="false"
                    :loading="groupStatus === 'loading'"
                    :disabled="saving || awaitingReload"
                    size="small"
                    class="rule-picker group-picker"
                    :placeholder="t('nasub.pools.groupPlaceholder')"
                    :aria-label="item.name + ' ' + t('nasub.pools.upstreamGroup')"
                    @keydown.backspace.capture.stop
                    @visible-change="(open: boolean) => open && loadGroups()"
                    @update:model-value="(values: string[]) => selectGroups(item.code, values)"
                  >
                    <template #tag><PoolRuleTags :values="rules[item.code].upstream_groups" /></template>
                    <el-option v-for="group in groupOptions(item.code)" :key="group" :value="group" :label="group" />
                  </el-select>
                  <div v-else-if="rules[item.code].upstream_groups.length" class="group-tags">
                    <PoolRuleTags :values="rules[item.code].upstream_groups" readonly />
                  </div>
                  <template v-else>—</template>
                </td>
                <td>
                  <el-select
                    v-if="editable"
                    v-model="rules[item.code].excluded_models"
                    class="rule-picker model-picker"
                    size="small"
                    multiple
                    filterable
                    :reserve-keyword="false"
                    :disabled="saving || awaitingReload"
                    :aria-label="item.name + ' ' + t('nasub.pools.excludedModels')"
                    :placeholder="t('nasub.pools.excludedModelsPlaceholder')"
                    @keydown.backspace.capture.stop
                  >
                    <template #tag><PoolRuleTags :values="rules[item.code].excluded_models" /></template>
                    <el-option v-for="id in modelOptions[item.code]" :key="id" :value="id" :label="id" />
                  </el-select>
                  <div v-else-if="rules[item.code].excluded_models.length" class="group-tags model-tags">
                    <PoolRuleTags :values="rules[item.code].excluded_models" readonly />
                  </div>
                  <template v-else>—</template>
                </td>
                <td class="centered-cell">
                  <el-input-number
                    v-if="editable"
                    v-model="rules[item.code].discount"
                    size="small"
                    :disabled="saving || awaitingReload"
                    :min="discountMin"
                    :max="discountMax"
                    :precision="2"
                    :step="0.01"
                    :controls="false"
                    :value-on-clear="1"
                    :aria-label="item.name + ' ' + t('nasub.pools.discount')"
                  />
                  <template v-else>{{ (rules[item.code].discount ?? 1).toFixed(2) }}</template>
                </td>
                <td v-if="editable" class="remove-cell">
                  <el-button
                    link
                    :icon="Close"
                    :disabled="saving || awaitingReload"
                    :title="t('nasub.pools.removeCategory', { name: item.name })"
                    :aria-label="t('nasub.pools.removeCategory', { name: item.name })"
                    @click="removeCategory(item.code)"
                  />
                </td>
              </tr>
              <tr v-if="!accepted.length"><td :colspan="editable ? 7 : 6" class="empty-cell">{{ t('nasub.pools.noCategories') }}</td></tr>
            </tbody>
          </table>
        </div>
        <p v-if="groupStatus === 'error' || groupStatus === 'empty'" class="group-status" role="status">
          {{ t(groupStatus === 'error' ? 'nasub.pools.groupsLoadFailed' : 'nasub.pools.groupsEmpty') }}
          <el-button v-if="groupStatus === 'error'" link type="primary" @click="retryGroups">{{ t('nasub.pools.retryGroups') }}</el-button>
        </p>
      </el-tab-pane>
      <el-tab-pane :label="t('nasub.pools.changeHistory')" name="history" lazy>
        <PoolRuleHistory v-if="tab === 'history'" :pool-id="pool.id" :categories="options" />
      </el-tab-pane>
    </el-tabs>
    <template #footer>
      <div class="rules-footer">
        <span>{{ t('nasub.pools.saveOnlyHint') }}</span>
        <div v-if="editable && tab === 'rules'" class="footer-actions">
          <el-button v-if="reloadOffered" :disabled="saving" @click="reload">{{ t('nasub.pools.reload') }}</el-button>
          <el-button :disabled="saving || awaitingReload || !modified" @click="reset">{{ t('nasub.pools.undoRules') }}</el-button>
          <el-button type="primary" :disabled="!canSave" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
        </div>
      </div>
    </template>
  </el-drawer>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Close, Lock, Plus, QuestionFilled } from '@element-plus/icons-vue'
import { getPool, getPoolUpstreamGroups, updatePool, type PoolCategoryRuleInput, type PoolControl, type PoolView } from '@/api/nasub'
import { readUpstreamGroups, sameSelection } from './upstreamGroups'
import DateCell from '@/components/DateCell/index.vue'
import PoolRuleHistory from './PoolRuleHistory.vue'
import PoolRuleTags from './PoolRuleTags.vue'

const props = defineProps<{ pool: PoolView; editable: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const pool = ref(props.pool)
const tab = ref('rules')
const saving = ref(false)
const reloadOffered = ref(false)
const awaitingReload = ref(false)
const groupMax = 255
const groupStatus = ref<'idle' | 'loading' | 'ready' | 'empty' | 'error'>('idle')
const directory = ref<string[]>([])
const discountMin = 0.01
const discountMax = 10
const mode = ref<'all' | 'selected'>('all')
const selected = ref<string[]>([])
const rules = ref<Record<string, Required<PoolCategoryRuleInput>>>({})
const priority = ref<number>()
const weight = ref<number>()
const options = computed(() => {
  const byCode = new Map((pool.value.category_options ?? []).map(item => [item.code, item]))
  for (const code of pool.value.accepted_categories ?? []) {
    if (!byCode.has(code)) byCode.set(code, { code, name: code })
  }
  return [...byCode.values()]
})
const accepted = computed(() => options.value.filter(item => mode.value === 'all' || selected.value.includes(item.code)))
const available = computed(() => options.value.filter(item => !accepted.value.some(acceptedItem => acceptedItem.code === item.code)))
// Keep saved exclusions visible and removable even after a model is disabled.
const modelOptions = computed(() => Object.fromEntries(options.value.map(item => [
  item.code, [...new Set([...(item.models ?? []), ...(pool.value.category_rules?.[item.code]?.excluded_models ?? [])])]
])))

function reset() {
  const site = pool.value
  mode.value = site.accepted_categories == null ? 'all' : 'selected'
  selected.value = [...(site.accepted_categories ?? options.value.map(item => item.code))]
  priority.value = site.push_priority ?? undefined
  weight.value = site.push_weight ?? undefined
  // Keep overrides for deselected categories as well, so re-adding them restores their settings.
  rules.value = Object.fromEntries(Object.entries(site.category_rules ?? {}).map(([code, rule]) => [
    code, {
      upstream_groups: readUpstreamGroups(rule), excluded_models: [...(rule.excluded_models ?? [])],
      discount: rule.discount, rejectDuplicateKey: rule.rejectDuplicateKey ?? false
    }
  ]))
  for (const item of options.value) rules.value[item.code] ??= { upstream_groups: [], excluded_models: [], discount: 1, rejectDuplicateKey: false }
}
reset()

// The drawer is keyed by pool ID. All category inputs share one lazy lookup for this instance.
async function loadGroups() {
  if (groupStatus.value !== 'idle') return
  groupStatus.value = 'loading'
  try {
    const { data } = await getPoolUpstreamGroups(pool.value.id)
    directory.value = data
    groupStatus.value = data.length ? 'ready' : 'empty'
  } catch {
    groupStatus.value = 'error'
  }
}

function groupOptions(code: string) {
  return [...new Set([...directory.value, ...rules.value[code].upstream_groups])]
}

function selectGroups(code: string, values: string[]) {
  const groups = [...new Set(values.map(value => value.trim()).filter(Boolean))]
  if (groups.some(group => [...group].length > groupMax || /\p{Cc}/u.test(group))) {
    ElMessage.warning(t('nasub.pools.invalidGroupName', { max: groupMax }))
    return
  }
  rules.value[code].upstream_groups = groups
}

function retryGroups() {
  if (groupStatus.value !== 'error') return
  groupStatus.value = 'idle'
  void loadGroups()
}

function changeMode(value: string | number | boolean | undefined) {
  if (value === 'all') selected.value = options.value.map(item => item.code)
}
function removeCategory(code: string) {
  selected.value = accepted.value.map(item => item.code).filter(item => item !== code)
  mode.value = 'selected'
}
function addCategory(code: string) {
  if (!selected.value.includes(code)) selected.value.push(code)
}

const changes = computed(() => {
  const patch: Partial<PoolControl> = {}
  const site = pool.value
  const original = site.accepted_categories ?? null
  const codes = accepted.value.map(item => item.code)
  if (mode.value === 'all' ? original !== null : original === null || codes.length !== original.length || codes.some(code => !original.includes(code))) {
    patch.accepted_categories = mode.value === 'all' ? null : codes
  }
  if ((priority.value ?? null) !== (site.push_priority ?? null)) patch.push_priority = priority.value ?? null
  if ((weight.value ?? null) !== (site.push_weight ?? null)) patch.push_weight = weight.value ?? null
  const overrides: Record<string, PoolCategoryRuleInput> = {}
  let rulesChanged = false
  for (const [code, draft] of Object.entries(rules.value)) {
    const previous = site.category_rules?.[code]
    const groups = draft.upstream_groups
    const previousGroups = readUpstreamGroups(previous)
    const excluded = draft.excluded_models
    const previousExcluded = previous?.excluded_models ?? []
    const includeExclusions = excluded.length > 0 || previousExcluded.length > 0
    const discount = draft.discount ?? 1
    const duplicateChanged = draft.rejectDuplicateKey !== (previous?.rejectDuplicateKey ?? false)
    if (groups.length || discount !== 1 || previousGroups.length || draft.rejectDuplicateKey || duplicateChanged || includeExclusions) {
      overrides[code] = { upstream_groups: groups, discount, rejectDuplicateKey: draft.rejectDuplicateKey }
      if (includeExclusions) overrides[code].excluded_models = excluded
    }
    if (duplicateChanged || !sameSelection(groups, previousGroups) || !sameSelection(excluded, previousExcluded) || discount !== (previous?.discount ?? 1)) {
      rulesChanged = true
    }
  }
  if (rulesChanged) patch.category_rules = overrides
  return patch
})
const modified = computed(() => Object.keys(changes.value).length > 0)
const canSave = computed(() => !awaitingReload.value && (modified.value || pool.value.intake_configured === false))

async function mayDiscard() {
  if (!modified.value || awaitingReload.value) return true
  try {
    await ElMessageBox.confirm(t('nasub.pools.discardRuleHint'), t('nasub.pools.undoRules'), {
      confirmButtonText: t('nasub.pools.undoRules'), cancelButtonText: t('common.dialogCancel'), type: 'warning'
    })
    return true
  } catch {
    return false
  }
}

async function beforeClose(done: () => void) {
  if (!saving.value && await mayDiscard()) done()
}

async function refreshRules() {
  const { data } = await getPool(pool.value.id)
  pool.value = data
  reset()
  reloadOffered.value = false
  awaitingReload.value = false
}

async function reload() {
  if (saving.value || !(await mayDiscard())) return
  saving.value = true
  try {
    await refreshRules()
  } catch {
    reloadOffered.value = true
  } finally {
    saving.value = false
  }
}

async function save() {
  if (saving.value || !props.editable || !canSave.value) return
  const site = pool.value
  const patch: Partial<PoolControl> = { ...changes.value, intake_revision: site.intake_revision ?? 0 }
  if (site.intake_configured === false && !('accepted_categories' in patch)) {
    patch.accepted_categories = mode.value === 'all' ? null : accepted.value.map(item => item.code)
  }
  saving.value = true
  try {
    await updatePool(site.id, patch)
    emit('saved')
    ElMessage.success(t('nasub.pools.rulesSaved'))
    awaitingReload.value = true
    await refreshRules()
  } catch {
    // A conflict keeps the draft intact until the user reloads the current rules.
    reloadOffered.value = true
  } finally {
    saving.value = false
  }
}
</script>

<style scoped lang="scss">
.drawer-title { margin: 0; font-size: 17px; color: var(--el-text-color-primary); }
.drawer-title small, .category-heading small { margin-inline-start: 5px; color: var(--el-text-color-secondary); font-size: 13px; font-weight: 400; }
:global(.pool-rules-drawer .el-drawer__header) { margin: 0; padding: 16px 22px; border-bottom: 1px solid var(--el-border-color-lighter); }
:global(.pool-rules-drawer .el-drawer__body) { padding: 0 22px 20px; }
:global(.pool-rules-drawer .el-drawer__footer) { padding: 12px 20px; border-top: 1px solid var(--el-border-color-lighter); }
.rule-tabs {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  grid-template-areas: 'tabs summary' 'panel panel';
  align-items: center;
  row-gap: 12px;
  min-width: 0;
}
.rule-tabs::before { content: ''; grid-area: 1 / 1 / 2 / -1; align-self: end; height: 2px; background: var(--el-border-color-light); }
.rule-tabs :deep(.el-tabs__header) { grid-area: tabs; min-width: 0; margin: 0; }
.rule-tabs :deep(.el-tabs__content) { display: contents; }
.rule-tabs :deep(.el-tab-pane) { grid-area: panel; min-width: 0; }
.rule-summary {
  grid-area: summary;
  display: flex;
  justify-content: flex-end;
  flex-wrap: wrap;
  gap: 2px 16px;
  padding-inline-start: 12px;
  text-align: end;
  overflow-wrap: anywhere;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}
.rule-order, .category-heading, .category-controls, .rules-footer, .footer-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 8px 16px; }
.rule-order { border: 1px solid var(--el-border-color-light); border-radius: 6px; padding: 10px 14px; font-size: 13px; }
.rule-order label { display: flex; align-items: center; gap: 6px; color: var(--el-text-color-secondary); }
.rule-order .el-input-number { width: 108px; }
.rule-order :deep(.el-input-number .el-input__inner) { text-align: start; }
.category-heading { justify-content: space-between; margin: 20px 0 10px; }
.category-heading h3 { margin: 0; font-size: 15px; color: var(--el-text-color-primary); }
.category-controls .el-radio { margin-right: 12px; }
.category-scroll { container-type: inline-size; overflow-x: auto; border: 1px solid var(--el-border-color-light); border-radius: 6px; }
.category-table { width: 100%; min-width: 850px; border-collapse: collapse; font-size: 13px; text-align: start; }
.category-table td, .category-table th { padding: 10px 12px; border-bottom: 1px solid var(--el-border-color-lighter); text-align: start; }
.category-table .centered-cell { text-align: center; }
.category-table thead th { background: var(--el-fill-color-light); color: var(--el-text-color-secondary); font-weight: 500; }
.category-table tbody th { font-weight: 600; }
.category-table tbody tr:last-child > * { border-bottom: 0; }
.category-table .el-input { max-width: 190px; min-width: 100px; }
.exclusions-label { display: inline-flex; align-items: center; gap: 4px; cursor: help; }
.group-column, .model-column { box-sizing: content-box; }
.group-column, .group-picker { width: clamp(150px, 22cqi, 330px); }
.model-column, .model-picker { width: clamp(168px, 29cqi, 480px); }
.rule-picker :deep(.el-select__selection) { justify-content: flex-start; margin-left: 0; }
.rule-picker :deep(.el-select__selection:has(.el-select__input-calculator:empty)) { flex-wrap: nowrap; }
.group-tags { display: flex; gap: 4px; }
.group-status { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin: 8px 0 0; font-size: 13px; color: var(--el-text-color-secondary); }
.category-table .el-input-number { width: 83px; }
.category-table .remove-cell { width: 34px; }
.category-table .empty-cell { text-align: center; padding: 24px; color: var(--el-text-color-secondary); }
.fixed-rule { display: inline-flex; align-items: center; gap: 4px; }
.duplicate-policy { display: inline-flex; align-items: center; gap: 6px; white-space: nowrap; }
.fixed-rule .el-icon { color: var(--el-text-color-secondary); }
.rules-footer { justify-content: space-between; font-size: 12px; text-align: start; color: var(--el-text-color-secondary); }
.footer-actions { gap: 8px; margin-inline-start: auto; }
.footer-actions .el-button { margin: 0; }
:global(.rule-add-menu) { max-height: 45vh; overflow-y: auto; }
.sr-only { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
@container (max-width: 900px) {
  .model-picker :deep(.el-select__wrapper) { padding-inline: 5px; }
  .model-picker :deep(.el-tag) { padding-inline: 4px; font-size: 11px; }
}
@media (max-width: 600px) {
  :global(.pool-rules-drawer .el-drawer__body) { padding: 0 12px 16px; }
  .rule-tabs.show-summary { grid-template-columns: minmax(0, 1fr); grid-template-areas: 'tabs' 'summary' 'panel'; }
  .rule-summary { padding-inline-start: 0; }
  .rule-order { gap: 8px; }
  .category-controls { gap: 6px; }
}
</style>

