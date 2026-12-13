<template>
  <section class="flat-channels">
    <div v-if="canOperate" class="bulk-tools">
      <span>{{ t('nasub.portal.selectedOf', { count: targets.length }) }}</span>
      <el-button :icon="VideoPlay" :disabled="busy || !enableTargets.length" @click="runBulk('enable', enableTargets)">{{ t('nasub.portal.batchEnable') }}</el-button>
      <el-button :icon="VideoPause" :disabled="busy || !disableTargets.length" @click="runBulk('disable', disableTargets)">{{ t('nasub.portal.batchDisable') }}</el-button>
      <template v-if="admin">
        <el-button :icon="PriceTag" :disabled="busy || !targets.length" @click="editText('tag', targets)">{{ t('nasub.keys.batchTag') }}</el-button>
        <el-button :icon="Refresh" :disabled="busy || !targets.length" @click="runBulk('relist')">{{ t('nasub.keys.relist') }}</el-button>
        <el-tooltip :content="t('nasub.keys.noTencent')">
          <span tabindex="0"><el-button :icon="Upload" disabled>{{ t('nasub.keys.tencent') }}</el-button></span>
        </el-tooltip>
        <el-button :icon="Delete" :disabled="busy || !targets.length" @click="runBulk('remove')">{{ t('nasub.keys.remove') }}</el-button>
        <el-tooltip :content="t('nasub.keys.noPlaintext')">
          <span tabindex="0"><el-button :icon="CopyDocument" disabled>{{ t('nasub.keys.copy') }}</el-button></span>
        </el-tooltip>
      </template>
    </div>

    <div v-loading="loading" class="table-scroll" :aria-busy="loading">
      <table>
        <thead>
          <tr>
            <th v-if="canOperate" scope="col" class="check">
              <input type="checkbox" :aria-label="t('nasub.keys.selectPage')" :checked="all" :indeterminate="!!targets.length && !all" :disabled="busy || !rows.length" @change="selectPage">
            </th>
            <th scope="col" style="width: 72px">ID</th>
            <th scope="col" style="width: 106px">{{ t('nasub.keys.supplier') }}</th>
            <th scope="col" style="width: 106px">{{ t('nasub.keys.subAccount') }}</th>
            <th scope="col" style="width: 118px">{{ t('nasub.users.channelName') }}</th>
            <th scope="col" style="width: 130px">{{ t('nasub.pools.category') }}</th>
            <th scope="col" style="width: 100px">{{ t('nasub.keys.group') }}</th>
            <th scope="col" style="width: 112px">{{ t('nasub.flat.tag') }}</th>
            <th scope="col" style="width: 150px">{{ t('nasub.users.note') }}</th>
            <th scope="col" style="width: 90px">{{ t('nasub.keys.price') }}</th>
            <th scope="col" style="width: 140px">{{ t('nasub.keys.settlement') }}</th>
            <th scope="col" style="width: 100px" :title="t('nasub.keys.priorityTip')">{{ t('nasub.keys.costPriority') }}</th>
            <th scope="col" style="width: 98px">{{ t('nasub.keys.boost') }}</th>
            <th scope="col" style="width: 116px">{{ t('nasub.grouped.maskedKey') }}</th>
            <th scope="col" style="width: 266px">{{ t('nasub.keys.fullKey') }}</th>
            <th scope="col" style="width: 117px">Base URL</th>
            <th scope="col" style="width: 92px">New API ID</th>
            <th scope="col" style="width: 130px">{{ t('nasub.grouped.periodCost') }}</th>
            <th scope="col" style="width: 170px">{{ t('nasub.portal.colStatus') }}</th>
            <th scope="col" style="width: 100px">{{ t('nasub.upload.rpmCap') }}</th>
            <th scope="col" style="width: 155px">{{ t('nasub.portal.createdAt') }}</th>
            <th scope="col" class="actions">{{ t('common.actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id" :class="{ selected: selected.includes(row.id) }">
            <td v-if="canOperate" class="check">
              <input v-model="selected" type="checkbox" :value="row.id" :aria-label="t('nasub.flat.selectChannel', { id: row.id })" :disabled="busy">
            </td>
            <td>{{ row.id }}</td>
            <td><span class="supplier" :title="supplier(row)">{{ supplier(row) }}</span></td>
            <td><span v-if="row.sub_account_name" class="pill violet" :title="row.sub_account_name">{{ row.sub_account_name }}</span><template v-else>—</template></td>
            <td><span class="clip" :title="row.name">{{ row.name }}</span></td>
            <td><span class="pill" :class="tone(row.category_code)" :title="channelCategoryName(row, t)">{{ channelCategoryName(row, t) }}</span></td>
            <td><span class="pill" :title="groupName(row)">{{ groupName(row) }}</span></td>
            <td><span v-if="row.admin_tag || row.label" class="pill pink" :title="[row.admin_tag, row.label].filter(Boolean).join(' · ')">{{ row.admin_tag || row.label }}</span><template v-else>—</template></td>
            <td><span class="clip" :title="row.batch_remark">{{ row.batch_remark || '—' }}</span></td>
            <td class="price">{{ row.cost_price == null ? '—' : row.cost_price.toFixed(4) }}</td>
            <td><span class="clip" :title="row.settlement_note">{{ row.settlement_note || '—' }}</span></td>
            <td><span v-if="row.cost_priority != null" class="pill blue" :title="t('nasub.keys.priorityTip')">{{ row.cost_priority }}</span><template v-else>—</template></td>
            <td>
              <el-switch
                size="small"
                :model-value="!!row.priority_boost"
                :disabled="!admin || busy"
                :aria-label="t('nasub.keys.boost') + ' #' + row.id"
                @change="toggleBoost(row)"
              />
            </td>
            <td><code>{{ row.masked_key || '••••' }}</code></td>
            <td>
              <div class="key-controls">
                <span class="muted">{{ t('nasub.keys.noStoredKey') }}</span>
                <el-tooltip :content="t('nasub.keys.noPlaintext')">
                  <span tabindex="0"><el-button :icon="View" link disabled size="small">{{ t('nasub.keys.view') }}</el-button></span>
                </el-tooltip>
                <el-button v-if="admin" link size="small" type="primary" :disabled="busy" @click="editing = row">{{ t('nasub.keys.replace') }}</el-button>
              </div>
            </td>
            <td><span class="clip" :title="row.base_url">{{ row.base_url || '—' }}</span></td>
            <td>{{ row.newapi_channel_id || '—' }}</td>
            <td>{{ row.period_used_dollar == null ? '—' : '$' + row.period_used_dollar.toFixed(4) }}</td>
            <td><ChannelStatusCell :row="row" /></td>
            <td>{{ row.edit_setting?.rpm_limit ?? row.supply_config?.rpm_limit ?? '—' }}</td>
            <td>{{ row.created_time ? fmtSecond(row.created_time * 1000) : '—' }}</td>
            <td class="actions">
              <div class="row-tools">
                <el-dropdown trigger="click" :disabled="busy">
                  <el-button :icon="MoreFilled" size="small" :disabled="busy">{{ t('nasub.keys.more') }}</el-button>
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item @click="detail = row">{{ t('nasub.keys.details') }}</el-dropdown-item>
                      <el-dropdown-item v-if="canEditRemark && row.supply_id" @click="emit('editRemark', { id: row.supply_id, label: row.label, remark: row.batch_remark })">{{ t('nasub.keys.remark') }}</el-dropdown-item>
                      <el-dropdown-item v-if="admin" @click="editText('note', [row])">{{ t('nasub.keys.settlement') }}</el-dropdown-item>
                      <el-dropdown-item v-if="admin" @click="editText('tag', [row])">{{ t('nasub.flat.tag') }}</el-dropdown-item>
                      <el-dropdown-item v-if="admin" @click="runBulk('relist', [row])">{{ t('nasub.keys.singleRelist') }}</el-dropdown-item>
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
                <template v-if="canOperate">
                  <el-button :icon="Lightning" size="small" :disabled="busy" @click="test = row">{{ t('nasub.channels.test') }}</el-button>
                  <el-button
                    size="small"
                    :type="row.status === 1 ? 'default' : 'primary'"
                    :icon="row.status === 1 ? VideoPause : VideoPlay"
                    :disabled="busy"
                    @click="runBulk(row.status === 1 ? 'disable' : 'enable', [row])"
                  >{{ t(row.status === 1 ? 'nasub.users.disabled' : 'nasub.users.enabled') }}</el-button>
                  <el-button v-if="admin" :icon="Delete" size="small" type="danger" plain :disabled="busy" @click="runBulk('remove', [row])">{{ t('common.delete') }}</el-button>
                </template>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
      <el-empty v-if="!loading && !rows.length" :description="t('nasub.keys.empty')" :image-size="72" />
    </div>
    <ChannelDetailDialog v-if="detail" :visible="true" :channel="detail" @update:visible="value => { if (!value) detail = null }" />
    <ChannelTestDialog v-if="test && canOperate" :visible="true" :channel="test" @update:visible="value => { if (!value) test = null }" />
    <KeyReplacementDialog v-if="editing && admin" :channel="editing" @close="editing = null" @saved="emit('changed')" />
  </section>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { CopyDocument, Delete, Lightning, MoreFilled, PriceTag, Refresh, Upload, VideoPause, VideoPlay, View } from '@element-plus/icons-vue'
import type { ChannelItem } from '@/api/nasub'
import { channelCategoryName } from '@/constants/nasubChannelTypes'
import { fmtSecond } from '@/utils/format'
import ChannelDetailDialog from './ChannelDetailDialog.vue'
import ChannelStatusCell from './ChannelStatusCell.vue'
import ChannelTestDialog from './ChannelTestDialog.vue'
import KeyReplacementDialog from './KeyReplacementDialog.vue'
import { useKeyActions } from './useKeyActions'

const props = defineProps<{ rows: ChannelItem[]; loading: boolean; canOperate: boolean; admin: boolean; canEditRemark: boolean }>()
const emit = defineEmits<{
  changed: []
  editRemark: [row: { id: number; label: string; remark?: string }]
}>()
const { t } = useI18n()
const { busy, selected, targets, all, selectPage, enableTargets, disableTargets, editText, toggleBoost, runBulk } =
  useKeyActions(props, () => emit('changed'))
defineExpose({ runBulk })
const test = ref<ChannelItem | null>(null)
const detail = ref<ChannelItem | null>(null)
const editing = ref<ChannelItem | null>(null)
const supplier = (row: ChannelItem) => row.supplier_name || row.owner?.username || row.owner?.admin_username || '—'
const groupName = (row: ChannelItem) => row.channel_group_name || row.group || '—'
function tone(code = '') {
  if (code.includes('anthropic') || code.includes('claude')) return 'violet'
  if (code.includes('openai')) return 'green'
  if (code.includes('google') || code.includes('aws')) return 'orange'
  return 'blue'
}
</script>

<style scoped lang="scss">
.flat-channels { min-width: 0; }
.bulk-tools, .row-tools, .key-controls {
  display: flex;
  align-items: center;
  gap: 8px;
  .el-button { margin: 0; }
}
.muted { font-size: 12px; color: var(--el-text-color-secondary); }
.bulk-tools {
  flex-wrap: wrap;
  margin-bottom: 16px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.table-scroll { min-height: 120px; overflow: auto; border-radius: 10px 10px 0 0; }
table {
  width: 100%;
  table-layout: fixed;
  border-spacing: 0;
  font-size: 13px;
  color: var(--el-text-color-primary);
  font-variant-numeric: tabular-nums;
}
th, td {
  height: 76px;
  padding: 12px;
  line-height: 22px;
  text-align: left;
  border-bottom: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
  overflow-wrap: anywhere;
}
th { background: color-mix(in srgb, var(--el-color-primary) 5%, var(--el-bg-color)); font-weight: 600; }
tbody tr:hover td, tr.selected td { background: var(--el-fill-color-light); }
.check { width: 50px; text-align: center; }
input[type='checkbox'] {
  vertical-align: middle;
  width: 16px;
  height: 16px;
  accent-color: var(--el-color-primary);
  cursor: pointer;
  &:not(:checked):not(:indeterminate) {
    appearance: none;
    border: 1px solid var(--el-border-color);
    border-radius: 5px;
    background: var(--el-bg-color);
    &:hover { border-color: var(--el-color-primary); }
  }
}
.supplier { display: -webkit-box; -webkit-line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
.clip, .pill, code { display: inline-block; vertical-align: middle; max-width: 100%; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
code { font-size: 11px; }
.pill {
  padding: 0 7px;
  background: var(--el-fill-color);
  border-radius: 6px;
  font-size: 12px;
  &.blue { background: var(--el-color-primary-light-9); color: var(--el-color-primary); }
  &.orange { background: var(--el-color-warning-light-9); color: var(--el-color-warning-dark-2); }
  &.green { background: var(--el-color-success-light-9); color: var(--el-color-success-dark-2); }
  &.violet { background: rgba(127, 65, 242, .09); color: #793dea; }
  &.pink { background: rgba(245, 50, 130, .09); color: #e72676; }
}
.price { color: var(--el-color-warning-dark-2); }
.actions {
  width: 290px;
  padding-inline: 14px;
  position: sticky;
  right: 0;
  z-index: 1;
  box-shadow: -6px 0 10px -8px rgba(0, 0, 0, .24);
}
.row-tools {
  gap: 4px;
  .el-button { padding-inline: 8px; border-radius: 6px; }
}
@media (max-width: 767px) {
  .actions { position: static; }
  .bulk-tools { gap: 6px; }
  .bulk-tools .el-button { font-size: 12px; padding-inline: 9px; }
}
</style>
