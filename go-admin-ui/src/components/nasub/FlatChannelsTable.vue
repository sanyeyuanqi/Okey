<template>
  <section class="flat-channels">
    <div class="list-toolbar">
      <slot name="filters" />
      <div v-if="canOperate" class="batch-tools">
        <span>{{ $t('nasub.portal.selectedOf', { count: selected.length }) }}</span>
        <el-button size="small" :disabled="busy || !enableTargets.length" @click="setStatus(enableTargets, 1)">
          {{ $t('nasub.portal.batchEnable') }}
        </el-button>
        <el-button size="small" :disabled="busy || !disableTargets.length" @click="setStatus(disableTargets, 2)">
          {{ $t('nasub.portal.batchDisable') }}
        </el-button>
      </div>
    </div>

    <div v-loading="loading" class="table-scroll" :aria-busy="loading">
      <table class="channels-table">
        <thead>
          <tr>
            <th v-if="canOperate" scope="col" class="select-col">
              <label class="channel-check">
                <input
                  type="checkbox"
                  :aria-label="$t('nasub.pools.selectAll')"
                  :checked="!!rows.length && selected.length === rows.length"
                  :indeterminate="selected.length > 0 && selected.length < rows.length"
                  :disabled="busy || !rows.length"
                  @change="selectPage"
                >
              </label>
            </th>
            <th scope="col">{{ $t('nasub.supplies.localId') }}</th>
            <th scope="col">{{ $t('nasub.channels.owner') }}</th>
            <th scope="col">{{ $t('nasub.users.channelName') }}</th>
            <th scope="col">{{ $t('nasub.pools.category') }}</th>
            <th scope="col">{{ $t('nasub.channels.detailGroup') }}</th>
            <th scope="col">{{ $t('nasub.flat.tag') }}</th>
            <th scope="col">{{ $t('nasub.users.note') }}</th>
            <th scope="col" class="priority-col">{{ $t('nasub.channels.priority') }}</th>
            <th scope="col">{{ $t('nasub.grouped.maskedKey') }}</th>
            <th scope="col" class="number-col">{{ $t('nasub.grouped.periodCost') }}</th>
            <th scope="col" class="number-col">{{ $t('nasub.upload.rpmCap') }}</th>
            <th scope="col" class="status-col">{{ $t('nasub.portal.colStatus') }}</th>
            <th scope="col" class="deployment">{{ $t('nasub.flat.onlineModels') }}</th>
            <th scope="col">{{ $t('nasub.portal.createdAt') }}</th>
            <th v-if="canOperate" scope="col" class="actions-col">{{ $t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id">
            <td v-if="canOperate" class="select-col">
              <label class="channel-check">
                <input v-model="selected" type="checkbox" :value="row.id" :disabled="busy" :aria-label="$t('nasub.flat.selectChannel', { id: row.id })">
              </label>
            </td>
            <td class="local-id">{{ row.id }}</td>
            <td>
              <span v-if="row.owner?.username || row.owner?.admin_username" class="pill account">
                {{ row.owner.username || row.owner.admin_username }}
              </span>
              <span v-else class="muted">—</span>
            </td>
            <td>
              <span class="channel-name clipped" :title="row.name">{{ row.name }}</span>
            </td>
            <td>
              <span v-if="row.category_code || row.category_name || row.category_display_name" class="pill category clipped" :title="channelCategoryName(row, t)">
                {{ channelCategoryName(row, t) }}
              </span>
              <span v-else class="muted">—</span>
            </td>
            <td>
              <span v-if="row.platform_name || row.platform_code" class="pill clipped" :title="row.platform_name || row.platform_code">
                {{ row.platform_name || row.platform_code }}
              </span>
              <span v-else class="muted">—</span>
            </td>
            <td>
              <span v-if="row.label || row.supply_id" class="pill batch clipped" :title="row.label">
                {{ row.label || '#' + row.supply_id }}
              </span>
              <span v-else class="muted">—</span>
            </td>
            <td>
              <span class="muted">—</span>
            </td>
            <td class="priority-col">{{ row.priority ?? '—' }}</td>
            <td>
              <code>{{ row.masked_key || '••••' }}</code>
            </td>
            <td class="number-col" :class="{ spent: row.period_used_dollar }">{{ periodCost(row.period_used_dollar) }}</td>
            <td class="number-col">{{ row.edit_setting?.rpm_limit ?? row.supply_config?.rpm_limit ?? '—' }}</td>
            <td class="status-col"><ChannelStatusCell :row="row" :disable-failed="disableFailed.includes(row.id)" /></td>
            <td class="deployment">
              <ChannelModelScopeCell :row="row" />
            </td>
            <td class="created-at">{{ row.created_time ? fmtSecond(row.created_time * 1000) : '—' }}</td>
            <td v-if="canOperate" class="actions-col">
              <el-button size="small" @click="test = row">{{ $t('nasub.channels.test') }}</el-button>
              <el-button
                size="small"
                :type="row.status === 1 ? 'default' : 'primary'"
                :disabled="busy"
                @click="setStatus([row], row.status === 1 ? 2 : 1)"
              >{{ $t(row.status === 1 ? 'nasub.users.disabled' : 'nasub.users.enabled') }}</el-button>
            </td>
          </tr>
          <tr v-if="!rows.length">
            <td :colspan="canOperate ? 16 : 14" class="empty">{{ $t(loading ? 'common.loading' : 'nasub.portal.emptyFiltered') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <ChannelTestDialog v-if="test && canOperate" :visible="true" :channel="test" @update:visible="value => { if (!value) test = null }" />
  </section>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { setChannelStatus, type ChannelItem } from '@/api/nasub'
import { channelCategoryName } from '@/constants/nasubChannelTypes'
import { fmtSecond } from '@/utils/format'
import { isSupplierDisableDenied } from '@/lang/backend'
import ChannelModelScopeCell from './ChannelModelScopeCell.vue'
import ChannelStatusCell from './ChannelStatusCell.vue'
import ChannelTestDialog from './ChannelTestDialog.vue'

const props = defineProps<{ rows: ChannelItem[]; loading: boolean; canOperate: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const test = ref<ChannelItem | null>(null)
const running = ref(false)
const busy = computed(() => props.loading || running.value)
const selected = ref<number[]>([])
const selectedRows = computed(() => props.rows.filter(row => selected.value.includes(row.id)))
const enableTargets = computed(() => selectedRows.value.filter(row => row.status !== 1))
const disableTargets = computed(() => selectedRows.value.filter(row => row.status !== 2))

watch(() => props.rows, () => { selected.value = [] })

function selectPage(event: Event) {
  selected.value = (event.target as HTMLInputElement).checked ? props.rows.map(row => row.id) : []
}

function periodCost(value?: number) {
  return typeof value === 'number' && Number.isFinite(value) ? `$${value.toFixed(4)}` : '—'
}

const storageKey = 'nasub-disable-failed'
function readFailed(): number[] {
  try {
    const ids = JSON.parse(localStorage.getItem(storageKey) || '[]')
    return Array.isArray(ids) ? ids.filter(Number.isSafeInteger) : []
  } catch {
    return []
  }
}
const disableFailed = ref(readFailed())

function recordDisableResult(id: number, failed: boolean) {
  const ids = new Set(disableFailed.value)
  if (failed) ids.add(id)
  else ids.delete(id)
  disableFailed.value = [...ids]
  try { localStorage.setItem(storageKey, JSON.stringify(disableFailed.value)) } catch { /* Keep the warning in this session. */ }
}

async function setStatus(targets: ChannelItem[], status: 1 | 2) {
  if (busy.value || !props.canOperate || !targets.length) return
  running.value = true
  let ok = 0
  let pending = 0
  let fail = 0
  try {
    for (const row of targets) {
      try {
        const response = await setChannelStatus(row.id, status)
        if (response.data?.pending_pools?.length) pending++
        else ok++
        if (status === 2 && !response.data?.pending_pools?.length) recordDisableResult(row.id, false)
      } catch(error) {
        fail++
        if (status === 2 && isSupplierDisableDenied(error)) recordDisableResult(row.id, true)
      }
    }
    ElMessage({ message: t('nasub.flat.statusResult', { ok, pending, fail }), type: fail || pending ? 'warning' : 'success' })
  } finally {
    running.value = false
    emit('changed')
  }
}
</script>

<style scoped>
.flat-channels { min-width: 0; }
.list-toolbar, .batch-tools { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.list-toolbar { margin-block-end: 16px; }
.batch-tools { margin-inline-start: auto; color: var(--el-text-color-secondary); font-size: 13px; }
.batch-tools .el-button + .el-button { margin-inline-start: 0; }
.table-scroll { overflow-x: auto; border: 1px solid var(--el-border-color-lighter); border-radius: 8px; }
.channels-table { border-spacing: 0; width: 100%; color: var(--el-text-color-regular); font-size: 13px; }
.channels-table th, .channels-table td { padding: 13px 10px; text-align: start; white-space: nowrap; }
.channels-table th { background: var(--el-fill-color-light); color: var(--el-text-color-primary); font-weight: 600; }
.channels-table td { border-top: 1px solid var(--el-border-color-lighter); }
.channels-table tbody tr:hover { background: var(--el-fill-color-lighter); }
.channels-table th.number-col, .channels-table td.number-col { text-align: end; }
.channels-table :is(.priority-col, .status-col, .deployment, .actions-col) { text-align: center; }
.number-col, .priority-col, .local-id, .created-at { font-variant-numeric: tabular-nums; }
.channels-table .select-col {
  width: 44px;
  padding: 0;
  text-align: center;
  vertical-align: middle;
}
.channel-check {
  display: inline-grid;
  place-items: center;
  width: 32px;
  height: 32px;
  vertical-align: middle;
  cursor: pointer;
}
.channel-check input {
  appearance: none;
  display: grid;
  place-items: center;
  box-sizing: border-box;
  width: 17px;
  height: 17px;
  margin: 0;
  border: 1px solid var(--el-text-color-secondary);
  border-radius: 4px;
  background: var(--el-fill-color-blank);
  cursor: inherit;
}
.channel-check:hover input:enabled { border-color: var(--el-color-primary); }
.channel-check input:is(:checked, :indeterminate) {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary);
  color: var(--el-color-white);
}
.channel-check input:checked::after {
  content: '';
  width: 4px;
  height: 8px;
  border: solid currentColor;
  border-width: 0 2px 2px 0;
  transform: translateY(-1px) rotate(45deg);
}
.channel-check input:indeterminate::after {
  content: '';
  width: 9px;
  height: 2px;
  border-radius: 1px;
  background: currentColor;
}
.channel-check input:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 2px; }
.channel-check:has(input:disabled) { cursor: default; opacity: .55; }
@media (forced-colors: active) {
  .channel-check input { appearance: auto; }
  .channel-check input::after { display: none; }
}
.clipped { max-width: 165px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; vertical-align: middle; display: inline-block; }
.channel-name { color: var(--el-text-color-primary); }
.pill { border-radius: 5px; padding: 3px 7px; background: var(--el-fill-color); display: inline-block; font-size: 12px; }
.account { color: var(--el-color-primary-dark-2); background: var(--el-color-primary-light-9); }
.category { color: var(--el-color-success-dark-2); background: var(--el-color-success-light-9); }
.batch { color: var(--el-color-danger-dark-2); background: var(--el-color-danger-light-9); }
.muted { color: var(--el-text-color-secondary); }
.spent { color: var(--el-color-primary); }
.status-col { min-width: 100px; white-space: normal; }
.status-col :deep(.status-cell) {
  flex-flow: column nowrap;
  align-items: center;
}
.actions-col { min-width: 104px; }
.actions-col .el-button + .el-button { margin-inline-start: 5px; }
.channels-table .empty { color: var(--el-text-color-secondary); text-align: center; padding: 26px; }
</style>
