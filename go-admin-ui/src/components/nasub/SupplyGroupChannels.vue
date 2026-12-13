<template>
  <div v-loading="loading" class="group-channels" :aria-busy="loading">
    <div v-if="failed" role="alert" class="detail-message">
      {{ $t('nasub.grouped.detailLoadError') }}
      <el-button link type="primary" @click="load">{{ $t('nasub.channels.retry') }}</el-button>
    </div>
    <template v-else>
      <div class="detail-scroll">
        <table class="detail-table">
          <thead>
            <tr>
              <th scope="col">{{ $t('nasub.supplies.localId') }}</th>
              <th scope="col">{{ $t('nasub.users.channelName') }}</th>
              <th scope="col">{{ $t('nasub.pools.category') }}</th>
              <th scope="col">{{ $t('nasub.channels.detailGroup') }}</th>
              <th scope="col">{{ $t('nasub.grouped.maskedKey') }}</th>
              <th scope="col">{{ $t('nasub.users.note') }}</th>
              <th scope="col">{{ $t('nasub.portal.colStatus') }}</th>
              <th scope="col" class="numeric">{{ $t(period ? 'nasub.grouped.periodCost' : 'nasub.channels.supplyCost') }}</th>
              <th scope="col" class="numeric">{{ $t('nasub.upload.rpmCap') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in rows" :key="row.id">
              <td>{{ row.id }}</td>
              <td class="channel-name">{{ row.name }}</td>
              <td>
                <el-tag v-if="row.category_code || row.category_name || row.category_display_name" size="small" type="info">{{ channelCategoryName(row, $t) }}</el-tag>
                <span v-else class="unavailable">—</span>
              </td>
              <td>{{ row.platform_name || row.platform_code || '—' }}</td>
              <td><code class="masked-key">{{ row.masked_key || '••••' }}</code></td>
              <td class="unavailable">—</td>
              <td><ChannelStatusCell :row="row" /></td>
              <td class="numeric">{{ cost(row) }}</td>
              <td class="numeric">{{ row.edit_setting?.rpm_limit ?? row.supply_config?.rpm_limit ?? '—' }}</td>
            </tr>
            <tr v-if="!rows.length && !loading">
              <td colspan="9" class="detail-empty">{{ $t('nasub.portal.emptyFiltered') }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <el-pagination
        v-if="total > pageSize"
        v-model:current-page="page"
        :page-size="pageSize"
        :total="total"
        size="small"
        layout="total, prev, pager, next"
        class="detail-pages"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { listChannels, type ChannelItem } from '@/api/nasub'
import { channelCategoryName } from '@/constants/nasubChannelTypes'
import ChannelStatusCell from '@/components/nasub/ChannelStatusCell.vue'

const props = defineProps<{
  supplyId: number
  categoryCode?: string
  period?: readonly [string, string] | null
  refreshKey?: number
}>()

const pageSize = 10
const page = ref(1)
const rows = ref<ChannelItem[]>([])
const total = ref(0)
const loading = ref(false)
const failed = ref(false)
let requestId = 0

function cost(row: ChannelItem) {
  const dollars = props.period ? row.period_used_dollar : row.used_dollar
  return typeof dollars === 'number' && Number.isFinite(dollars) ? `$${dollars.toFixed(4)}` : '—'
}

async function load() {
  const current = ++requestId
  failed.value = false
  rows.value = []
  if (!Number.isSafeInteger(props.supplyId) || props.supplyId <= 0) {
    total.value = 0
    loading.value = false
    failed.value = true
    return
  }
  loading.value = true
  try {
    const { data } = await listChannels({
      supply_id: props.supplyId,
      category_code: props.categoryCode,
      pageIndex: page.value,
      pageSize,
      start_date: props.period?.[0],
      end_date: props.period?.[1]
    })
    if (current !== requestId) return
    total.value = data.count
    const lastPage = Math.max(1, Math.ceil(total.value / pageSize))
    if (page.value > lastPage) {
      page.value = lastPage
    } else {
      rows.value = data.list ?? []
    }
  } catch {
    if (current === requestId) failed.value = true
  } finally {
    if (current === requestId) loading.value = false
  }
}

watch([() => props.supplyId, () => props.categoryCode, () => props.period?.[0], () => props.period?.[1], () => props.refreshKey, page], (
  [id, category, from, to], [previousId, previousCategory, previousFrom, previousTo]
) => {
  if (id !== previousId || category !== previousCategory || from !== previousFrom || to !== previousTo) {
    total.value = 0
    if (page.value !== 1) {
      page.value = 1
      return
    }
  }
  void load()
}, { immediate: true })
onBeforeUnmount(() => { requestId++ })
</script>

<style scoped>
.group-channels {
  min-width: 0;
  color: var(--el-text-color-regular);
}
.detail-scroll { overflow-x: auto; }
.detail-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
  text-align: start;
}
.detail-table th, .detail-table td {
  padding: 10px 12px;
  border-bottom: 1px solid var(--el-border-color-lighter);
  text-align: start;
  vertical-align: middle;
}
.detail-table th {
  background: var(--el-fill-color-light);
  color: var(--el-text-color-primary);
  font-weight: 600;
  white-space: nowrap;
}
.detail-table tbody tr:last-child td { border-bottom: 0; }
.channel-name {
  min-width: 130px;
  overflow-wrap: anywhere;
}
.masked-key { white-space: nowrap; }
.detail-table .numeric {
  text-align: end;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
}
.unavailable, .detail-empty { color: var(--el-text-color-secondary); }
.detail-table .detail-empty, .detail-message { padding: 16px; text-align: center; }
.detail-pages { justify-content: flex-end; padding: 8px 0 0; }
</style>
