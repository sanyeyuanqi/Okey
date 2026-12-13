<template>
  <section v-loading="loading" class="rule-history" :aria-label="t('nasub.pools.changeHistory')">
    <div v-if="failed" class="history-empty">
      {{ t('nasub.pools.historyLoadFailed') }}
      <el-button link type="primary" @click="load">{{ t('nasub.pools.reload') }}</el-button>
    </div>
    <div v-else-if="!entries.length && !loading" class="history-empty">{{ t('nasub.pools.noHistory') }}</div>
    <ol v-else class="history-list">
      <li v-for="row in entries" :key="row.id" class="history-entry">
        <header class="history-meta">
          <time :datetime="row.changed_at"><DateCell :value="row.changed_at" pattern="{y}-{m}-{d} {h}:{i}:{s}" /></time>
          <span class="history-editor"><i class="ri-user-3-line" aria-hidden="true" />{{ row.changed_by || '—' }}</span>
        </header>
        <ul class="history-details">
          <li v-for="(change, index) in describe(row)" :key="index" class="history-change">
            <div class="history-field">
              <strong v-if="change.category">{{ change.category }}</strong>
              <span>{{ change.label }}</span>
            </div>
            <ul v-if="change.delta" class="history-values" role="list">
              <li
                v-for="item in change.delta"
                :key="item.key"
                class="history-token"
                :class="item.added ? 'is-added' : 'is-removed'"
                :aria-label="t(item.added ? 'nasub.pools.historyAdded' : 'nasub.pools.historyRemoved', { value: item.text })"
              >
                <span aria-hidden="true">{{ item.added ? '+' : '−' }}</span>{{ item.text }}
              </li>
            </ul>
            <div v-else-if="change.current" class="history-values">
              <template v-if="change.previous">
                <span class="sr-only">{{ t('nasub.pools.historyBefore') }}</span>
                <span v-for="(value, i) in change.previous" :key="'old-' + i" class="history-value previous">{{ value }}</span>
                <span class="history-arrow" aria-hidden="true">→</span>
                <span class="sr-only">{{ t('nasub.pools.historyAfter') }}</span>
              </template>
              <span v-for="(value, i) in change.current" :key="'new-' + i" class="history-value">{{ value }}</span>
            </div>
          </li>
        </ul>
      </li>
    </ol>
    <el-pagination
      v-if="count > pageSize"
      :current-page="page"
      :page-size="pageSize"
      :total="count"
      small
      layout="prev, pager, next"
      @current-change="changePage"
    />
  </section>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getPoolRuleHistory, type PoolCategoryOption, type PoolRuleHistoryEntry } from '@/api/nasub'
import DateCell from '@/components/DateCell/index.vue'
import { readUpstreamGroups } from './upstreamGroups'

const props = defineProps<{ poolId: number; categories: PoolCategoryOption[] }>()
const { t } = useI18n()
const page = ref(1)
const pageSize = 10
const count = ref(0)
const entries = ref<PoolRuleHistoryEntry[]>([])
const loading = ref(false)
const failed = ref(false)
let sequence = 0

async function load() {
  const request = ++sequence
  loading.value = true
  failed.value = false
  try {
    const { data } = await getPoolRuleHistory(props.poolId, { pageIndex: page.value, pageSize })
    if (request !== sequence) return
    entries.value = data.list ?? []
    count.value = data.count
  } catch {
    if (request === sequence) failed.value = true
  } finally {
    if (request === sequence) loading.value = false
  }
}

function changePage(value: number) {
  page.value = value
  void load()
}

interface HistoryChange {
  label: string
  category?: string
  previous?: string[]
  current?: string[]
  delta?: { key: string; text: string; added: boolean }[]
}

function describe(row: PoolRuleHistoryEntry): HistoryChange[] {
  const { before, after } = row
  const changes: HistoryChange[] = []
  const categoryName = (code: string) => props.categories.find(option => option.code === code)?.name ?? code
  function addDelta(field: Pick<HistoryChange, 'label' | 'category'>, oldValues: string[], newValues: string[], name = (value: string) => value) {
    const oldSet = new Set(oldValues)
    const newSet = new Set(newValues)
    const delta = [
      ...[...newSet].filter(key => !oldSet.has(key)).map(key => ({ key, text: name(key), added: true })),
      ...[...oldSet].filter(key => !newSet.has(key)).map(key => ({ key, text: name(key), added: false }))
    ]
    if (delta.length) changes.push({ ...field, delta })
  }
  function addValue(label: string, oldValue: string, newValue: string, category?: string) {
    if (oldValue !== newValue) changes.push({ label, category, previous: before ? [oldValue] : undefined, current: [newValue] })
  }
  if (!before) changes.push({ label: t('nasub.pools.createdRules') })
  if (!before?.intake_configured && after.intake_configured) changes.push({ label: t('nasub.pools.confirmedRules') })
  if (!before || before.accept_new !== after.accept_new) {
    const state = (enabled: boolean) => t(enabled ? 'nasub.pools.enabledOnly' : 'nasub.pools.disabledOnly')
    addValue(t('nasub.pools.uploadSwitch'), before ? state(before.accept_new) : '', state(after.accept_new))
  }
  const receiving = t('nasub.pools.receiving')
  const oldCodes = before?.accepted_categories
  const newCodes = after.accepted_categories
  if (oldCodes != null && newCodes != null) {
    addDelta({ label: receiving }, oldCodes, newCodes, categoryName)
  } else if (!before || (oldCodes == null) !== (newCodes == null)) {
    const modeValues = (codes: string[] | null) => {
      if (codes == null) return [t('nasub.pools.receiveAll')]
      return codes.length ? codes.map(categoryName) : [t('nasub.pools.receiveNone')]
    }
    changes.push({ label: receiving, previous: before ? modeValues(before.accepted_categories) : undefined, current: modeValues(newCodes) })
  }
  const numberText = (value: number | null | undefined) => value == null ? t('nasub.pools.inherit') : String(value)
  addValue(t('nasub.pools.priority'), numberText(before?.push_priority), numberText(after.push_priority))
  addValue(t('nasub.pools.weight'), numberText(before?.push_weight), numberText(after.push_weight))
  const codes = new Set([...Object.keys(before?.category_rules ?? {}), ...Object.keys(after.category_rules ?? {})])
  const duplicatePolicy = (reject = false) => t(reject ? 'nasub.pools.rejectDuplicate' : 'nasub.pools.acceptDuplicate')
  for (const code of codes) {
    const oldRule = before?.category_rules?.[code]
    const newRule = after.category_rules?.[code]
    const category = categoryName(code)
    addValue(t('nasub.pools.duplicateKeys'), duplicatePolicy(oldRule?.rejectDuplicateKey), duplicatePolicy(newRule?.rejectDuplicateKey), category)
    addDelta({ label: t('nasub.pools.upstreamGroup'), category }, readUpstreamGroups(oldRule), readUpstreamGroups(newRule))
    addDelta({ label: t('nasub.pools.excludedModels'), category }, oldRule?.excluded_models ?? [], newRule?.excluded_models ?? [])
    addValue(t('nasub.pools.discount'), (oldRule?.discount ?? 1).toFixed(2), (newRule?.discount ?? 1).toFixed(2), category)
  }
  return changes.length ? changes : [{ label: t('nasub.pools.rulesSaved') }]
}
onMounted(load)
</script>

<style scoped>
.rule-history { min-height: 100px; container-type: inline-size; }
.history-empty { padding: 26px 12px; text-align: center; color: var(--el-text-color-secondary); }
.history-list, .history-details, .history-values { list-style: none; padding: 0; margin: 0; }
.history-list { margin-block: 16px; }
.history-entry { position: relative; padding: 0 0 22px 22px; }
.history-entry:last-child { padding-bottom: 0; }
.history-entry:not(:last-child)::before {
  content: '';
  position: absolute;
  inset: 10px auto -10px 4px;
  width: 1px;
  background: var(--el-border-color);
}
.history-entry::after {
  content: '';
  position: absolute;
  top: 6px;
  left: 0;
  width: 9px;
  height: 9px;
  box-sizing: border-box;
  border: 2px solid var(--el-color-primary);
  border-radius: 50%;
  background: var(--el-bg-color);
}
.history-meta, .history-editor { display: flex; align-items: center; }
.history-meta { flex-wrap: wrap; gap: 3px 14px; line-height: 21px; font-size: 13px; }
.history-meta time { color: var(--el-text-color-primary); font-weight: 600; font-variant-numeric: tabular-nums; }
.history-editor { gap: 5px; min-width: 0; color: var(--el-text-color-regular); overflow-wrap: anywhere; }
.history-details {
  margin-top: 8px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 7px;
  background: var(--el-bg-color);
  overflow: hidden;
}
.history-change {
  display: grid;
  grid-template-columns: clamp(130px, 23%, 195px) minmax(0, 1fr);
  align-items: center;
  column-gap: 16px;
  padding: 9px 14px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--el-text-color-regular);
}
.history-change + .history-change { border-top: 1px solid var(--el-border-color-lighter); }
.history-field { min-width: 0; font-weight: 500; overflow-wrap: anywhere; }
.history-field:only-child { grid-column: 1 / -1; }
.history-field strong { display: block; color: var(--el-text-color-primary); font-size: 13px; font-weight: 600; }
.history-field strong + span { font-size: 12px; font-weight: 400; }
.history-values { display: flex; flex-wrap: wrap; align-items: center; gap: 5px 6px; min-width: 0; }
.history-token, .history-value {
  box-sizing: border-box;
  max-width: 100%;
  padding: 2px 7px;
  border-radius: 4px;
  font-size: 12px;
  line-height: 18px;
  overflow-wrap: anywhere;
  white-space: normal;
}
.history-token > span { margin-inline-end: 4px; font-weight: 700; }
.is-added { background: var(--el-color-success-light-9); color: color-mix(in srgb, var(--el-color-success) 48%, var(--el-text-color-primary)); }
.is-removed { background: var(--el-color-danger-light-9); color: color-mix(in srgb, var(--el-color-danger) 48%, var(--el-text-color-primary)); }
.history-value { background: var(--el-fill-color-light); color: var(--el-text-color-primary); font-variant-numeric: tabular-nums; }
.history-value.previous, .history-arrow { background: transparent; color: var(--el-text-color-regular); }
.history-value.previous { padding-inline: 0; }
.sr-only { position: absolute; width: 1px; height: 1px; clip-path: inset(50%); overflow: hidden; white-space: nowrap; }
.el-pagination { justify-content: flex-end; margin: 12px 0; }
@container (max-width: 520px) {
  .history-entry { padding-inline-start: 18px; }
  .history-change { grid-template-columns: minmax(0, 1fr); gap: 5px; padding: 9px 10px; }
  .history-field strong { display: inline; margin-inline-end: 7px; }
}
</style>
