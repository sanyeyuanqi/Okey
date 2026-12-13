<template>
  <section class="channel-views" :class="{ 'key-management': keyManagement }">
    <dl v-if="!keyManagement" class="channel-views__stats">
      <div v-for="metric in metrics" :key="metric.label">
        <dt>{{ metric.label }}</dt>
        <dd>{{ metric.value }}</dd>
      </div>
    </dl>

    <header class="channel-views__header">
      <h2>{{ t(keyManagement ? 'nasub.keys.title' : portal ? 'nasub.portal.title' : 'nasub.supplies.panelTitle') }}</h2>
      <div class="channel-views__actions">
        <el-button v-if="canManageKeys" :icon="List" @click="applyToSelected('priority')">{{ t('nasub.keys.priority') }}</el-button>
        <el-button v-if="canManageKeys" :icon="List" @click="applyToSelected('redirects')">{{ t('nasub.keys.redirects') }}</el-button>
        <KeyUsageSync v-if="canManageKeys" @changed="refresh" />
        <KeyAmountSync v-if="canManageKeys" v-model="sync" @changed="refresh" />
        <el-button v-if="keyManagement && router.hasRoute('NaSubAdminLostChannels')" :icon="Connection" @click="router.push({ name: 'NaSubAdminLostChannels' })">
          {{ t('nasub.keys.syncTools') }}
        </el-button>
        <el-button v-if="keyManagement" :icon="Download" :title="t('nasub.keys.exportHint')" :loading="exporting" :disabled="activeTable.loading || !activeTable.rows.length" @click="exportPage">
          {{ t('nasub.keys.export') }}
        </el-button>
        <el-button v-if="!keyManagement" :icon="Refresh" :loading="activeTable.loading" @click="refresh">{{ t('common.refresh') }}</el-button>
        <el-button v-if="!keyManagement && canUpload" type="primary" @click="router.push({ name: uploadPage })">{{ t('nasub.upload.title') }}</el-button>
      </div>
    </header>

    <div v-if="keyManagement" class="key-sync-info">
      <el-icon aria-hidden="true"><Clock /></el-icon>
      <span v-if="sync?.available">{{ t('nasub.keys.cadence', { last: syncTime(sync.last_sync_at), next: syncTime(sync.next_sync_at), minutes: +(sync.interval_seconds / 60).toFixed(2) }) }}</span>
      <template v-else>
        <span>{{ t('nasub.keys.latestSnapshot', { time: syncTime(snapshot?.last_snapshot_at) }) }}</span>
        <span v-if="snapshot?.snapshot_interval_seconds">{{ t('nasub.keys.syncInterval', { seconds: snapshot.snapshot_interval_seconds }) }}</span>
      </template>
      <span v-if="sync?.state === 'failed'" class="sync-error">{{ t('nasub.keys.amountFailed') }}</span>
    </div>
    <details v-if="keyManagement" class="key-usage">
      <summary><span>{{ t('nasub.keys.stats') }}</span>{{ t('nasub.keys.summaryHint') }}</summary>
      <dl class="channel-views__stats key-usage__stats">
        <div v-for="metric in metrics" :key="metric.label">
          <dt>{{ metric.label }}</dt>
          <dd>{{ metric.value }}</dd>
        </div>
      </dl>
    </details>

    <div v-if="keyManagement" class="channel-views__filters key-filters">
      <el-radio-group v-model="mode" :aria-label="t('nasub.grouped.view')">
        <el-radio-button value="grouped">{{ t('nasub.grouped.groupView') }}</el-radio-button>
        <el-radio-button value="list">{{ t('nasub.grouped.listView') }}</el-radio-button>
      </el-radio-group>
      <span>{{ t('nasub.keys.filter') }}:</span>
      <el-select v-if="!grouped" v-model="flatTable.query.status" class="small-filter" clearable :placeholder="t('nasub.users.allStatus')" :aria-label="t('nasub.portal.colStatus')" @change="flatTable.search">
        <el-option v-for="option in statuses" :key="option.id" :label="t(option.label)" :value="option.id" />
      </el-select>
      <el-select v-model="category" clearable filterable :placeholder="t('nasub.grouped.allTypes')" :aria-label="t('nasub.pools.category')" @change="activeTable.search">
        <el-option v-for="format in formats" :key="format.code" :label="modelCategoryName(format, t)" :value="format.code" />
      </el-select>
      <el-select
        v-if="canFilterSuppliers"
        v-model="supplierId"
        class="supplier-filter"
        clearable
        filterable
        remote
        :remote-method="loadSuppliers"
        :loading="loadingSuppliers"
        :placeholder="t('nasub.keys.allSuppliers')"
        :aria-label="t('nasub.keys.supplier')"
        @visible-change="onSupplierOpen"
        @change="activeTable.search"
      >
        <el-option v-for="supplier in supplierOptions" :key="supplier.userId" :label="supplier.nickName || supplier.username" :value="supplier.userId" />
      </el-select>
      <el-date-picker
        v-model="period"
        type="daterange"
        value-format="YYYY-MM-DD"
        :clearable="false"
        :start-placeholder="t(grouped ? 'nasub.grouped.startDate' : 'nasub.keys.spendStart')"
        :end-placeholder="t(grouped ? 'nasub.grouped.endDate' : 'nasub.keys.spendEnd')"
        :aria-label="t('nasub.grouped.period')"
        @change="activeTable.search"
      />
      <el-tag v-if="!grouped && managedBatch" class="batch-filter" closable @close="clearBatch">
        #{{ managedBatch.id }} · {{ managedBatch.label }}
      </el-tag>
      <el-select v-else-if="!grouped" v-model="keyTag" class="label-filter" clearable filterable :placeholder="t('nasub.flat.allLabels')" :aria-label="t('nasub.flat.tag')" @change="flatTable.search">
        <el-option-group v-if="adminTags.length" :label="t('nasub.keys.tags')">
          <el-option v-for="tag in adminTags" :key="tag" :value="'tag:' + tag" :label="tag" />
        </el-option-group>
        <el-option-group :label="t('nasub.keys.batchLabels')">
          <el-option v-for="label in labels" :key="label" :value="'batch:' + label" :label="label" />
        </el-option-group>
      </el-select>
      <template v-if="!grouped">
        <el-input v-model="threshold" class="spend-filter" clearable inputmode="decimal" :placeholder="t('nasub.keys.spend')" :aria-label="t('nasub.keys.spend')" @change="applyThreshold" @keyup.enter="applyThreshold" @clear="applyThreshold">
          <template #prefix>≥ $</template>
        </el-input>
        <el-select v-model="sort" class="label-filter" :aria-label="t('nasub.keys.defaultSort')" @change="flatTable.search">
          <el-option value="default" :label="t('nasub.keys.defaultSort')" />
          <el-option value="spend_desc" :label="t('nasub.keys.sortBySpend')" />
        </el-select>
      </template>
      <form class="search-filter" role="search" @submit.prevent="searchKeys">
        <el-input
          :model-value="grouped ? batchSearch : searchText"
          clearable
          :placeholder="t(grouped ? 'nasub.keys.searchBatch' : 'nasub.keys.searchList')"
          :aria-label="t(grouped ? 'nasub.keys.searchBatch' : 'nasub.keys.searchList')"
          @update:model-value="setKeySearch"
          @clear="searchKeys"
        >
          <template #append>
            <el-button native-type="submit" :icon="Search" :aria-label="t('common.search')" />
          </template>
        </el-input>
      </form>
      <el-button :icon="Refresh" :loading="activeTable.loading" @click="refresh">{{ t('common.refresh') }}</el-button>
    </div>

    <template v-if="grouped">
      <ChannelViewFilters v-if="!keyManagement" v-model:mode="mode" v-model:category="category" v-model:period="period" :formats="formats" :category-spend="categorySpend" @search="groupTable.search" />
      <el-alert v-if="groupFailed" type="error" :closable="false" :title="t('nasub.grouped.loadError')" />
      <SupplyGroupsTable
        v-else
        :rows="groupTable.rows"
        :loading="groupTable.loading"
        :period="period"
        :category-code="category"
        :refresh-key="refreshKey"
        :key-management="keyManagement"
        :can-edit-remark="canEditRemark"
        @edit-remark="editRemark"
        @manage="manageInList"
      />
    </template>
    <template v-else>
      <el-alert v-if="flatFailed" type="error" :closable="false" :title="t('nasub.flat.loadError')" />
      <KeyManagementTable v-if="keyManagement" ref="keyList" :rows="flatTable.rows" :loading="flatTable.loading" :can-operate="canOperate" :admin="canManageKeys" :can-edit-remark="canEditRemark" @edit-remark="editRemark" @changed="refresh" />
      <FlatChannelsTable v-else :rows="flatTable.rows" :loading="flatTable.loading" :can-operate="canOperate" @changed="refresh">
        <template #filters>
          <ChannelViewFilters v-if="!keyManagement" v-model:mode="mode" v-model:category="category" v-model:period="period" :formats="formats" :category-spend="categorySpend" @search="flatTable.search">
            <el-select v-model="flatTable.query.status" class="small-filter" clearable :placeholder="t('nasub.users.allStatus')" :aria-label="t('nasub.portal.colStatus')" @change="flatTable.search">
              <el-option v-for="option in statuses" :key="option.id" :label="t(option.label)" :value="option.id" />
            </el-select>
            <el-tag v-if="managedBatch" class="batch-filter" closable @close="clearBatch">
              #{{ managedBatch.id }} · {{ managedBatch.label }}
            </el-tag>
            <el-select v-else v-model="flatTable.query.label" class="label-filter" clearable filterable :placeholder="t('nasub.flat.allLabels')" :aria-label="t('nasub.flat.tag')" @change="flatTable.search">
              <el-option v-for="label in labels" :key="label" :value="label" :label="label" />
            </el-select>
            <el-select v-if="hasFamily && owners.length" v-model="flatTable.query.user_id" class="small-filter" clearable filterable :placeholder="t('nasub.channels.owner')" :aria-label="t('nasub.channels.owner')" @change="flatTable.search">
              <el-option v-if="owners[0].createBy" :label="t('nasub.channels.ownerSelf')" :value="owners[0].createBy" />
              <el-option v-for="owner in owners" :key="owner.userId" :label="owner.username" :value="owner.userId" />
            </el-select>
            <form class="search-filter" role="search" @submit.prevent="searchChannels">
              <el-input v-model="searchText" clearable :placeholder="t('nasub.flat.search')" :aria-label="t('nasub.flat.search')" @clear="searchChannels">
                <template #append>
                  <el-button native-type="submit" :icon="Search" :aria-label="t('common.search')" />
                </template>
              </el-input>
            </form>
          </ChannelViewFilters>
        </template>
      </FlatChannelsTable>
    </template>
    <Pagination
      v-if="activeTable.total > 0"
      :page="activeTable.query.pageIndex"
      :limit="activeTable.query.pageSize"
      :total="activeTable.total"
      :auto-scroll="false"
      :pager-count="5"
      @pagination="activeTable.handlePagination"
    />
    <el-dialog
      v-if="keyManagement"
      v-model="remarkVisible"
      :title="t('nasub.keys.remarkTitle', { label: remarkBatch?.label })"
      width="min(520px, 94vw)"
      :close-on-click-modal="!savingRemark"
      :close-on-press-escape="!savingRemark"
      :show-close="!savingRemark"
    >
      <el-input v-model="remarkText" type="textarea" :rows="4" :disabled="savingRemark" :aria-label="t('nasub.keys.remark')" :placeholder="t('nasub.keys.remarkPlaceholder')" />
      <template #footer>
        <el-button :disabled="savingRemark" @click="remarkVisible = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="savingRemark" @click="saveRemark">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onActivated, onDeactivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { Clock, Connection, Download, List, Refresh, Search } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import Pagination from '@/components/Pagination/index.vue'
import ChannelViewFilters from '@/components/nasub/ChannelViewFilters.vue'
import KeyUsageSync from '@/components/nasub/KeyUsageSync.vue'
import KeyAmountSync from '@/components/nasub/KeyAmountSync.vue'
import KeyManagementTable from '@/components/nasub/KeyManagementTable.vue'
import type { AmountSync } from '@/api/nasub/key-management'
import FlatChannelsTable from '@/components/nasub/FlatChannelsTable.vue'
import SupplyGroupsTable from '@/components/nasub/SupplyGroupsTable.vue'
import {
  listChannelKeyFormats, listChannels, listSubSuppliers, listSuppliers, listSupplies, updateSupplyRemark,
  type ChannelItem, type ChannelKeyFormat, type ChannelsUsageSummary,
  type SupplierView, type SupplyRow, type SupplyGroupSummary
} from '@/api/nasub'
import { useExport, useTable } from '@/composables'
import { channelCategoryName, modelCategoryName } from '@/constants/nasubChannelTypes'
import { useUserStore } from '@/stores/user'
import { fmtSecond } from '@/utils/format'

const props = defineProps<{ portal?: boolean; keyManagement?: boolean }>()
const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const user = useUserStore()
const canManageKeys = computed(() => props.keyManagement && user.permisaction.includes('*:*:*'))

const routeKeyword = computed(() => typeof route.query.keyword === 'string' ? route.query.keyword.trim() : '')
const mode = ref<'grouped' | 'list'>(props.keyManagement || routeKeyword.value ? 'list' : 'grouped')
const sync = ref<AmountSync>()
const syncTime = (value?: number) => value ? fmtSecond(value * 1000) : '—'
const keyList = ref<InstanceType<typeof KeyManagementTable>>()
function applyToSelected(action: 'priority' | 'redirects') {
  if (keyList.value) void keyList.value.runBulk(action)
  else ElMessage.info(t('nasub.keys.selectFirst'))
}
const grouped = computed(() => mode.value === 'grouped')
const managedBatch = ref<Pick<SupplyRow, 'id' | 'label'> | null>(null)
const uploadPage = computed(() => props.portal ? 'NaSubPortalUpload' : 'NaSubAdminUpload')
const canUpload = computed(() => user.permisaction.some(p => p === '*:*:*' || p === 'nasub:channels:add') && router.hasRoute(uploadPage.value))
const canOperate = computed(() => user.roles.some(r => ['admin', 'nasub_portal', 'nasub_portal_master', 'nasub_portal_sub'].includes(r)) ||
  user.permisaction.some(p => p === '*:*:*' || p === 'nasub:channels:operate'))
const hasFamily = computed(() => props.portal && user.roles.some(r => r === 'nasub_portal' || r === 'nasub_portal_master'))
const owners = ref<SupplierView[]>([])
const canFilterSuppliers = computed(() => props.keyManagement &&
  (router.hasRoute('NaSubUsers') || user.permisaction.includes('*:*:*')))
const supplierId = ref<number>()
const supplierOptions = ref<SupplierView[]>([])
const loadingSuppliers = ref(false)
let supplierRequest = 0
async function loadSuppliers(keyword: string) {
  const request = ++supplierRequest
  loadingSuppliers.value = true
  try {
    const { data } = await listSuppliers({ username: keyword.trim() || undefined, pageIndex: 1, pageSize: 30 })
    if (request !== supplierRequest) return
    const selected = supplierOptions.value.find(option => option.userId === supplierId.value)
    const options = data.list ?? []
    supplierOptions.value = selected && !options.some(option => option.userId === selected.userId) ? [selected, ...options] : options
  } catch { /* The API interceptor reports the error. */ } finally {
    if (request === supplierRequest) loadingSuppliers.value = false
  }
}
function onSupplierOpen(open: boolean) {
  if (open && !supplierOptions.value.length) void loadSuppliers('')
}
const today = new Date().toISOString().slice(0, 10)
const period = ref<[string, string]>([today.slice(0, 8) + '01', today])
const category = ref<string>()
const formats = ref<ChannelKeyFormat[]>([])
let formatRequest = 0
async function loadFormats() {
  const request = ++formatRequest
  try {
    const response = await listChannelKeyFormats()
    if (request === formatRequest) formats.value = response.data.formats
  } catch { /* The API interceptor reports the error. Keep the last loaded options. */ }
}
void loadFormats()
let returning = false
onDeactivated(() => { returning = true })
onActivated(() => {
  if (returning) void refresh()
  returning = false
})
const searchText = ref(routeKeyword.value)
const batchSearch = ref('')
const batchLabel = ref<string>()
const statuses = [
  { id: 1, label: 'nasub.channels.enabled' },
  { id: 2, label: 'nasub.channels.disabled' },
  { id: 3, label: 'nasub.channels.autoDisabledBrief' }
]
const refreshKey = ref(0)
const groupSummary = ref<SupplyGroupSummary>()
const groupFailed = ref(false)
let groupRequest = 0

const commonFilters = () => ({
  category_code: category.value || undefined, start_date: period.value[0], end_date: period.value[1]
})

const groupTable = useTable<SupplyRow>({
  immediate: grouped.value,
  api: async query => {
    const request = ++groupRequest
    groupFailed.value = false
    const response = await listSupplies({ ...query, ...commonFilters(), grouped: 1, label: batchLabel.value, user_id: supplierId.value })
    if (request === groupRequest) groupSummary.value = response.data?.summary
    return response
  },
  onError: () => {
    groupFailed.value = true
    groupSummary.value = undefined
  }
})

interface ListFilters { status?: number; name?: string; label?: string; user_id?: number }
const flatUsage = ref<ChannelsUsageSummary>()
const flatFailed = ref(false)
const labels = ref<string[]>([])
const adminTags = ref<string[]>([])
const keyTag = ref<string>()
const threshold = ref('')
const minSpend = ref<number>()
const sort = ref('default')
function applyThreshold() {
  const value = threshold.value.trim()
  if (value && (!/^\d*\.?\d+$/.test(value) || !Number.isFinite(+value))) {
    threshold.value = String(minSpend.value ?? '')
    ElMessage.warning(t('nasub.keys.spendInvalid'))
    return
  }
  const next = value ? +value : undefined
  if (minSpend.value === next) return
  minSpend.value = next
  void flatTable.search()
}
let flatRequest = 0

const flatTable = useTable<ChannelItem, ListFilters>({
  immediate: !grouped.value,
  defaultQuery: () => ({ name: routeKeyword.value || undefined }),
  api: async query => {
    const request = ++flatRequest
    flatFailed.value = false
    const response = await listChannels({
      ...query, ...commonFilters(), view: 'flat', supply_id: managedBatch.value?.id,
      user_id: props.keyManagement ? supplierId.value : query.user_id,
      ...(props.keyManagement ? {
        key_management: 1, min_spend: minSpend.value, sort: sort.value === 'default' ? undefined : sort.value,
        label: keyTag.value?.startsWith('batch:') ? keyTag.value.slice(6) : undefined,
        admin_tag: keyTag.value?.startsWith('tag:') ? keyTag.value.slice(4) : undefined
      } : {})
    })
    if (request === flatRequest) {
      flatUsage.value = response.data?.usage
      labels.value = response.data?.labels ?? []
      adminTags.value = response.data?.admin_tags ?? []
    }
    return response
  },
  onError: () => {
    flatFailed.value = true
    flatUsage.value = undefined
    labels.value = []
    adminTags.value = []
  }
})
const activeTable = computed(() => grouped.value ? groupTable : flatTable)
const snapshot = computed(() => grouped.value ? groupSummary.value : flatUsage.value)
const categorySpend = computed(() => activeTable.value.loading ? undefined : snapshot.value?.category_spend)

const metrics = computed(() => {
  const number = new Intl.NumberFormat(locale.value)
  const usd = new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD', currencyDisplay: 'narrowSymbol', minimumFractionDigits: 4, maximumFractionDigits: 4 })
  const group = groupSummary.value
  const flat = flatUsage.value
  const count = grouped.value ? group?.channel_count : flat?.count
  const used = grouped.value ? group?.total_used_dollar : flat?.stale ? undefined : flat?.used_dollar
  const month = grouped.value ? group?.month_used_dollar : flat?.month_used_dollar
  const result = [
    { label: t('nasub.portal.statsCount'), value: count != null ? number.format(count) : '—' },
    { label: t('nasub.portal.statsUsed'), value: used != null ? usd.format(used) : '—' },
    { label: t('nasub.grouped.monthUsed'), value: month != null ? usd.format(month) : '—' }
  ]
  const periodSpend = grouped.value ? group?.period_used_dollar : flat?.period_used_dollar
  if (props.keyManagement && periodSpend != null) result.push({ label: t('nasub.keys.periodSpend'), value: usd.format(periodSpend) })
  return result
})

function setKeySearch(value: string) {
  if (grouped.value) batchSearch.value = value
  else searchText.value = value
}

function searchKeys() {
  if (!grouped.value) {
    searchChannels()
    return
  }
  batchLabel.value = batchSearch.value.trim() || undefined
  void groupTable.search()
}

const canEditRemark = computed(() => props.keyManagement && user.permisaction.some(p => p === '*:*:*' || p === 'nasub:supplies:remark'))
const remarkVisible = ref(false)
type RemarkBatch = Pick<SupplyRow, 'id' | 'label' | 'remark'>
const remarkBatch = ref<RemarkBatch>()
const remarkText = ref('')
const savingRemark = ref(false)
function editRemark(row: RemarkBatch) {
  remarkBatch.value = row
  remarkText.value = row.remark ?? ''
  remarkVisible.value = true
}

async function saveRemark() {
  if (!canEditRemark.value || !remarkBatch.value || savingRemark.value) return
  const remark = remarkText.value.trim()
  if ([...remark].length > 500) {
    ElMessage.warning(t('nasub.keys.remarkLength'))
    return
  }
  savingRemark.value = true
  try {
    await updateSupplyRemark(remarkBatch.value.id, remark)
    remarkBatch.value.remark = remark
    remarkVisible.value = false
    ElMessage.success(t('nasub.keys.remarkSaved'))
    await activeTable.value.getList()
  } catch { /* The API interceptor reports the error. */ } finally {
    savingRemark.value = false
  }
}

const { exportExcel, exporting } = useExport()
async function exportPage() {
  try {
    if (grouped.value) {
      await exportExcel({
        header: [
          t('nasub.keys.supplier'), t('nasub.grouped.batch'), t('nasub.grouped.keys'), t('nasub.keys.submitted'), t('nasub.keys.added'),
          t('nasub.channels.enabled'), t('nasub.channels.disabled'), t('nasub.grouped.batchSpend'), t('nasub.keys.remark')
        ],
        fields: ['owner', 'label', 'keys', 'submitted', 'added', 'enabled', 'disabled', 'spend', 'remark'],
        rows: groupTable.rows.map(row => ({
          owner: row.owner?.username || row.owner?.admin_username || '', label: row.label, keys: row.current_key_count,
          submitted: row.latest_upload?.submitted, added: row.latest_upload?.added, spend: row.period_used_dollar, remark: row.remark,
          enabled: row.status_counts || row.channels === 0 ? row.status_counts?.[1] ?? 0 : undefined,
          disabled: row.status_counts || row.channels === 0 ? (row.status_counts?.[2] ?? 0) + (row.status_counts?.[3] ?? 0) : undefined
        })),
        filename: t('nasub.keys.title')
      })
    } else {
      await exportExcel({
        header: ['ID', t('nasub.keys.supplier'), t('nasub.keys.subAccount'), t('nasub.users.channelName'), t('nasub.pools.category'),
          t('nasub.keys.group'), t('nasub.flat.tag'), t('nasub.grouped.batch'), t('nasub.keys.remark'), t('nasub.keys.price'),
          t('nasub.keys.settlement'), t('nasub.keys.costPriority'), t('nasub.grouped.maskedKey'), 'New API ID', t('nasub.grouped.periodCost'), t('nasub.portal.colStatus')],
        fields: ['id', 'owner', 'sub', 'name', 'category', 'group', 'tag', 'label', 'remark', 'price', 'note', 'priority', 'masked', 'remote', 'spend', 'status'],
        rows: flatTable.rows.map(row => ({
          id: row.id, owner: row.supplier_name || row.owner?.username || row.owner?.admin_username || '', name: row.name, category: channelCategoryName(row, t),
          sub: row.sub_account_name, group: row.channel_group_name || row.group, tag: row.admin_tag, price: row.cost_price, note: row.settlement_note,
          priority: row.cost_priority, masked: row.masked_key, remote: row.newapi_channel_id,
          label: row.label, remark: row.batch_remark, spend: row.period_used_dollar, status: t(statuses.find(option => option.id === row.status)?.label ?? 'nasub.keys.unknownStatus')
        })),
        filename: t('nasub.keys.title')
      })
    }
  } catch {
    ElMessage.error(t('nasub.keys.exportFailed'))
  }
}

function searchChannels() {
  flatTable.query.name = searchText.value.trim() || undefined
  void flatTable.search()
}

function clearBatch() {
  managedBatch.value = null
  void flatTable.search()
}

function manageInList(row: SupplyRow) {
  managedBatch.value = { id: row.id, label: row.label }
  threshold.value = ''
  minSpend.value = undefined
  sort.value = 'default'
  keyTag.value = undefined
  searchText.value = ''
  Object.assign(flatTable.query, { status: undefined, name: undefined, label: undefined, user_id: undefined })
  mode.value = 'list'
}

function refresh() {
  void loadFormats()
  if (grouped.value) refreshKey.value++
  return activeTable.value.getList()
}

watch(grouped, isGrouped => {
  if (isGrouped) {
    managedBatch.value = null
    refreshKey.value++
  }
  void activeTable.value.search()
})
watch(routeKeyword, keyword => {
  if (!keyword) return
  managedBatch.value = null
  searchText.value = keyword
  flatTable.query.name = keyword
  if (grouped.value) mode.value = 'list'
  else void flatTable.search()
})
watch(() => hasFamily.value && !grouped.value, async visible => {
  if (!visible || owners.value.length) return
  try {
    const response = await listSubSuppliers({ pageIndex: 1, pageSize: 100 })
    owners.value = response.data?.list ?? []
  } catch { /* permission and session errors are reported by the API interceptor */ }
}, { immediate: true })
</script>

<style lang="scss" scoped>
.channel-views {
  min-width: 0;
  color: var(--el-text-color-primary);

  padding: clamp(14px, 1.3vw, 26px);
  background: var(--ga-bg-container);
  border: 1px solid var(--el-border-color-lighter);
  border-radius: var(--ga-radius);
}
.channel-views__stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 16px;
  margin: 0 0 24px;

  > div {
    min-width: 0;
    padding: 20px 22px;
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 10px;
  }
  dt { color: var(--el-text-color-secondary); font-size: 13px; }
  dd { margin: 10px 0 0; font-size: clamp(18px, 1.2vw, 24px); line-height: 1.25; font-variant-numeric: tabular-nums; }
}
.channel-views__header, .channel-views__actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}
.channel-views__header {
  justify-content: space-between;
  margin-bottom: 14px;
  h2 { margin: 0; font-size: 20px; }
}
.channel-views__actions .el-button { margin: 0; }
.key-management {
  border-radius: 14px;
  padding: clamp(12px, 1.5vw, 24px);
  .channel-views__header { margin-bottom: 12px; }
  .channel-views__actions { gap: 8px; }
  :deep(.el-button:not(.is-link):not(.el-button--small)) { border-radius: 8px; }
  > .key-filters { margin-bottom: 12px; }
}
.key-filters {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  color: var(--el-text-color-secondary);
  font-size: 13px;
  .el-select { width: 150px; }
  .small-filter, .spend-filter { width: 130px; }
  .label-filter { width: 140px; }
  .search-filter { width: 220px; }
  :deep(.el-date-editor) { flex: 0 1 240px; max-width: 100%; }
  :deep(.el-input__prefix-inner > :last-child) { margin-right: 5px; }
  .el-radio-group { padding: 3px; border-radius: 8px; background: var(--el-fill-color-light); }
  :deep(.el-radio-button .el-radio-button__inner) {
    padding: 6px 11px;
    box-shadow: none;
    border: none;
    border-radius: 6px;
    background: transparent;
  }
  :deep(.el-radio-button.is-active .el-radio-button__inner) {
    background: var(--el-bg-color);
    color: var(--el-text-color-primary);
    box-shadow: var(--el-box-shadow-lighter);
  }
}
.key-sync-info {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 10px;
  padding: 10px 14px;
  margin-bottom: 16px;
  min-height: 40px;
  color: var(--el-text-color-regular);
  font-size: 13px;
  font-variant-numeric: tabular-nums;
  border: 1px solid var(--el-color-primary-light-7);
  background: var(--el-color-primary-light-9);
  border-radius: 8px;
  .el-icon { color: var(--el-color-primary); }
  .sync-error { color: var(--el-color-danger); }
}
.key-usage {
  margin-bottom: 16px;
  border: 1px solid var(--el-border-color);
  border-radius: 11px;
  font-size: 13px;
  background: var(--el-fill-color-light);
}
.key-usage summary { padding: 10px 14px; cursor: pointer; line-height: 18px; }
.key-usage__stats { grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); margin: 0; padding: 0 12px 12px; }
.channel-views > .channel-views__filters { margin-bottom: 16px; }
.supplier-filter { max-width: 190px; }
.small-filter { max-width: 135px; }
.label-filter { max-width: 175px; }
.batch-filter { max-width: 100%; }
.search-filter { width: 240px; max-width: 100%; }
@media (max-width: 767px) {
  .key-filters .el-select, .key-filters .spend-filter { flex: 1 1 130px; }
  .key-filters :deep(.el-date-editor) { flex: 1 1 240px; }
  .key-management .channel-views__actions { gap: 6px; }
  .key-management .channel-views__actions :deep(.el-button) { padding: 6px 9px; font-size: 12px; }
  .channel-views__stats {
    gap: 6px;
    > div { padding: 10px 8px; }
    dt { font-size: 12px; }
    dd { font-size: 15px; overflow-wrap: anywhere; }
  }
  .search-filter { flex: 1 1 200px; }
  :deep(.el-pagination) { flex-wrap: wrap; justify-content: center; }
  :deep(.el-pagination__sizes), :deep(.el-pagination__jump) { display: none; }
}
</style>
