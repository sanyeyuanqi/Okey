<template>
  <el-table
    ref="tableRef"
    v-loading="loading"
    :data="rows"
    row-key="id"
    class="group-table"
    row-class-name="supply-group-row"
    header-row-class-name="supply-group-head"
    :empty-text="t('nasub.portal.emptyFiltered')"
  >
    <el-table-column type="expand" width="44">
      <template #expand="{ expanded }">
        <el-icon class="expand-mark" aria-hidden="true">
          <Minus v-if="expanded" /><Plus v-else />
        </el-icon>
      </template>
      <template #default="{ row }">
        <div class="group-details">
          <SupplyGroupChannels :key="row.id" :supply-id="row.id" :period="period" :category-code="categoryCode" :refresh-key="refreshKey" />
        </div>
      </template>
    </el-table-column>
    <el-table-column v-if="keyManagement" :label="t('nasub.keys.supplier')" min-width="140">
      <template #default="{ row }">
        <el-tag v-if="row.owner?.username || row.owner?.admin_username" size="small" type="info" disable-transitions>
          {{ row.owner.username || row.owner.admin_username }}
        </el-tag>
        <span v-else class="muted">—</span>
      </template>
    </el-table-column>
    <el-table-column :label="t('nasub.grouped.batch')" :min-width="batchColumnWidth">
      <template #default="{ row }">
        <span class="batch-label" :title="row.label">{{ row.label }}</span>
      </template>
    </el-table-column>
    <el-table-column prop="current_key_count" :label="t('nasub.grouped.keys')" min-width="84">
      <template #default="{ row }"><strong class="key-count">{{ row.current_key_count ?? '—' }}</strong></template>
    </el-table-column>
    <el-table-column :label="t('nasub.grouped.latestUpload')" min-width="172">
      <template #default="{ row }">
        <el-tooltip
          v-if="row.latest_upload"
          :content="t('nasub.grouped.uploadBreakdown', row.latest_upload)"
          placement="top"
        >
          <span class="group-tags upload-receipt" tabindex="0">
            <el-tag size="small" disable-transitions>{{ t('nasub.grouped.submitted', { n: row.latest_upload.submitted }) }}</el-tag>
            <el-tag size="small" type="success" disable-transitions>{{ t('nasub.grouped.added', { n: row.latest_upload.added }) }}</el-tag>
            <el-tag v-if="row.latest_upload.skipped" size="small" type="warning" disable-transitions>{{ t('nasub.grouped.skipped', { n: row.latest_upload.skipped }) }}</el-tag>
            <el-tag v-if="row.latest_upload.failed" size="small" type="danger" disable-transitions>{{ t('nasub.grouped.failed', { n: row.latest_upload.failed }) }}</el-tag>
          </span>
        </el-tooltip>
        <span v-else class="muted">—</span>
      </template>
    </el-table-column>
    <el-table-column :label="t('nasub.grouped.states')" min-width="145">
      <template #default="{ row }">
        <span v-if="row.status_counts || row.channels === 0" class="group-tags">
          <el-tag size="small" type="success" disable-transitions>{{ t('nasub.grouped.enabledCount', { n: row.status_counts?.[1] ?? 0 }) }}</el-tag>
          <el-tag size="small" type="info" disable-transitions>{{ t('nasub.grouped.disabledCount', { n: (row.status_counts?.[2] ?? 0) + (row.status_counts?.[3] ?? 0) }) }}</el-tag>
        </span>
        <span v-else class="muted">—</span>
      </template>
    </el-table-column>
    <el-table-column :label="t(period ? 'nasub.grouped.batchSpend' : 'nasub.channels.supplyCost')" min-width="140">
      <template #default="{ row }">
        <span class="amount">{{ formatCost(period ? row.period_used_dollar : row.used) }}</span>
      </template>
    </el-table-column>
    <el-table-column v-if="keyManagement" :label="t('nasub.keys.remark')" min-width="220">
      <template #default="{ row }">
        <div class="remark-cell">
          <span class="remark-text" :title="row.remark || undefined">{{ row.remark || '—' }}</span>
          <el-button
            v-if="canEditRemark"
            link
            type="primary"
            :icon="EditPen"
            :aria-label="t('nasub.keys.remarkTitle', { label: row.label })"
            @click="emit('editRemark', row)"
          />
        </div>
      </template>
    </el-table-column>
    <el-table-column :label="t('nasub.channels.testActions')" min-width="142">
      <template #default="{ row }">
        <el-button size="small" @click="emit('manage', row)">{{ t('nasub.grouped.manage') }}</el-button>
      </template>
    </el-table-column>
  </el-table>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { EditPen, Minus, Plus } from '@element-plus/icons-vue'
import type { TableInstance } from 'element-plus'
import { useI18n } from 'vue-i18n'
import type { SupplyRow } from '@/api/nasub'
import { useElementWidth } from '@/composables/useElementWidth'
import SupplyGroupChannels from './SupplyGroupChannels.vue'

const props = defineProps<{
  rows: SupplyRow[]
  loading: boolean
  period?: readonly [string, string] | null
  refreshKey?: number
  categoryCode?: string
  keyManagement?: boolean
  canEditRemark?: boolean
}>()
const emit = defineEmits<{ manage: [row: SupplyRow]; editRemark: [row: SupplyRow] }>()
const { t } = useI18n()
const tableRef = ref<TableInstance>()
const tableWidth = useElementWidth(computed<HTMLElement | undefined>(() => tableRef.value?.$el))
// Keep long batch names legible on wide screens. Reserve 730px for the five
// summary/action columns and the expander before giving the label extra room.
const batchColumnWidth = computed(() => {
  const reserved = props.keyManagement ? 1090 : 730
  return Math.max(props.keyManagement ? 200 : 292, Math.min(880, tableWidth.value - reserved))
})

function formatCost(value?: number) {
  return typeof value === 'number' && Number.isFinite(value) ? `$${value.toFixed(4)}` : '—'
}
</script>

<style lang="scss" scoped>
.group-table {
  width: 100%;
  color: var(--el-text-color-primary);
  border-radius: 8px;
}

.remark-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}

.remark-text {
  display: -webkit-box;
  overflow: hidden;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
}

.group-table :deep(.supply-group-head > th.el-table__cell) {
  background: var(--el-fill-color-light);
  color: var(--el-text-color-regular);
  font-weight: 600;
  padding-block: 12px;
}

.group-table :deep(.supply-group-row > td.el-table__cell) {
  padding-block: 14px;
}

.group-table :deep(.el-table__expanded-cell) {
  padding: 0;
}

.group-details {
  padding: 0 12px 12px 44px;
  background: var(--el-fill-color-lighter);
}

.expand-mark {
  width: 17px;
  height: 17px;
  padding: 2px;
  box-sizing: border-box;
  border: 1px solid var(--el-border-color);
  border-radius: 50%;
}

.group-tags {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  vertical-align: middle;
}

.batch-label {
  display: inline-block;
  vertical-align: middle;
  box-sizing: border-box;
  max-width: 100%;
  padding: 3px 10px;
  border-radius: 5px;
  color: color-mix(in srgb, #dc2877 65%, var(--el-text-color-primary));
  background: color-mix(in srgb, #e54a88 9%, var(--el-bg-color));
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.muted { color: var(--el-text-color-secondary); }
.key-count, .amount { font-variant-numeric: tabular-nums; }
.group-tags { flex-wrap: wrap; }
.group-tags :deep(.el-tag) { border-color: transparent; }
.upload-receipt { cursor: help; }
.key-count { color: var(--el-color-primary); }

@media (max-width: 768px) {
  .group-details { padding-inline: 8px; }
}
</style>
