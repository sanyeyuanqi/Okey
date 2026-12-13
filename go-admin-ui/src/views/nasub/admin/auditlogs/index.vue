<template>
  <PageContainer card class="audit-logs">
    <h2>{{ t('nasub.auditLogs.title') }}</h2>
    <div class="audit-hint">
      <el-icon aria-hidden="true"><InfoFilled /></el-icon>
      <span>
        {{ t('nasub.auditLogs.hint') }}
        <template v-if="hasReferences">{{ t('nasub.auditLogs.referenceHint') }}</template>
      </span>
    </div>

    <form class="audit-filters" @submit.prevent="search">
      <el-input
        v-model="filters.actor_name"
        class="actor"
        clearable
        :placeholder="t('nasub.auditLogs.username')"
        :aria-label="t('nasub.auditLogs.username')"
      />
      <el-date-picker
        v-model="filters.range"
        type="datetimerange"
        value-format="X"
        format="YYYY-MM-DD HH:mm:ss"
        :clearable="false"
        :prefix-icon="Calendar"
        range-separator="→"
        :aria-label="t('nasub.auditLogs.time')"
      />
      <el-input
        v-model="filters.route"
        class="route"
        clearable
        :placeholder="t('nasub.auditLogs.routeHint')"
        :aria-label="t('nasub.auditLogs.routeHint')"
      />
      <el-select
        v-model="filters.method"
        class="method"
        clearable
        :placeholder="t('nasub.auditLogs.method')"
        :aria-label="t('nasub.auditLogs.method')"
      >
        <el-option v-for="method in ['POST', 'PUT', 'DELETE', 'PATCH', 'GET']" :key="method" :value="method" />
      </el-select>
      <el-input
        v-model="filters.status"
        class="status"
        inputmode="numeric"
        clearable
        :placeholder="t('nasub.auditLogs.statusHint')"
        :aria-label="t('nasub.auditLogs.statusHint')"
      />
      <div class="audit-actions">
        <el-button type="primary" :icon="Search" native-type="submit">{{ t('nasub.auditLogs.query') }}</el-button>
        <el-button :icon="Refresh" @click="refresh">{{ t('common.refresh') }}</el-button>
      </div>
    </form>

    <el-table v-loading="table.loading" class="audit-table" :data="auditRows" row-key="id">
      <el-table-column type="expand" width="48" align="center">
        <template #expand="{ expanded }">
          <el-icon class="expand-symbol"><Minus v-if="expanded" /><Plus v-else /></el-icon>
        </template>
        <template #default="{ row }">
          <div class="audit-detail">
            <strong>{{ t('nasub.auditLogs.detailTitle') }}</strong>
            <el-descriptions :column="1" border size="small">
              <el-descriptions-item :label="t('nasub.auditLogs.actionCol')">{{ actionLabel(row) }}</el-descriptions-item>
              <el-descriptions-item :label="t('nasub.auditLogs.targetCol')">
                {{ targetLabel(row.target) }}<span v-if="row.target_id"> #{{ row.target_id }}</span>
              </el-descriptions-item>
              <el-descriptions-item :label="t('nasub.auditLogs.result')">
                {{ t(row.success ? 'nasub.auditLogs.success' : 'nasub.auditLogs.failure') }}
              </el-descriptions-item>
              <el-descriptions-item v-for="(value, key) in row.detail" :key="key" :label="detailLabel(String(key))">
                <pre v-if="value && typeof value === 'object'" class="detail-json" v-html="highlightJson(JSON.stringify(value, null, 2))" />
                <template v-else>{{ value ?? '—' }}</template>
              </el-descriptions-item>
            </el-descriptions>
          </div>
        </template>
      </el-table-column>
      <el-table-column :label="t('nasub.auditLogs.time')" width="170">
        <template #default="{ row }">{{ fmtSecond(row.created_at).replaceAll('-', '/') }}</template>
      </el-table-column>
      <el-table-column :label="t('nasub.auditLogs.actor')" width="180" show-overflow-tooltip>
        <template #default="{ row }">{{ row.actor_name || ('#' + row.actor_id) }}</template>
      </el-table-column>
      <el-table-column :label="t('nasub.auditLogs.role')" :width="locale === 'en-US' ? 190 : 126">
        <template #default="{ row }">
          <el-tag v-if="row.accountRole.label" class="role-cell" :type="row.accountRole.type" size="small">
            {{ row.accountRole.label }}
          </el-tag>
          <span v-else class="missing">{{ t('nasub.auditLogs.notRecorded') }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('nasub.auditLogs.ip')" width="140" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.detail?.ip">{{ row.detail.ip }}</span>
          <span v-else class="missing">{{ missingRequestText(row) }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('nasub.auditLogs.method')" width="100">
        <template #default="{ row }">
          <el-tag v-if="row.detail?.http_method || row.reference_method" class="method-tag" type="info" size="small">
            {{ row.detail?.http_method || row.reference_method }}
          </el-tag>
          <span v-else class="missing">{{ missingRequestText(row) }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('nasub.auditLogs.route')" min-width="320" show-overflow-tooltip>
        <template #default="{ row }">
          <template v-if="routeOf(row)">
            <span v-if="ACTION_KEYS[row.action]" class="route-action">{{ actionLabel(row) }}</span>
            <code>{{ routeOf(row) }}</code>
          </template>
          <template v-else>
            {{ actionLabel(row) || targetLabel(row.target) }}
            <template v-if="row.reference_route">
              <span class="source-note">{{ t('nasub.auditLogs.reference') }}</span>
              <code>{{ row.reference_route }}</code>
            </template>
          </template>
        </template>
      </el-table-column>
      <el-table-column :label="t('nasub.auditLogs.status')" width="108">
        <template #default="{ row }">
          <el-tag size="small" :type="statusType(row)">
            {{ row.detail?.http_status || t(row.success ? 'nasub.auditLogs.success' : 'nasub.auditLogs.failure') }}
            <template v-if="row.detail?.http_status && row.detail.http_status < 300 && row.success === false">
              {{ t('nasub.auditLogs.failure') }}
            </template>
          </el-tag>
        </template>
      </el-table-column>
      <template #empty>
        <div class="audit-empty">
          <svg width="100" height="64" viewBox="0 0 100 64" fill="none" aria-hidden="true">
            <ellipse cx="50" cy="58" rx="50" ry="6" fill="currentColor" opacity=".25" />
            <rect x="4" y="10" width="92" height="44" rx="12" stroke="currentColor" stroke-width="2" />
            <g stroke-width="3" stroke-linecap="round">
              <path d="M18 26q8-6 16 0t16 0t16 0t16 0" stroke="#9edede" />
              <path d="M18 38q8-6 16 0t16 0t16 0t16 0" stroke="currentColor" />
            </g>
          </svg>
          {{ t('common.empty') }}
        </div>
      </template>
    </el-table>
    <Pagination
      v-if="table.total"
      :total="table.total"
      :page="table.query.pageIndex"
      :limit="table.query.pageSize"
      :page-sizes="[20, 50, 100]"
      :layout="narrow ? 'prev, pager, next' : 'total, prev, pager, next, sizes'"
      :background="false"
      size="small"
      :pager-count="narrow ? 5 : 7"
      @pagination="onPage"
    />
  </PageContainer>
</template>

<script setup lang="ts">
import { computed, onActivated, onDeactivated, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Calendar, InfoFilled, Minus, Plus, Refresh, Search } from '@element-plus/icons-vue'

import PageContainer from '@/components/PageContainer/index.vue'
import Pagination from '@/components/Pagination/index.vue'
import { useTable } from '@/composables'
import { useNarrowScreen } from '@/composables/useNarrowScreen'
import { fmtSecond } from '@/utils/format'
import { highlightJson } from '@/utils/jsonHighlight'
import { listAuditLogs, type AuditLogRow } from '@/api/nasub'

defineOptions({ name: 'NaSubAdminAuditLogs' })

const { t, te, locale } = useI18n()
const narrow = useNarrowScreen()
const day = 86400
function lastDay(): [string, string] {
  const now = Math.floor(Date.now() / 1000)
  return [String(now - day), String(now)]
}

const filters = reactive({ actor_name: '', route: '', method: '', status: '', range: lastDay() })
let rollingRange = filters.range
const table = useTable<AuditLogRow, typeof filters>({
  defaultQuery: () => ({ ...filters }),
  pageSize: 20,
  api: q => listAuditLogs({
    actor_name: q.actor_name.trim() || undefined,
    start: q.range[0], end: q.range[1],
    route: q.route.trim() || undefined,
    method: q.method || undefined,
    status: q.status.trim() || undefined,
    writes_only: 1,
    pageIndex: q.pageIndex, pageSize: q.pageSize
  })
})

// 查询才应用输入框的改动，翻页和刷新始终使用已提交的筛选条件。
function search() {
  if (Number(filters.range[1]) - Number(filters.range[0]) > 31 * day) {
    return ElMessage.warning(t('nasub.auditLogs.rangeTooLong'))
  }
  if (filters.status.trim() && !/^[1-5]\d{2}$/.test(filters.status.trim())) {
    return ElMessage.warning(t('nasub.auditLogs.invalidStatus'))
  }
  Object.assign(table.query, filters)
  advanceDefaultRange()
  return table.search()
}

// 只在发起查询或刷新时滚动默认的 24 小时。日期选择器会替换数组，
// 已提交的自选时间和还未提交的输入都应保留。
function advanceDefaultRange() {
  if (table.query.range !== rollingRange) return
  const range = lastDay()
  if (filters.range === rollingRange) filters.range = range
  table.query.range = range
  rollingRange = table.query.range
}

function refresh() {
  advanceDefaultRange()
  return table.getList()
}

// 首次加载由 useTable 负责，返回缓存页时才重新请求当前页。
let returning = false
onDeactivated(() => { returning = true })
onActivated(() => {
  if (returning) void refresh()
  returning = false
})

function onPage({ page, limit }: { page: number; limit: number }) {
  return table.handlePagination({ page: limit === table.query.pageSize ? page : 1, limit })
}

const hasReferences = computed(() => table.rows.some(row => row.reference_route || row.current_role))

function isSystemEvent(row: AuditLogRow) {
  return !row.actor_id && row.actor_name === 'system'
}

function missingRequestText(row: AuditLogRow) {
  return t(isSystemEvent(row) ? 'nasub.auditLogs.notApplicable' : 'nasub.auditLogs.notRecorded')
}

const roleLabels = {
  admin: ['layout.accountRoles.admin', 'warning'],
  ops: ['layout.accountRoles.ops', 'primary'],
  nasub_portal: ['layout.accountRoles.supplier', 'success'],
  nasub_portal_master: ['layout.accountRoles.supplier', 'success'],
  nasub_portal_sub: ['layout.accountRoles.subAccount', 'info'],
  system: ['nasub.auditLogs.systemTask', 'info'],
  anonymous: ['nasub.auditLogs.anonymous', 'info']
} as const

function accountRole(row: AuditLogRow) {
  const recorded = typeof row.detail?.role === 'string' ? row.detail.role.trim() : ''
  const key = isSystemEvent(row) ? 'system' : recorded || row.current_role || ''
  const builtin = Object.hasOwn(roleLabels, key) ? roleLabels[key as keyof typeof roleLabels] : undefined
  if (builtin) return { label: t(builtin[0]), type: builtin[1] }
  return {
    label: row.role_name || (key.startsWith('nasub_custom_') ? t('nasub.auditLogs.customRole') : ''),
    type: 'primary'
  }
}

const auditRows = computed(() => table.rows.map(row => ({ ...row, accountRole: accountRole(row) })))

function routeOf(row: AuditLogRow) {
  return row.detail?.http_route || (row.target === 'route' && row.target_id?.startsWith('/') ? row.target_id : '')
}

function statusType(row: AuditLogRow) {
  const status = Number(row.detail?.http_status)
  if (status >= 500) return 'danger'
  if (status >= 400 || row.success === false) return 'warning'
  return 'success'
}

// 已知动作 → i18n 键（未知动作/降级行原值显示）
const ACTION_KEYS: Record<string, string> = {
  'channel.upload_submit': 'channelUploadSubmit',
  'channel.upload_replay': 'channelUploadReplay',
  'channel.resync': 'channelResync',
  'channel.resync.finish': 'channelResyncFinish',
  'channel.adopt_remote': 'channelAdoptRemote',
  'channel.reassert': 'channelReassert',
  'channel.batch_tag': 'channelBatchTag',
  'channel.boost': 'channelBoost',
  'channel.recalculate_priority': 'channelRecalculatePriority',
  'channel.settlement_note': 'channelSettlementNote',
  'channel.delete': 'channelDelete',
  'amount_sync.start': 'amountSyncStart',
  'amount_sync.finish': 'amountSyncFinish',
  'bill.freeze': 'billFreeze',
  'audit.purge': 'auditPurge',
  'request_log.purge': 'requestLogPurge',
  'request_log.import': 'requestLogImport',
  'proxy_pool.status': 'proxyStatus',
  'supply.remark': 'supplyRemark',
  'supply.status': 'supplyStatus',
  'supply.auto_status': 'supplyAutoStatus',
  'token.used': 'tokenUsed',
  'user.update_supplier': 'userUpdateSupplier',
  'user.supplier_status': 'userSupplierStatus',
  'user.supplier_role_mismatch': 'userSupplierRoleMismatch',
  'user.admin_create_sub_account': 'userAdminCreateSubAccount',
  'user.admin_update_sub_account': 'userAdminUpdateSubAccount',
  'user.create_sub_supplier': 'userCreateSubSupplier',
  'user.update_sub_supplier': 'userUpdateSubSupplier',
  'user.workspace_disabled': 'userWorkspaceDisabled',
  'supplier_group.create': 'supplierGroupCreate',
  'supplier_group.rename': 'supplierGroupRename',
  'supplier_group.assign': 'supplierGroupAssign',
  'model_quote.create': 'modelQuoteCreate',
  'model_quote.end_date': 'modelQuoteEndDate',
  'model_platform.category.create': 'modelPlatformCategoryCreate',
  'model_platform.category.remove': 'modelPlatformCategoryRemove',
  'model_platform.delete': 'modelPlatformDelete',
  'base_url_allowlist.save': 'baseUrlAllowlistSave',
  'aws_regions.save': 'awsRegionsSave',
  'aws_model_redirects.save': 'awsModelRedirectsSave',
  'proxy_pool.save': 'proxyPoolSave',
  'proxy_pool.delete': 'proxyPoolDelete',
  'proxy.replace': 'proxyReplace',
  'proxy.clear': 'proxyClear',
  'rate.apply': 'rateApply',
  'rate.review': 'rateReview',
  'rate.grant': 'rateGrant',
  'rate.revoke': 'rateRevoke',
  'user.login': 'login',
  'user.logout': 'logout',
  'account.create': 'accountCreate',
  'account.update': 'accountUpdate',
  'account.delete': 'accountDelete',
  'account.avatar': 'accountAvatar',
  'account.reset_password': 'passwordReset',
  'account.status': 'accountStatus',
  'account.password': 'passwordChange',
  'role.create': 'roleCreate',
  'role.update': 'roleUpdate',
  'role.delete': 'roleDelete',
  'role.status': 'roleStatus',
  'role.scope': 'roleScope',
  'file.upload': 'fileUpload',
  'channel.create': 'channelCreate', 'channel.test': 'channelTest', 'channel.status': 'channelStatus',
  'channel.test_direct': 'channelTestDirect',
  'channel.edit': 'channelEdit', 'channel.rate': 'channelRate', 'channel.placement_retry': 'channelPlacementRetry',
  'channel.push': 'channelPush', 'channel.create_compensate': 'channelCompensate',
  'channel.sync': 'channelSync', 'model_platform.save': 'platformSave',
  'model_platform.status': 'platformStatus', 'model_category.update': 'categoryUpdate',
  'pool.create': 'poolCreate', 'pool.update': 'poolUpdate', 'pool.delete': 'poolDelete', 'pool.test': 'poolTest',
  'template.create': 'templateCreate', 'template.update': 'templateUpdate',
  'template.status': 'templateStatus', 'template.delete': 'templateDelete',
  'user.create_supplier': 'userCreate', 'user.supplier': 'userSupplier',
  'user.unsupplier': 'userUnsupplier', 'user.backend_forbidden': 'userForbidden',
  'user.workspace_without_profile': 'workspaceNoProfile',
  'settlement.create': 'settlementCreate', 'settlement.statement': 'settlementStatement',
  'type_models.save': 'typeModelsSave', 'category_model_mapping.save': 'categoryModelMappingSave', 'auth.proof': 'authProof',
  'channel_groups.save': 'channelGroupsSave', 'channel_groups.status': 'channelGroupsStatus',
  'channel_groups.delete': 'channelGroupsDelete'
}
const TARGET_KEYS: Record<string, string> = {
  audit_log: 'auditLog',
  request_log: 'requestLog',
  settle_bill: 'settleBill',
  api_token: 'apiToken',
  upload_job: 'uploadJob',
  resync_job: 'resyncJob',
  amount_sync: 'amountSync',
  supply: 'supply',
  supplier_group: 'supplierGroup',
  model_quote: 'modelQuote',
  model_platform: 'modelPlatform',
  model_category: 'modelCategory',
  base_url_allowlist: 'baseUrlAllowlist',
  aws_regions: 'awsRegions',
  aws_model_redirects: 'awsModelRedirects',
  rate_apply: 'rateApply',
  proxy: 'proxy',
  type_models: 'typeModel',
  account: 'account', role: 'role', file: 'file',
  channel: 'channel', pool: 'pool', template: 'template', user: 'user',
  settlement: 'settlement', type_model: 'typeModel', category_model_mapping: 'categoryModelMapping',
  channel_group: 'channelGroup', route: 'route', proof: 'proof'
}
// HTTP 字段沿用原有翻译键，业务详情按后端字段名查找。
const DETAIL_KEYS: Record<string, string> = {
  status: 'recordStatus',
  role: 'role', business_status: 'businessStatus', http_method: 'method', http_route: 'route', http_status: 'status',
  query: 'query', ip: 'ip', latency_ms: 'latency', error: 'error'
}

const actionLabel = (row: AuditLogRow) => {
  if (row.action === 'channel.create' && row.detail?.job_id != null) return t('nasub.auditLogs.actions.uploadResult')
  const key = ACTION_KEYS[row.action]
  return key ? t('nasub.auditLogs.actions.' + key) : row.action
}
const targetLabel = (tp: string) => {
  const key = TARGET_KEYS[tp]
  return key ? t('nasub.auditLogs.targets.' + key) : (tp || '—')
}
const detailLabel = (k: string) => {
  const key = 'nasub.auditLogs.detailKeys.' + (DETAIL_KEYS[k] || k)
  return te(key) ? t(key) : k
}
</script>

<style lang="scss" scoped>
.audit-logs {
  padding: 24px;

  :deep(.page-container__body) {
    min-height: calc(100dvh - var(--ga-layout-header-h) - 48px);
    border-radius: 12px;
    box-shadow: 0 1px 3px var(--ga-bg-hover);
  }

  :deep(.el-card__body) { padding: 24px; }

  :deep(.pagination-container) {
    margin: 16px 0;
    padding: 0;

    .el-pagination__sizes .el-select { width: 88px; }
    .el-pager li.is-active {
      border: 1px solid currentColor;
      border-radius: 8px;
      font-weight: 400;
    }
  }

  h2 {
    margin: 0 0 12px;
    color: var(--ga-text-1);
    font-size: 21px;
    line-height: 28px;
  }
}

.audit-hint {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border: 1px solid var(--el-color-primary-light-7);
  border-radius: 10px;
  background: var(--el-color-primary-light-9);
  color: var(--ga-text-1);
  font-size: 13px;
  line-height: 22px;

  .el-icon { color: var(--el-color-primary); font-size: 15px; }
}

.audit-filters, .audit-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.audit-filters {
  flex-wrap: wrap;
  margin: 12px 0;

  .actor { width: 160px; }
  .route { width: 220px; }
  .method, .status { width: 110px; }
  :deep(.el-date-editor) { flex: none; width: 404px; max-width: 100%; }
  :deep(.el-range__icon) { order: 1; }
  :deep(.el-range-input) { flex: 1; min-width: 0; text-align: left; font-size: 13px; }
  :deep(.el-range-separator) { flex: none; width: 22px; color: var(--ga-text-3); }
  .el-button { min-width: 82px; margin: 0; }
}

.audit-table {
  --el-table-border-color: color-mix(in srgb, var(--el-color-primary) 9%, var(--ga-bg-container));

  border: 0;
  border-radius: 10px 10px 0 0;
  color: var(--ga-text-1);

  :deep(th.el-table__cell), :deep(.el-table__row td.el-table__cell) {
    padding: 7px 0;
    border-bottom: 1px solid var(--el-table-border-color);
  }

  :deep(th.el-table__cell) {
    background: color-mix(in srgb, var(--el-color-primary) 4%, var(--ga-bg-container));
    color: var(--ga-text-1);
  }

  :deep(.cell) { padding: 0 8px; line-height: 24px; }
  :deep(.el-table__empty-block) { min-height: 135px; }
  :deep(.el-table__expand-icon) {
    display: inline-flex;
    justify-content: center;
    align-items: center;
    margin: 0;
    vertical-align: middle;
  }

  .expand-symbol {
    width: 16px;
    height: 16px;
    border: 1px solid var(--el-table-border-color);
    border-radius: 50%;
    color: var(--ga-text-1);
  }

  .el-tag {
    height: 22px;
    padding: 0 8px;
    border: 0;
    border-radius: 6px;
    font-size: 12px;
  }

  .method-tag { color: var(--ga-text-1); background: var(--ga-bg-hover); }
  .missing, .source-note { color: var(--ga-text-3); font-size: 12px; }
  .source-note { margin: 0 6px; }
  .role-cell {
    max-width: 100%;
    height: auto;
    min-height: 22px;
    line-height: 18px;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  .route-action { margin-right: 8px; }

  code {
    padding: 1px 5px;
    border: 1px solid var(--ga-border);
    border-radius: 3px;
    background: var(--ga-bg-hover);
    font: 12px var(--ga-font-mono);
  }
}

.audit-empty {
  display: grid;
  justify-items: center;
  gap: 12px;
  line-height: 22px;
  color: var(--ga-text-3);

  svg { color: var(--el-color-primary-light-8); }
}

.audit-detail {
  position: sticky;
  left: 0;
  max-width: min(900px, 100vw - 48px);
  padding: 0 16px;
  overflow-wrap: anywhere;

  strong { display: block; margin-bottom: 8px; }
  :deep(.el-descriptions__label) { width: 150px; }
}

@media (max-width: 767px) {
  .audit-logs {
    padding: 0;
    :deep(.page-container__body) { min-height: calc(100dvh - var(--ga-layout-header-h)); border-radius: 0; }
    :deep(.el-card__body) { padding: 12px; }
    :deep(.pagination-container) { justify-content: center; }
  }

  .audit-filters {
    .actor, .route, :deep(.el-date-editor) { width: 100%; }
    .method, .status { flex: 1; min-width: 100px; }
    :deep(.el-range-input) { font-size: 12px; }
  }

  .audit-actions {
    width: 100%;
    .el-button { flex: 1; }
  }

  .audit-detail {
    padding: 0 6px;
    :deep(.el-descriptions__label) { width: 100px; }
  }
}

/* 对象值（JSON）按编辑器同款排版读；着色语义与 JsonCodeArea 同一套 */
.detail-json {
  --dj-str: #16833a;
  --dj-num: #b35c00;
  --dj-lit: #953800;

  margin: 0;
  padding: 6px 8px;
  background: var(--ga-bg-subtle);
  border-radius: var(--ga-radius-sm);
  font-family: var(--ga-font-mono);
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
}

:global(html.dark) .detail-json {
  --dj-str: #7ee787;
  --dj-num: #f2cc60;
  --dj-lit: #ff7b72;
}

.detail-json :deep(.tok-key) { color: var(--el-color-primary); }
.detail-json :deep(.tok-str) { color: var(--dj-str); }
.detail-json :deep(.tok-num) { color: var(--dj-num); }
.detail-json :deep(.tok-bool),
.detail-json :deep(.tok-null) { color: var(--dj-lit); }
.detail-json :deep(.tok-punct) { color: var(--ga-text-2); }
</style>
