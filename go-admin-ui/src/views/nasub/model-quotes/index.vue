<template>
  <PageContainer card class="model-quotes-page">
    <header class="quotes-heading">
      <h1>{{ $t('modelQuotes.title') }}</h1>
      <el-button :loading="initialLoading || quoteTable.loading" @click="refreshAll"><i class="ri-refresh-line" />{{ $t('common.refresh') }}</el-button>
    </header>
    <el-alert type="info" show-icon :closable="false" :title="$t('modelQuotes.overviewHint')" />
    <el-alert v-if="initialFailed" type="error" :closable="false" :title="$t('modelQuotes.loadFailed')" />
    <el-alert v-else-if="!initialLoading && groups.length && !options.length" type="info" :closable="false" :title="$t('modelQuotes.optionsEmpty')" />
    <el-empty v-if="!initialLoading && !groups.length" :description="$t('modelQuotes.noGroups')">
      <p>{{ $t('modelQuotes.noGroupsHint') }}</p>
    </el-empty>
    <div v-else v-loading="initialLoading" class="quotes-layout">
      <aside class="quotes-groups">
        <el-input v-model="groupSearch" clearable :placeholder="$t('modelQuotes.searchGroups')" :aria-label="$t('modelQuotes.searchGroups')">
          <template #suffix><i class="ri-search-line" aria-hidden="true" /></template>
        </el-input>
        <nav class="quotes-groups__list" :aria-label="$t('modelQuotes.groupTitle')">
          <button v-for="group in filteredGroups" :key="group.id" type="button" class="quote-group" :aria-current="group.id === selectedGroupId ? 'true' : undefined" @click="selectGroup(group.id)">
            <span class="quote-group__title">
              <i class="quote-group__folder" :class="group.id === selectedGroupId ? 'ri-folder-fill' : 'ri-folder-line'" aria-hidden="true" />
              <strong>{{ group.name }}</strong>
              <i v-if="group.id === selectedGroupId" class="ri-checkbox-circle-fill" aria-hidden="true" />
            </span>
            <span class="quote-group__stats">
              <span><i class="ri-group-line" aria-hidden="true" />{{ $t('modelQuotes.supplierCount', { count: group.supplierCount }) }}</span>
              <span v-if="group.seriesCount != null && group.modelCount != null"><i class="ri-stack-line" aria-hidden="true" />{{ $t('modelQuotes.groupStats', { series: group.seriesCount, models: group.modelCount }) }}</span>
            </span>
          </button>
          <p v-if="!filteredGroups.length">{{ $t('modelQuotes.noGroupMatches') }}</p>
        </nav>
      </aside>
      <section v-if="selectedGroup" v-loading="quoteTable.loading" class="quotes-content" :aria-label="selectedGroup.name">
        <header class="group-heading">
          <h2>{{ selectedGroup.name }}</h2>
          <div class="group-actions">
            <el-input v-model="modelSearch" clearable class="quotes-model-search" :placeholder="$t('modelQuotes.searchModels')" :aria-label="$t('modelQuotes.searchModels')" />
            <el-button @click="openHistory"><i class="ri-history-line" />{{ $t('modelQuotes.changeHistory') }}</el-button>
            <el-button v-permisaction="['nasub:modelQuotes:edit']" type="primary" :disabled="!options.length" @click="editor?.open(selectedGroup.id)"><i class="ri-add-line" />{{ $t('modelQuotes.createTitle') }}</el-button>
          </div>
        </header>
        <section v-for="section in sections" :key="section.key" class="quote-section" :aria-label="$t(section.title)">
          <h3>{{ $t(section.title) }}</h3>
          <el-empty v-if="!section.cards.length" :image-size="64" :description="$t(modelSearch ? 'modelQuotes.noMatches' : 'modelQuotes.noQuotes')" />
          <article v-for="card in section.cards" :key="card.channelType" class="series-card">
            <header class="series-header">
              <h4>{{ card.family.name }} <code v-if="card.family.code">{{ card.family.code }}</code></h4>
              <div v-if="card.defaults.length" class="series-defaults">
                <QuotePriceRow
                  v-for="entry in card.defaults"
                  :key="entry.first.id"
                  :entry="entry"
                  :price="priceText(entry.first)"
                  :period="periodText(entry.first)"
                  :current="section.key === 'current'"
                  @adjust="editor?.open(selectedGroup.id, entry.rows)"
                  @end="openEndDate(entry)"
                />
              </div>
            </header>
            <QuotePriceRow
              v-for="entry in card.entries"
              :key="entry.first.id"
              :entry="entry"
              :price="priceText(entry.first)"
              :period="periodText(entry.first)"
              :current="section.key === 'current'"
              @adjust="editor?.open(selectedGroup.id, entry.rows)"
              @end="openEndDate(entry)"
            />
          </article>
        </section>
      </section>
    </div>

    <QuoteEditor ref="editor" :groups="groups" :options="options" @saved="refreshAll" />
    <el-dialog v-model="historyOpen" :title="$t('modelQuotes.changeHistory')" width="min(1180px, 96vw)" append-to-body>
      <ProTable :table="historyTable" :panels="false" :paginated="false" row-key="id" :actions-width="135">
        <el-table-column :label="$t('modelQuotes.action')" prop="action" min-width="150"><template #default="{ row }"><el-tag :type="row.action === 'created' ? 'primary' : 'info'" size="small">{{ $t(row.action === 'created' ? 'modelQuotes.created' : 'modelQuotes.endChanged') }}</el-tag></template></el-table-column>
        <el-table-column :label="$t('modelQuotes.provider')" prop="channelType" min-width="140"><template #default="{ row }">{{ familyOf(row.channelType).name }}</template></el-table-column>
        <el-table-column :label="$t('modelQuotes.model')" prop="model" min-width="190" show-overflow-tooltip><template #default="{ row }">{{ modelText(row.model) }}</template></el-table-column>
        <el-table-column :label="$t('modelQuotes.quotePrice')" prop="rate" min-width="105"><template #default="{ row }">{{ priceText(row) }}</template></el-table-column>
        <el-table-column :label="$t('modelQuotes.from')" prop="effectiveFrom" min-width="150"><template #default="{ row }">{{ day(row.effectiveFrom) }}</template></el-table-column>
        <el-table-column :label="$t('modelQuotes.to')" prop="effectiveTo" min-width="195"><template #default="{ row }">{{ row.action === 'end_date' ? $t('modelQuotes.endChange', { oldDate: endText(row.oldEndDate), newDate: endText(row.effectiveTo) }) : endText(row.effectiveTo) }}</template></el-table-column>
        <el-table-column :label="$t('modelQuotes.actor')" prop="actor" min-width="105" show-overflow-tooltip />
        <el-table-column :label="$t('modelQuotes.changedAt')" prop="createdAt" min-width="115"><template #default="{ row }"><DateCell :value="row.createdAt" /></template></el-table-column>
        <el-table-column :label="$t('modelQuotes.note')" prop="note" min-width="150" show-overflow-tooltip />
        <template #actions="{ row }"><el-button v-permisaction="['nasub:modelQuotes:edit']" link type="primary" @click="reuseVersion(row)">{{ $t('modelQuotes.reuse') }}</el-button></template>
        <template #empty><el-empty :image-size="72" :description="$t('modelQuotes.noHistory')" /></template>
      </ProTable>
    </el-dialog>
    <el-dialog v-model="endForm.visible" :title="$t('modelQuotes.endTitle')" width="min(480px, 96vw)" append-to-body :close-on-click-modal="false" @closed="endForm.reset">
      <p class="end-models">{{ familyOf(endForm.model.channelType).name }} · {{ endForm.model.models.map(modelText).join(', ') }}</p>
      <el-form :ref="endForm.bindFormRef" :model="endForm.model" :rules="endForm.rules" label-position="top">
        <el-form-item :label="$t('modelQuotes.from')"><el-input :model-value="endForm.model.effectiveFrom" disabled /></el-form-item>
        <el-form-item :label="$t('modelQuotes.to')" prop="effectiveTo"><el-date-picker v-model="endForm.model.effectiveTo" type="date" value-format="YYYY-MM-DD" :editable="false" :placeholder="$t('modelQuotes.noEnd')" :disabled-date="beforeEndStart" /></el-form-item>
      </el-form>
      <template #footer><el-button @click="endForm.close">{{ $t('common.dialogCancel') }}</el-button><el-button type="primary" :loading="endForm.submitting" @click="endForm.submit">{{ $t('modelQuotes.saveEnd') }}</el-button></template>
    </el-dialog>
  </PageContainer>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessageBox, type FormRules } from 'element-plus'
import PageContainer from '@/components/PageContainer/index.vue'
import ProTable from '@/components/ProTable/index.vue'
import DateCell from '@/components/DateCell/index.vue'
import { useForm, useTable } from '@/composables'
import { quoteFamily } from './quoteFamilies'
import { useQuotePriceText } from './useQuotePriceText'
import { listSupplierGroups, type SupplierGroup } from '@/api/nasub/supplier-groups'
import { listModelQuotes, listModelQuoteOptions, updateModelQuoteEndDate, listModelQuoteHistory, type ModelQuote, type ModelQuoteHistory, type ModelQuoteOption } from '@/api/nasub/model-quotes'
import QuoteEditor from './QuoteEditor.vue'
import QuotePriceRow from './QuotePriceRow.vue'

defineOptions({ name: 'NaSubModelQuotes' })
const { t } = useI18n()
const familyOf = (type: number) => quoteFamily(type, t)
const router = useRouter()
const route = useRoute()
const quotesPath = route.path
const linkedGroupId = computed(() => {
  const raw = route.query.groupId
  if (route.path !== quotesPath || typeof raw !== 'string' || !/^[1-9]\d*$/.test(raw)) return undefined
  const id = Number(raw)
  return Number.isSafeInteger(id) ? id : undefined
})
const utcDay = ref(new Date().toISOString().slice(0, 10))
const dayTimer = setInterval(() => { utcDay.value = new Date().toISOString().slice(0, 10) }, 30000)
onBeforeUnmount(() => clearInterval(dayTimer))
const day = (value: string) => value.slice(0, 10)
const modelText = (value: string) => value === '*' ? t('modelQuotes.fallbackModel') : value
const endText = (value?: string | null) => value ? day(value) : t('modelQuotes.noEnd')
const periodText = (quote: ModelQuote) => `${day(quote.effectiveFrom)} ～ ${endText(quote.effectiveTo)}`
const priceText = useQuotePriceText()

const groups = ref<SupplierGroup[]>([])
const options = ref<ModelQuoteOption[]>([])
const selectedGroupId = ref<number>()
const selectedGroup = computed(() => groups.value.find(group => group.id === selectedGroupId.value))
const groupSearch = ref('')
const filteredGroups = computed(() => groups.value.filter(group => group.name.toLowerCase().includes(groupSearch.value.trim().toLowerCase())))
const initialLoading = ref(false)
const initialFailed = ref(false)
const modelSearch = ref('')
const editor = ref<InstanceType<typeof QuoteEditor>>()
const historyOpen = ref(false)
const quoteTable = useTable<ModelQuote>({
  paginated: false, immediate: false, idKey: 'id',
  api: () => selectedGroupId.value ? listModelQuotes(selectedGroupId.value) : Promise.resolve({ code: 200, data: [], msg: '' })
})
const historyTable = useTable<ModelQuoteHistory>({
  paginated: false, immediate: false, idKey: 'id',
  api: () => selectedGroupId.value ? listModelQuoteHistory(selectedGroupId.value) : Promise.resolve({ code: 200, data: [], msg: '' })
})

function winningQuotes(upcoming: boolean) {
  const winners = new Map<string, ModelQuote>()
  for (const row of quoteTable.rows) {
    const start = day(row.effectiveFrom)
    if ((start > utcDay.value) !== upcoming || (row.effectiveTo && day(row.effectiveTo) < utcDay.value)) continue
    const key = JSON.stringify([row.channelType, row.model, upcoming ? start : ''])
    const previous = winners.get(key)
    if (!previous || start > day(previous.effectiveFrom) || (start === day(previous.effectiveFrom) && row.id > previous.id)) winners.set(key, row)
  }
  return [...winners.values()].sort((a, b) => a.channelType - b.channelType || day(a.effectiveFrom).localeCompare(day(b.effectiveFrom)) || a.id - b.id)
}
interface QuoteEntry { first: ModelQuote; rows: ModelQuote[] }
function seriesCards(rows: ModelQuote[]) {
  const series = new Map<number, Map<string, QuoteEntry>>()
  for (const row of rows) {
    let entries = series.get(row.channelType)
    if (!entries) {
      entries = new Map()
      series.set(row.channelType, entries)
    }
    // A batch may later split if individual models get a different end date.
    const key = JSON.stringify([row.model === '*', row.batchId || row.id, row.effectiveFrom, row.effectiveTo, row.rate, row.priceUnit, row.priceMode, row.tiers, row.note, row.actor])
    const entry = entries.get(key)
    if (entry) entry.rows.push(row)
    else entries.set(key, { first: row, rows: [row] })
  }
  const query = modelSearch.value.trim().toLowerCase()
  const matchesDefaultDiscount = t('modelQuotes.defaultDiscount').toLowerCase().includes(query)
  return Array.from(series, ([channelType, entries]) => {
    const provider = familyOf(channelType)
    const matchesSeries = [provider.name, provider.code || ''].some(text => text.toLowerCase().includes(query))
    const matching = [...entries.values()].filter(entry =>
      matchesSeries || (entry.first.model === '*' && matchesDefaultDiscount) ||
      entry.rows.some(row => modelText(row.model).toLowerCase().includes(query))
    )
    return {
      channelType, family: provider,
      defaults: matching.filter(entry => entry.first.model === '*'),
      entries: matching.filter(entry => entry.first.model !== '*')
    }
  }).filter(card => card.defaults.length || card.entries.length)
}
const sections = computed(() => {
  const current = { key: 'current', title: 'modelQuotes.currentSection', cards: seriesCards(winningQuotes(false)) }
  const upcoming = seriesCards(winningQuotes(true))
  return upcoming.length ? [current, { key: 'upcoming', title: 'modelQuotes.upcoming', cards: upcoming }] : [current]
})

function openHistory() {
  historyOpen.value = true
  historyTable.rows = []
  void historyTable.getList()
}
function reuseVersion(row: ModelQuoteHistory) {
  historyOpen.value = false
  editor.value?.open(row.groupId, [{ ...row, id: row.quoteId, updatedAt: row.createdAt }])
}
watch(selectedGroupId, () => {
  historyOpen.value = false
  modelSearch.value = ''
  quoteTable.rows = []
  void quoteTable.getList()
})
watch([() => route.path, linkedGroupId], ([path, id], [previousPath]) => {
  if (path !== quotesPath || !id || (previousPath === quotesPath && id === selectedGroupId.value)) return
  groupSearch.value = ''
  modelSearch.value = ''
  historyOpen.value = false
  if (initialLoading.value) return
  if (!groups.value.some(group => group.id === id)) void refreshAll()
  else if (selectedGroupId.value === id) void quoteTable.getList()
  else selectedGroupId.value = id
})
function selectGroup(id: number) {
  selectedGroupId.value = id
  if (String(route.query.groupId) !== String(id)) void router.replace({ query: { ...route.query, groupId: String(id) }})
}
let latestRefresh = 0
async function refreshAll() {
  const requestId = ++latestRefresh
  initialLoading.value = true
  initialFailed.value = false
  const [groupResult, optionResult] = await Promise.allSettled([listSupplierGroups(true), listModelQuoteOptions()])
  if (requestId !== latestRefresh) return
  groups.value = groupResult.status === 'fulfilled' ? groupResult.value.data ?? [] : []
  options.value = optionResult.status === 'fulfilled' ? optionResult.value.data ?? [] : []
  initialFailed.value = groupResult.status === 'rejected' || optionResult.status === 'rejected'
  initialLoading.value = false
  const wanted = linkedGroupId.value ?? selectedGroupId.value
  const id = groups.value.some(group => group.id === wanted) ? wanted : groups.value[0]?.id
  if (id && selectedGroupId.value === id) await quoteTable.getList()
  else selectedGroupId.value = id
}
onMounted(refreshAll)

interface EndForm { ids: number[]; channelType: number; models: string[]; effectiveFrom: string; effectiveTo: string | null }
const endRules = computed<FormRules>(() => ({
  effectiveTo: [{ validator: (_rule: unknown, value: string | null, done: (error?: Error) => void) => done(value && value < endForm.model.effectiveFrom ? new Error(t('modelQuotes.dateRangeInvalid')) : undefined), trigger: 'change' }]
}))
const endForm = useForm<EndForm>({
  defaultModel: () => ({ ids: [], channelType: 1, models: [], effectiveFrom: '', effectiveTo: null }),
  rules: endRules,
  submit: async model => {
    await ElMessageBox.confirm(t('modelQuotes.confirmEnd', { provider: familyOf(model.channelType).name, model: model.models.map(modelText).join(', '), to: endText(model.effectiveTo) }), t('common.notice'), { type: 'warning', confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel') })
    return updateModelQuoteEndDate(model.ids[0], model.effectiveTo || null, model.ids)
  },
  successMessage: () => t('modelQuotes.endSaved'),
  onSuccess: refreshAll
})
function openEndDate({ first, rows }: QuoteEntry) {
  endForm.openCreate({ ids: rows.map(row => row.id), models: rows.map(row => row.model), channelType: first.channelType, effectiveFrom: day(first.effectiveFrom), effectiveTo: first.effectiveTo ? day(first.effectiveTo) : null })
}
function beforeEndStart(date: Date) {
  const calendarDay = `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
  return calendarDay < endForm.model.effectiveFrom || calendarDay < utcDay.value
}
</script>

<style scoped lang="scss">
.model-quotes-page :deep(.page-container__body) { min-height: calc(100vh - 120px); }
.model-quotes-page :deep(.el-card__body) { padding: clamp(14px, 2vw, 24px); }
.quotes-heading, .group-heading, .group-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.quotes-heading, .group-heading { justify-content: space-between; }
.quotes-heading { margin-bottom: 10px; }
.quotes-heading h1 { margin: 0; font-size: 22px; }
.group-heading h2 { margin: 0; font-size: 16px; }
.quotes-heading i, .group-actions i { margin-inline-end: 5px; }
.model-quotes-page .el-alert + .el-alert { margin-top: 8px; }
.quotes-layout { display: grid; grid-template-columns: clamp(220px, 18vw, 280px) minmax(0, 1fr); align-items: start; gap: 14px; margin-top: 14px; }
.quotes-groups, .quotes-content, .series-card { min-width: 0; border: 1px solid var(--ga-border-light); border-radius: 10px; }
.quotes-groups, .quotes-content { padding: 12px; }
.quotes-groups__list { display: grid; gap: 8px; margin-top: 10px; }
.quote-group {
  display: grid;
  align-content: start;
  gap: 7px;
  min-width: 0;
  padding: 11px 12px;
  border: 1px solid var(--ga-border-light);
  border-radius: 8px;
  background: var(--ga-bg-container);
  color: var(--ga-text-1);
  text-align: start;
  cursor: pointer;
}
.quote-group__title { display: flex; align-items: center; gap: 8px; color: color-mix(in srgb, var(--ga-brand) 16%, var(--ga-text-1)); }
.quote-group__title strong { flex: 1; min-width: 0; font-size: 15px; font-weight: 600; line-height: 1.45; overflow-wrap: anywhere; }
.quote-group__folder {
  display: grid;
  place-items: center;
  flex: none;
  width: 26px;
  height: 26px;
  border-radius: 6px;
  background: color-mix(in srgb, currentColor 7%, var(--ga-bg-container));
  font-size: 15px;
}
.quote-group__title .ri-checkbox-circle-fill { flex: none; font-size: 15px; }
.quote-group[aria-current="true"] .quote-group__title { color: color-mix(in srgb, var(--ga-brand) 68%, var(--ga-text-1)); }
.quote-group[aria-current="true"] .quote-group__folder { background: color-mix(in srgb, currentColor 14%, var(--ga-bg-container)); }
.quote-group__stats { display: flex; flex-wrap: wrap; gap: 4px 12px; color: var(--ga-text-2); font-size: 12px; line-height: 1.5; font-variant-numeric: tabular-nums; }
.quote-group__stats > span { display: inline-flex; align-items: baseline; gap: 4px; }
.quote-group:hover { border-color: var(--ga-border); background: var(--ga-bg-subtle); }
.quote-group[aria-current="true"] {
  border-color: color-mix(in srgb, var(--ga-brand) 45%, var(--ga-border-light));
  background: color-mix(in srgb, var(--ga-brand) 8%, var(--ga-bg-container));
}
.quote-group:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 2px; }
.group-actions .el-button { margin: 0; }
.quotes-model-search { width: 190px; }
.quote-section h3 { margin: 14px 0 8px; font-size: 14px; }
.series-card { margin-bottom: 10px; overflow: hidden; }
.series-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  padding: 8px 13px;
  background: color-mix(in srgb, var(--ga-brand) 5%, var(--ga-bg-container));
}
.series-header:not(:last-child) { border-bottom: 1px solid var(--ga-border-light); }
.series-defaults { display: grid; flex: 1 1 24rem; gap: 8px; min-width: 0; max-width: 100%; }
.series-header h4 {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  margin: 0;
  color: color-mix(in srgb, var(--ga-danger) 68%, var(--ga-text-1));
  font-size: 17px;
}
.series-card h4 code {
  max-width: 100%;
  padding: 2px 8px;
  border: 1px solid color-mix(in srgb, var(--ga-brand) 16%, var(--ga-border-light));
  border-radius: 4px;
  background: var(--ga-bg-container);
  color: var(--ga-text-2);
  font-size: 14px;
  font-weight: 400;
  line-height: 1.5;
  overflow-wrap: anywhere;
}
.end-models { overflow-wrap: anywhere; }
@media (max-width: 767px) {
  .quotes-layout { grid-template-columns: minmax(0, 1fr); }
  .quotes-groups__list { grid-template-columns: repeat(auto-fit, minmax(min(200px, 100%), 1fr)); }
  .quotes-model-search { width: 100%; }
  .series-defaults { flex-basis: 100%; }
}
</style>
