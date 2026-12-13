import axios from 'axios'

import request from '@/utils/request'
import { useUserStore } from '@/stores/user'
import { getToken } from '@/utils/auth'
import type { ApiResponse, PageResult } from '@/types/api'
// 供应商版站点回填的上架状态结构（私有 fork 格式）归 channelStatus.ts 所有；
// 这里只作类型引用（type-only，无运行时环）。
import type { SupplierPublication } from '@/constants/channelStatus'
import type { ModelQuote } from './model-quotes'

/** nasub（供应商上号）endpoints。信封之外没有第二种响应形态。 */

// ---- 站点 ----

export type PoolAuthMode = 'login' | 'bearer' | 'legacy_token'

export interface PoolCategoryOption {
  code: string
  name: string
  upload_supported?: boolean
  models?: string[]
}

export interface PoolCategoryRule {
  upstream_group?: string
  upstream_groups?: string[]
  excluded_models?: string[]
  rejectDuplicateKey?: boolean
  discount: number
}

export type PoolCategoryRuleInput = Required<Pick<PoolCategoryRule, 'upstream_groups' | 'discount' | 'rejectDuplicateKey'>>
  & Pick<PoolCategoryRule, 'excluded_models'>

export interface PoolRuleSnapshot {
  accept_new: boolean
  accepted_categories: string[] | null
  push_priority: number | null
  push_weight: number | null
  category_rules: Record<string, PoolCategoryRule>
  intake_configured: boolean
}

export interface PoolRuleHistoryEntry {
  id: number
  revision: number
  changed_at: string
  changed_by: string
  before: PoolRuleSnapshot | null
  after: PoolRuleSnapshot
}

export interface PoolView {
  id: number
  name: string
  base_url: string
  dialect: string
  accept_new: boolean
  /** null follows all current and future categories; an empty list accepts none. */
  accepted_categories: string[] | null
  intake_configured: boolean
  intake_revision: number
  category_rules: Record<string, PoolCategoryRule>
  push_priority: number | null
  push_weight: number | null
  category_options: PoolCategoryOption[]
  intake_updated_by: string
  intake_updated_at: string | null
  quota_per_unit: number
  version: number
  pat_set: boolean
  auth_mode?: PoolAuthMode
  new_api_user?: number
  /** 凭据为 登录用户名:密码（渠道禁用/删除受远端平台管控）。 */
  login_mode?: boolean
  reason?: string
}

export interface PoolControl {
  name: string
  accept_new?: boolean
  intake_revision?: number
  category_rules?: Record<string, PoolCategoryRuleInput>
  accepted_categories?: string[] | null
  push_priority?: number | null
  push_weight?: number | null
  base_url: string
  pat: string
  auth_mode?: PoolAuthMode
  new_api_user?: number
  dialect?: string
  confirm_address_change?: boolean
}

export function listPools(params?: { name?: string; all?: string; pageIndex?: number; pageSize?: number }) {
  return request<ApiResponse<{ list: PoolView[]; count: number }>>({ url: '/api/v1/nasub/pools', method: 'get', params })
}

export function getPool(id: number) {
  return request<ApiResponse<PoolView>>({ url: '/api/v1/nasub/pools/' + id, method: 'get' })
}

export function getPoolUpstreamGroups(id: number) {
  return request<ApiResponse<string[]>>({ url: '/api/v1/nasub/pools/' + id + '/upstream-groups', method: 'get' })
}

export function addPool(data: PoolControl) {
  return request<ApiResponse<{ id: number }>>({
    url: '/api/v1/nasub/pools', method: 'post', data
  })
}

export function updatePool(id: number, data: Partial<PoolControl>) {
  return request<ApiResponse<unknown>>({
    url: '/api/v1/nasub/pools/' + id, method: 'put', data
  })
}

export function getPoolRuleHistory(id: number, params: { pageIndex: number; pageSize: number }) {
  return request<ApiResponse<PageResult<PoolRuleHistoryEntry>>>({
    url: '/api/v1/nasub/pools/' + id + '/push-rules/history', method: 'get', params
  })
}

export function deletePool(id: number) {
  return request<ApiResponse<unknown>>({ url: '/api/v1/nasub/pools/' + id, method: 'delete' })
}

// ---- 供应商 ----

export interface SupplierView {
  userId: number
  username: string
  nickName: string
  /** Actual authorization role; supplier level below describes business ownership. */
  roleId?: number
  roleKey?: string
  roleName?: string
  status: string
  createBy: number
  /** 2 供应商、3 子账户；历史 0/1 值由迁移统一为 2。 */
  level: number
  madeAt: number
  /** 名下渠道数（含软删）；供应商行包含自己和子账户的家族合计。 */
  channels: number
  /** Opt-in family statistics: actual non-deleted channels and child accounts. */
  subAccountCount?: number
  channelCount?: number
  /** Frozen bill face in USD; excludes usage that has not been billed yet. */
  frozenFaceUsd?: number
  /** Payable USD frozen on settled bills, not net cash payments. */
  settledPayableUsd?: number
  settledPayableCny?: number
  supplierGroupId?: number
  supplierGroupName?: string
  groupQuoteRates?: { minRate: number; maxRate: number }
  groupQuoteCnyRates?: { minRate: number; maxRate: number }
  groupDefaultQuotes?: Pick<ModelQuote, 'channelType' | 'rate' | 'priceUnit' | 'priceMode' | 'tiers'>[]
}

/** Supplier list, server-paged; username and nickname match fuzzily, level 1/2/3 filters the tier. */
export function listSuppliers(params?: Record<string, unknown>) {
  return request<ApiResponse<PageResult<SupplierView>>>({ url: '/api/v1/nasub/users', method: 'get', params })
}

/** Creates a supplier account and profile together. New suppliers use level 2
 * internally so they can manage their own subaccounts. */
export function createSupplier(data: {
  username: string
  nickName: string
  level?: number
  password?: string
  supplierGroupId?: number
  costPrice?: number | null
  salePrice?: number | null
}) {
  return request<ApiResponse<{ id: number }>>({ url: '/api/v1/nasub/users', method: 'post', data })
}

/** Updates account details; an empty password leaves it unchanged. The account
 * page passes level 0 to preserve the supplier family. */
export function updateSupplier(id: number, data: { nickName: string; password?: string; level?: number }) {
  return request<ApiResponse<unknown>>({ url: `/api/v1/nasub/users/${id}`, method: 'put', data })
}

export function updateSupplierStatus(id: number, status: '1' | '2') {
  return request<ApiResponse<unknown>>({ url: `/api/v1/nasub/users/${id}`, method: 'put', data: { status }})
}

/** 子供应商列表（总代工作台）：名下（create_by 链）level=3 的子供应商，
 *  渠道数/已用/已结/待结按总代的结账水位（与总代结算弹窗同口径）。 */
export function listSubSuppliers(params?: Record<string, unknown>) {
  return request<ApiResponse<PageResult<SupplierView>>>({ url: '/api/v1/nasub/portal/subs', method: 'get', params })
}

/** 总代创建子供应商：建号（工作台角色，归属本总代）+ level=3 档案，一步完成。 */
export function createSubSupplier(data: { username: string; nickName: string }) {
  return request<ApiResponse<{ id: number }>>({ url: '/api/v1/nasub/portal/subs', method: 'post', data })
}

/** 总代修改自己的子供应商：昵称必填，密码空 = 不改；类型不可改。 */
export function updateSubSupplier(id: number, data: { nickName: string; password?: string }) {
  return request<ApiResponse<unknown>>({ url: `/api/v1/nasub/portal/subs/${id}`, method: 'put', data })
}

/** 登记一笔结账：billIds 是本次结清的批次账单——服务端置为已结算并指向本笔
 *  流水，全有或全无（混进别家的、已结算的或不存在的账单整笔拒绝）。本笔
 *  的消耗与面额由服务端从账单冻结值算出，前端不传；paidAt 可补记期间；
 *  exchangeRate 冻结本笔换算口径（支付金额 = 面额 ÷ 汇率，两位小数）。 */
export function recordSettlement(id: number, data: {
  amountUsd: number; note: string; paidAt?: number; reversesId?: number; billIds?: number[]
  exchangeRate?: number
}) {
  return request<ApiResponse<unknown>>({
    url: `/api/v1/nasub/users/${id}/settlements`, method: 'post', data
  })
}

/** 结账流水的一行明细。kind 标明口径：supply = 批次账单（上传批次 × 账单日，
 *  当前口径）；channel = 批次口径之前的渠道账单（只读历史）；item = 更早的
 *  冻结明细（渠道 × 结算窗口）。 */
export interface SettlementItemRow {
  kind: 'supply' | 'channel' | 'item'
  /** 账单 id（账单口径的明细才有）。 */
  billId?: number
  /** 账单日期（UTC 的 2006-01-02；账单口径的明细才有）。 */
  billDate?: string
  /** 批次（渠道主表行）id——批次账单才有。 */
  supplyId?: number
  /** 批次标识 / 渠道名（冻结）。 */
  name: string
  /** 渠道分类号（new-api 渠道号）与渠道分组名——批次账单才有。 */
  type?: number
  group?: string
  /** 出账时批次在册的渠道数——批次账单才有。 */
  channelCount?: number
  /** 渠道 id——存量渠道账单与冻结明细才有（软删后仍可回溯）。 */
  channelId?: number
  template: string
  pool: string
  faceUsd: number
  rate: number
  payableUsd: number
  payableCny?: number
  /** 出账窗口（上一条账单的期末到这一条的期末）或结算窗口，Unix 秒。 */
  windowStart: number
  windowEnd: number
}

/** 登记结账弹窗的一行：一条未结算的批次账单——某个上传批次在某个账单日
 *  的增量，面额与生效折扣在记账时点冻结。billId 是结算勾选的键。 */
export interface SettleBillRow {
  billId: number
  /** UTC 日期（2006-01-02）。 */
  billDate: string
  /** 批次（渠道主表行）。 */
  supplyId: number
  /** 批次标识（冻结）。 */
  label: string
  /** 渠道分类号（new-api 渠道号）。 */
  type: number
  groupId: number
  group: string
  faceUsd: number
  rate: number
  payableUsd: number
  payableCny?: number
}

/** 一张账单的逐渠道消耗明细（出账时点冻结的面额）：一张账单的明细面额之
 *  和等于账单面额；折扣随账单冻结，结算金额 = 面额 × 折扣。 */
export interface SettleBillChannelRow {
  channelId: number
  /** 冻结的推送名。 */
  channelName: string
  /** 冻结的批次标识。 */
  label: string
  faceUsd: number
  rate: number
  payableUsd: number
  payableCny?: number
}

/** 登记结账弹窗的账单列表：合计覆盖全部筛选行（非仅本页）。 */
export interface SettleBillsResp {
  count: number
  pageIndex: number
  pageSize: number
  faceTotal: number
  payableTotal: number
  payableCnyTotal?: number
  bills: SettleBillRow[]
}

export interface SettlementRow {
  id: number
  /** 支付金额（面额 ÷ 汇率，两位小数）。 */
  amountUsd: number
  /** 消耗：原始面额之和（美元；冻结，旧数据/冲销行为 0）。 */
  usedUsd: number
  /** 面额：面额×折扣 之和（结算金额合计；冻结）。 */
  settleUsd: number
  settleCny?: number
  /** 登记时采用的美元兑人民币汇率（冻结；0 = 旧数据未记）。 */
  exchangeRate: number
  note: string
  /** 期间时间（Unix 秒；补记时与录入时间不同）。 */
  paidAt?: number
  /** >0：本行冲销那一行（金额为负）。 */
  reversesId: number
  /** 本行已被冲销的合计（净额 = amountUsd − reversed）。 */
  reversed: number
  /** 录入时间（Unix 秒）。 */
  createdAt: number
  /** 结账明细（冻结，可回溯）：结清的批次账单 / 存量渠道账单 / 旧冻结明细。 */
  items: SettlementItemRow[]
}

/** 供应商结账明细弹窗所需的流水字段。 */
export interface SettlementDetailLike {
  amountUsd: number
  usedUsd: number
  settleUsd: number
  settleCny?: number
  exchangeRate: number
  note: string
  paidAt?: number
  createdAt: number
  madeAt?: number
  reversed: number
  items?: SettlementItemRow[]
}

/** A supplier's payments, newest first; start/end are Unix seconds and the
 *  answer is one page ({ list, count }) with the window's net total (sumUsd,
 *  all filtered rows, reversals deducted). */
export function listSettlements(id: number, params?: Record<string, unknown>) {
  return request<ApiResponse<PageResult<SettlementRow> & { sumUsd?: number }>>(
    { url: `/api/v1/nasub/users/${id}/settlements`, method: 'get', params }
  )
}

/** 按批次标识或渠道类别查询未结算账单，合计覆盖全部筛选行。 */
export function listSettleItems(id: number, params?: {
  label?: string; type?: number; pageIndex?: number; pageSize?: number
}) {
  return request<ApiResponse<SettleBillsResp>>({ url: `/api/v1/nasub/users/${id}/settle-items`, method: 'get', params })
}

/** 一张账单的渠道消耗明细（登记结账弹窗点账单日展开；已结算账单同样可查）。 */
export function listSettleBillChannels(id: number, billId: number) {
  return request<ApiResponse<SettleBillChannelRow[]>>(
    { url: `/api/v1/nasub/users/${id}/settle-items/${billId}/channels`, method: 'get' }
  )
}

// ---- 渠道 ----

export interface ChannelPlacementView {
  state: string
  pool_id?: number
  pool_name?: string
  error?: string
  newapi_channel_id?: number
  state_at?: number
  stale?: boolean
}

export interface ChannelTaxonomy {
  category_code?: string
  category_name?: string
  category_display_name?: string
  platform_id?: number
  platform_code?: string
  platform_name?: string
}

export interface ChannelKeyFormat {
  code: string
  name: string
  display_name?: string
}

export interface ChannelItem extends ChannelTaxonomy {
  supplier_id?: number
  supplier_name?: string
  sub_account_id?: number
  sub_account_name?: string
  channel_group_id?: number
  channel_group_ids?: number[]
  channel_group_name?: string
  cost_price?: number
  admin_tag?: string
  priority_boost?: boolean
  cost_priority?: number | null
  settlement_note?: string
  aws_verified_models_by_bucket?: Partial<Record<AwsRegionBucket['code'], string[]>>
  model_scope?: 'all' | 'selected'
  selected_models?: string[]
  id: number
  deployment_regions?: string[]
  masked_key?: string
  batch_remark?: string
  period_used_dollar?: number
  label: string
  newapi_channel_id: number
  pool_id: number
  pool_name: string
  template_id?: number
  template_name: string
  /** 生效折扣（通过的类型折扣申请 > 类型默认折扣 > 1，只读展示）。 */
  settle_rate: number
  /** 类型默认折扣（折扣模板页配置的兜底价）。 */
  type_rate: number
  name: string
  type: number
  status: number
  models: string
  group: string
  used_quota: number
  /** UsedQuota 换算的美元（÷主站点 quota_per_unit），列表接口下发。 */
  used_dollar?: number
  /** 远端行字段：调度与连通性（详情弹窗/状态列用）。 */
  priority?: number
  weight?: number
  test_time?: number
  /** 远端回填的杂项 JSON（status_reason 状态原因、supplier_publication 上架状态在其中）。 */
  other_info?: string
  response_time: number
  created_time: number
  exists: boolean
  deleted_at?: number
  owner?: { user_id: number; username: string; admin_id: number; admin_username: string }
  push_state: string
  placements: ChannelPlacementView[]
  status_pending?: boolean
  /** 所属站点为登录凭据接入：禁用/删除会被远端平台拒绝（动态下发）。 */
  platform_managed?: boolean
  /** spec 冻结的类型附加配置（修改弹窗回填用；供应商端不含 base_url 与
   *  模板基线字段——映射/覆盖/标签是管理员配置不回显）。编辑表单只消费
   *  other/settings/openai_organization/base_url 四个动态字段。 */
  edit_extra?: {
    other?: string
    settings?: string
    openai_organization?: string
    base_url?: string
    model_mapping?: string
    status_code_mapping?: string
    header_override?: string
    param_override?: string
    tag?: string
    /** 远端行口径 0/1；null = 未设置。管理员回填用。 */
    auto_ban?: number | null
  }
  /** spec 冻结的密钥模式与聚合策略（表格配置详情展示；非机密）。 */
  spec_mode?: string
  spec_multi_key_mode?: string
  /** spec 冻结的分组（表格配置详情展示）。 */
  spec_group?: string
  /** spec 冻结的出口代理与 RPM（修改弹窗回填；owner 可见可改）。 */
  edit_setting?: { proxy?: string; rpm_limit?: number; rpm_ramp_minutes?: number }
  /** 所属上传主表行 id（0/缺省 = 老路径无批次）。 */
  supply_id?: number
  /** 上号冻结的模型清单（请求模型 ∩ 命中模板模型的交集）：写入一次，
   *  编辑/同步都不改——「上传了哪些模型」的权威口径。存量行可能为空
   *  （后端已回退 spec.models）。 */
  uploaded_models?: string
  /** 最近一次同步落库的模型现值（merged 口径，spec 优先）；空 = 从未同步。 */
  synced_models?: string
  /** 批次主表的修改弹窗回填配置（提交表单原样：模型清单/模型映射/出口
   *  代理/RPM；密钥不落库所以没有密钥）。模型映射 · RPM · 代理 的预填
   *  优先取它，spec 冻结值兜底。 */
  supply_config?: {
    models: string
    model_mapping: string
    proxy?: string
    rpm_limit: number
    rpm_ramp_minutes: number
  } | null
  other?: string
  settings?: string
  openai_organization?: string
  base_url?: string
  /** 多密钥渠道的按 key 禁用原因（key 索引 → 报错，远端同步而来）。 */
  channel_info?: { multi_key_size?: number; multi_key_disabled_reason?: Record<string, string> }
}

export interface ChannelTypeView {
  type: number
  template_id: number
  template_name: string
  /** Admin side only: the template's upstream address never reaches suppliers. */
  base_url?: string
  models: string
  pool_id: number
  /** Remote routing group(s) on the destination New API instance. */
  group: string
  /** 模板冻结的调度参数（上号时随模板下发；方案芯片悬浮展示）。 */
  priority?: number
  weight?: number
  /** 模板已提供的区域/版本（extra.other，非机密）：供应商据此可免填
   *  Vertex 部署地区（自己填的值仍会覆盖模板），「填入默认值」按钮同源。 */
  other?: string
  /** 模板的模型映射基线（extra.model_mapping，非机密）：高级选项预填可编辑。 */
  model_mapping?: string
  /** 模板的出口代理（解密后下发）：仅管理员侧（代上号表单预填）；供应商端
   *  不回传——运营方基础设施不下发，供应商代理框从零填自己的中继。 */
  proxy?: string
}

export interface UploadPlatform {
  id: number
  code: string
  name: string
  categories: {
    code: string
    name: string
    displayName?: string
    upload_supported: boolean
    channel_type?: number
    /** Enabled models in the category's configured order. Older servers omit this field. */
    models?: string[]
  }[]
}

/** 授权范围内最近一次渠道快照和后台同步基础间隔，单位均为秒。 */
export interface ChannelSnapshotTiming {
  last_snapshot_at?: number
  snapshot_interval_seconds?: number
}

/** 所选日期内的跨页消耗，仅忽略分类筛选。未发生消耗的分类可省略。 */
export interface CategorySpend {
  total_dollar: number
  by_category: Record<string, number>
}

/** 消耗汇总：当前过滤集（全部页，非仅本页）的消耗合计，结算口径。 */
export interface ChannelsUsageSummary extends ChannelSnapshotTiming {
  count: number
  used_dollar: number
  month_used_dollar?: number
  period_used_dollar?: number
  category_spend?: CategorySpend
  /** 汇总读失败：数字未知而非 0。 */
  stale?: boolean
}

/** 上传主表（批次）的子表汇总：主表的已用/已结/待结（美元），渠道列表按
 *  批次展示。已用 = 名下渠道（含软删）消耗实时汇总（快照口径，worker 至多
 *  落后一个刷新轮）；已结 = 主表落库列（结账动作回写，子表渠道只记消耗，
 *  不在渠道侧聚合）；待结 = 已用 − 已结（读时计算，负残差截 0）。 */
export interface SupplyRollup {
  id: number
  label: string
  type: number
  models: string
  key_count: number
  channels: number
  used: number
  settlement: number
  pending: number
}

/** 渠道列表页：useTable 只读 list/count，面板另读 usage（消耗汇总）与
 *  supplies（本页渠道挂的上传批次汇总）。 */
export interface ChannelsPage {
  admin_tags?: string[]
  list: ChannelItem[]
  count: number
  pageIndex?: number
  pageSize?: number
  usage?: ChannelsUsageSummary
  labels?: string[]
  supplies?: SupplyRollup[]
}

/** 一条子表渠道的同步问题（主表「同步错误」列，后端每渠道一条，封顶
 *  20 条，总数在 sync_error_count）。与同步链路同源：推送未收敛
 *  （push_state/error）、远端上架状态非 published（publication =
 *  supplier_publication 原样，config_invalid 等的文案复用渠道状态列那套）、
 *  站点自动禁用（auto_disabled + reason）。error 对供应商不下发。 */
export interface SupplySyncError {
  channel_id: number
  name: string
  push_state?: 'failed' | 'partial' | 'pushing'
  error?: string
  /** 系统自己的处置提示（创建失败 = 密钥未落库须重新提交）：供应商可见，
   *  与 error（站点原话，仅管理员）不同一条防线。 */
  hint?: string
  publication?: SupplierPublication
  auto_disabled?: boolean
  reason?: string
}

/** 上传主表（批次）行：一次上号提交的配置 + 子表渠道汇总（金额口径同
 *  SupplyRollup），管理端「渠道管理」页的主表视图。status 是批次意向
 *  状态（1 启用 / 2 停用）：先改主表，子表渠道由推送服务级联收敛。
 *  names 是子表渠道的实际名称（站点回传的推送名）。group_id/multi_key_mode/
 *  proxy、rpm_* 系列、extra 是修改弹窗的回填源（提交时表单原样；密钥不落库没有
 *  回填，extra 对供应商剥 base_url）。 */
export interface SupplyRow extends SupplyRollup, ChannelTaxonomy {
  remark?: string
  current_key_count?: number
  period_used_dollar?: number
  latest_upload?: { submitted: number; added: number; skipped: number; failed: number }
  names: string[]
  group_id?: number
  mode: string
  multi_key_mode?: string
  proxy?: string
  rpm_limit?: number
  rpm_ramp_minutes?: number
  extra?: Record<string, unknown>
  status: number
  /** 子表渠道按状态计数（不含软删；键为状态号 1 启用 / 2 停用 / 3 自动禁用，
   *  JSON 里是字符串键）。后端汇总失败时缺省。 */
  status_counts?: Record<string, number>
  /** 子表渠道的同步问题汇总（同步错误列）：有问题的渠道每渠道一条，
   *  后端封顶 20 条；无问题批次缺省（显示 —）。 */
  sync_errors?: SupplySyncError[]
  /** 未封顶的问题渠道总数：标签计数读它，缺省回退 sync_errors.length。 */
  sync_error_count?: number
  created_time: number
  owner?: { user_id: number; username: string; admin_id: number; admin_username: string }
}

export interface SupplyGroupSummary extends ChannelSnapshotTiming {
  channel_count: number
  total_used_dollar: number
  month_used_dollar: number
  period_used_dollar?: number
  category_spend?: CategorySpend
}

/** 上传批次列表。分组视图额外请求当前筛选范围跨页的渠道数与消耗汇总。 */
export function listSupplies(params?: Record<string, unknown>) {
  return request<ApiResponse<{ list: SupplyRow[]; count: number; pageIndex?: number; pageSize?: number; summary?: SupplyGroupSummary }>>({
    url: '/api/v1/nasub/supplies', method: 'get', params
  })
}

export function updateSupplyRemark(id: number, remark: string) {
  return request<ApiResponse<unknown>>({
    url: `/api/v1/nasub/supplies/${id}/remark`, method: 'put', data: { remark }
  })
}

/** 批次启停：主表意图先行（同事务级联子表渠道的 want_status 与投放脏
 *  标志），推送由 worker 收敛；返回受影响的渠道数。 */
export function setSupplyStatus(id: number, status: number) {
  return request<ApiResponse<{ channels: number }>>({
    url: `/api/v1/nasub/supplies/${id}/status`, method: 'post',
    data: { status }
  })
}

/** 失联渠道：批次 status、渠道 want_status 与远端实际（快照）未收敛的
 *  渠道——推送收敛管道的对账页，一切正常时为空。 */
export interface LostChannel {
  id: number
  name: string
  label: string
  supply_id: number
  supply_label: string
  supply_status: number
  want_status: number
  remote_status: number
  push_state: string
  pool_names: string
  attempts: number
  last_error: string
  updated_time: number
  /** 失联来源：push_pending / external / auto_disabled / batch_diverged / unknown */
  lost_source: string
  external_by?: string
  external_what?: string
  external_at?: number
}

export function listLostSync() {
  return request<ApiResponse<{ list: LostChannel[]; count: number; truncated?: boolean }>>({
    url: '/api/v1/nasub/channels/lost-sync', method: 'get'
  })
}

/** 采纳站点现状（失联渠道页「以站点为准」）：want 改为远端快照实值，状态旗与外部归因清空。 */
export function adoptRemoteChannel(id: number) {
  return request<ApiResponse<null>>({
    url: `/api/v1/nasub/channels/${id}/adopt-remote`, method: 'post'
  })
}

/** 以本系统为准（失联渠道页）：want 不动，投放重新置脏，worker 把站点拉回意图。 */
export function reassertChannelStatus(id: number) {
  return request<ApiResponse<null>>({
    url: `/api/v1/nasub/channels/${id}/reassert`, method: 'post'
  })
}

/** 全量复刻任务台账：一次性批量回读全部站点的渠道实况，同一时刻一个任务。 */
export interface ResyncJob {
  id: number
  state: 'running' | 'done' | 'failed'
  pools: number
  pages: number
  done_pages: number
  failed_pages: number
  skipped_pages: number
  refreshed: number
  error: string
  /** 本轮清点出的站点孤儿明细（[{pool_id,id,name}] 的 JSON 串，空 = 无）。 */
  orphans?: string
  orphan_count?: number
  requested_by_name: string
  started_at: number
  finished_at: number
}

/** 触发全量复刻（仅全部数据管理员；进行中返回 409）。 */
export function startResync() {
  return request<ApiResponse<{ job: ResyncJob }>>({
    url: '/api/v1/nasub/channels/resync', method: 'post'
  })
}

/** 最近一次全量复刻的台账（无任务时 job 为 null）。 */
export function getResyncStatus() {
  return request<ApiResponse<{ job: ResyncJob | null }>>({
    url: '/api/v1/nasub/channels/resync', method: 'get'
  })
}

/** 渠道列表（服务端分页，活动渠道一页）。 */
export function listChannels(params?: Record<string, unknown>) {
  return request<ApiResponse<ChannelsPage>>({ url: '/api/v1/nasub/channels', method: 'get', params })
}

export function listChannelKeyFormats() {
  return request<ApiResponse<{ formats: ChannelKeyFormat[] }>>({
    url: '/api/v1/nasub/channels', method: 'get', params: { key_formats: 1 }
  })
}

/** 匹配上号的逐命中回执：每个「请求模型 ∩ 模板模型 ≠ ∅」的模板一条——
 *  命中即已同步推送落库（channel_id/newapi_channel_id），失败带原因
 *  （定型失败/站点不可用/推送失败），兄弟命中互不影响。 */
export interface ChannelMatchOutcome {
  key_index?: number
  aws_bucket?: AwsRegionBucket['code']
  aws_region?: string
  template_id: number
  template_name: string
  pool_id: number
  /** 本次推送的模型 = 请求模型 ∩ 模板清单（模板顺序） */
  models: string
  ok: boolean
  channel_id?: number
  newapi_channel_id?: number
  msg?: string
}

/** 上号（按实例模板、分类与模型匹配）：校验后在请求内同步推送并落库，返回本地 id、
 *  批次行 supply_id（主表）与逐命中回执 matches；标识留空时后端自动生成
 *  （label 回显）。单模板上号（传 template_id）已下线，后端直接 400。
 *  replayed=true：本次是同 request_id 的重复提交（重试），没有新建渠道，
 *  ids/label 是原批次的、matches 缺省——调用方如实提示，别当成提交了 0 个。 */
export interface ChannelUploadReceipt {
  ids: number[]
  label?: string
  supply_id?: number
  matches?: ChannelMatchOutcome[]
  replayed?: boolean
  deduped?: number
}

export function addChannel(data: Record<string, unknown>) {
  return request<ApiResponse<ChannelUploadReceipt>>({
    url: '/api/v1/nasub/channels', method: 'post', data,
    // AWS admission can spend 40s choosing regions before the channel is pushed.
    ...(data.mode === 'batch' || data.mode === 'multi_to_single' ? { timeout: 300000 }
      : data.type === 33 && data.key_mode !== 'claude_proxy' ? { timeout: 100000 } : {})
  })
}

export interface ChannelUploadTask {
  request_id: string
  status: 'pending' | 'running' | 'succeeded' | 'failed'
  submitted_at: string
  category_code: string
  label: string
  channel_names?: string[]
  key_count: number
  result?: ChannelUploadReceipt
  error?: string
  error_code?: number
  precheck_failed?: boolean
  retryable?: boolean
}

export function startUploadTask(data: Record<string, unknown>) {
  return request<ApiResponse<ChannelUploadTask>>({
    url: '/api/v1/nasub/channels', method: 'post', params: { async: 1 }, data, inlineErrors: true
  })
}

export function getUploadTask(requestId: string) {
  return request<ApiResponse<ChannelUploadTask>>({
    url: '/api/v1/nasub/channels', method: 'post', params: { upload_task: requestId }, inlineErrors: true
  })
}

export function listUploadTasks() {
  return request<ApiResponse<ChannelUploadTask[]>>({
    url: '/api/v1/nasub/channels', method: 'post', params: { upload_tasks: 1 }, inlineErrors: true
  })
}

/** Test options as new-api's channel test takes them; all optional. */
export interface ChannelTestOptions {
  model?: string
  endpoint_type?: string
  stream?: boolean
}

export function testChannel(id: number, poolId?: number, data?: ChannelTestOptions) {
  return request<ApiResponse<{ success: boolean; message: string; time: number }>>({
    url: `/api/v1/nasub/channels/${id}/test`, method: 'post', params: poolId ? { pool_id: poolId } : undefined, data,
    // a live upstream test runs to 90s server-side; the global 10s would cut it off
    timeout: 100000
  })
}

export interface ChannelDirectTestResult {
  model: string
  status: 'success' | 'failed' | 'unavailable'
  ok: boolean
  secs: number
  msg?: string
}

export function testChannelDirect(id: number, model: string, content: string, signal?: AbortSignal) {
  return request<ApiResponse<{ results: ChannelDirectTestResult[] }>>({
    url: `/api/v1/nasub/channels/${id}/test-direct`,
    method: 'post',
    data: { mode: 'channel', model, content },
    signal,
    timeout: 100000,
    inlineErrors: true
  })
}

export function setChannelStatus(id: number, status: number) {
  return request<ApiResponse<{ pending_pools?: number[] }>>({
    url: '/api/v1/nasub/channels/' + id + '/status', method: 'post', data: { status }
  })
}

/** 修改渠道：key 留空保持各站点现有密钥（系统不保存密钥，新密钥随保存
 *  推送到全部投放站点）；models 为可用模型范围补丁（缺省不动，
 *  送出即经服务端 pickModels 校验替换，随修改同步全部投放站点）；extra
 *  只带编辑表单管理的键（管理员带
 *  全量基线键：出现的替换/空串清空，缺的保留）。
 *  供应商的 extra 只含动态字段，基线由服务端强制保留。
 *  relay = 出口代理/RPM（服务端组合进渠道 setting；与 extra 同为 patch：
 *  字段出现才改，显式空清除——表单恒回填现值，保存即无副作用）。 */
export function setChannelKey(
  id: number,
  key: string,
  extra: Record<string, unknown> | undefined,
  opts?: { models?: string; proxy?: string; rpm_limit?: number; rpm_ramp_minutes?: number }
) {
  return request<ApiResponse<{ pending_pools?: number[] } | null>>({
    url: `/api/v1/nasub/channels/${id}/key`, method: 'put',
    data: {
      key, extra,
      models: opts?.models,
      proxy: opts?.proxy,
      rpm_limit: opts?.rpm_limit,
      rpm_ramp_minutes: opts?.rpm_ramp_minutes
    }
  })
}

export function listChannelTypes(purpose?: 'upload') {
  return request<ApiResponse<ChannelTypeView[]>>({
    url: '/api/v1/nasub/channel-types', method: 'get', params: purpose ? { purpose } : undefined
  })
}

export function listUploadPlatforms() {
  return request<ApiResponse<UploadPlatform[]>>({
    url: '/api/v1/nasub/channel-types', method: 'get', params: { purpose: 'upload-platforms' }
  })
}

/** 站点下拉项（pool-names 接口）：id/name 即选择器所需，enabled 供提示。 */
export interface PoolName {
  id: number
  name: string
  accept_new: boolean
  enabled?: boolean
}

export function listPoolNames() {
  return request<ApiResponse<PoolName[]>>(
    { url: '/api/v1/nasub/pool-names', method: 'get' }
  )
}

// ---- 结账 / 审计 ----

/**
 * Download one supplier's period statement as CSV: the route sits behind the
 * JWT middleware, and window.open cannot carry the Authorization header, so
 * this fetches with the same header the shared client sends and hands back
 * the blob for the caller to save.
 */
export async function downloadStatement(id: number, params: { start: number; end: number }): Promise<Blob> {
  const headers: Record<string, string> = {}
  if (useUserStore().token) {
    headers.Authorization = 'Bearer ' + getToken()
  }
  const res = await axios.get(process.env.VUE_APP_BASE_API + `/api/v1/nasub/users/${id}/statement`, {
    params, responseType: 'blob', headers
  })
  const blob = res.data as Blob
  if (blob.type && !blob.type.includes('csv')) {
    const text = await blob.text()
    let msg = text
    try {
      msg = (JSON.parse(text) as { msg?: string }).msg || text
    } catch {
      // not a JSON envelope; the raw text is the message
    }
    throw new Error(msg)
  }
  return blob
}

// ---- 操作日志（后台） ----

/** One operation-log row (backend audit.Row): who did what to which data. */
export interface AuditLogRow {
  id: number
  actor_id: number
  actor_name: string
  /** 动作名（channel.create / pool.test / http.post…）。 */
  action: string
  /** 目标类型（channel/pool/…；http 降级行记 route）。 */
  target: string
  target_id: string
  success: boolean
  /** 附加信息：http_method/http_route/http_status/query/ip/latency_ms + 业务字段。 */
  detail: Record<string, unknown> | null
  /** 仅用于解释缺少请求快照的记录，与写入时的 detail 分开显示。 */
  current_role?: string
  /** 自定义角色的名称，按记录中的角色标识符查找。 */
  role_name?: string
  reference_method?: string
  reference_route?: string
  created_at: string
}

/** 操作日志: server-paged, all filters optional（后端 audit.Page）。 */
export function listAuditLogs(params: Record<string, unknown>) {
  return request<ApiResponse<PageResult<AuditLogRow>>>(
    { url: '/api/v1/nasub/auditlogs', method: 'get', params }
  )
}

// ---- 可选模型（按供应商类型） ----

/** One supplier type's selectable-model whitelist row; models/disabled are comma-joined. */
export interface TypeModelsItem {
  channelType: number
  displayName?: string
  models: string
  /** 停用中的模型（models 的子集）：清单不删除，停用即退出可选范围。 */
  disabled: string
}

/** Additional provider category configured by its official upload code. */
export interface CategoryModelItem {
  code: string
  name: string
  models: string
  disabled: string
}

export type ConfigurableModelItem = TypeModelsItem | CategoryModelItem

/** 已配置的类型清单（未配置的类型不在列表中 = 不限制）。 */
export function listTypeModels() {
  return request<ApiResponse<TypeModelsItem[]>>({ url: '/api/v1/nasub/type-models', method: 'get' })
}

export function listConfigurableModels() {
  return request<ApiResponse<ConfigurableModelItem[]>>({
    url: '/api/v1/nasub/type-models', method: 'get', params: { includeCategories: true }
  })
}

/** 保存一个类型的模型全量清单与停用名单（不提供删除）。 */
export function saveTypeModels(channelType: number | string, data: { models: string; disabled: string }) {
  return request<ApiResponse<TypeModelsItem | null>>({
    url: `/api/v1/nasub/type-models/${encodeURIComponent(channelType)}`, method: 'put', data
  })
}

export interface AwsRegionBucket {
  code: 'us' | 'eu' | 'global'
  enabled: boolean
  regions: string[]
}

interface AwsRegionSettings {
  buckets: AwsRegionBucket[]
}

const awsRegionsUrl = '/api/v1/nasub/aws-regions'

export function getAwsRegions() {
  return request<ApiResponse<AwsRegionSettings>>({ url: awsRegionsUrl, method: 'get' })
}

export function updateAwsRegions(data: AwsRegionSettings) {
  return request<ApiResponse<AwsRegionSettings>>({ url: awsRegionsUrl, method: 'put', data })
}

export interface AddressRules {
  code: 'aws_bedrock' | 'azure_gpt'
  patterns: string[]
}

const addressRulesUrl = '/api/v1/nasub/base-url-allowlist'

export function getAddressRules() {
  return request<ApiResponse<{ categories: AddressRules[] }>>({ url: addressRulesUrl, method: 'get' })
}

export function updateAddressRules(code: AddressRules['code'], patterns: string[]) {
  return request<ApiResponse<AddressRules>>({ url: `${addressRulesUrl}/${code}`, method: 'put', data: { patterns }})
}

export interface AwsRedirectBucket {
  code: AwsRegionBucket['code']
  mappings: Record<string, string>
}

interface AwsModelRedirects { buckets: AwsRedirectBucket[] }
const awsRedirectsUrl = '/api/v1/nasub/aws-model-redirects'

export function getAwsRedirects() {
  return request<ApiResponse<AwsModelRedirects>>({ url: awsRedirectsUrl, method: 'get' })
}

export function updateAwsRedirects(buckets: AwsRedirectBucket[]) {
  return request<ApiResponse<AwsModelRedirects>>({ url: awsRedirectsUrl, method: 'put', data: { buckets }})
}

export interface ModelMappingPair {
  model: string
  upstreamModel: string
}

export interface CategoryModelMappingItem {
  categoryCode: string
  mappings: ModelMappingPair[]
}

const categoryModelMappingsUrl = '/api/v1/nasub/category-model-mappings'

export function listCategoryModelMappings() {
  return request<ApiResponse<CategoryModelMappingItem[]>>({ url: categoryModelMappingsUrl, method: 'get' })
}

export function saveCategoryModelMappings(categoryCode: string, mappings: ModelMappingPair[]) {
  return request<ApiResponse<CategoryModelMappingItem>>({
    url: `${categoryModelMappingsUrl}/${encodeURIComponent(categoryCode)}`, method: 'put', data: { mappings }
  })
}

export interface ModelPlatformItem {
  id: number
  name: string
  code: string
  enabled: boolean
  categoryCodes: string[]
}

type ModelPlatformInput = Pick<ModelPlatformItem, 'name' | 'categoryCodes'> & { code?: string }
const modelPlatformsUrl = '/api/v1/nasub/model-platforms'

export function listModelPlatforms() {
  return request<ApiResponse<ModelPlatformItem[]>>({ url: modelPlatformsUrl, method: 'get' })
}

export function createModelPlatform(data: ModelPlatformInput) {
  return request<ApiResponse<ModelPlatformItem>>({ url: modelPlatformsUrl, method: 'post', data })
}

export function updateModelPlatform(id: number, data: ModelPlatformInput) {
  return request<ApiResponse<ModelPlatformItem>>({ url: `${modelPlatformsUrl}/${id}`, method: 'put', data })
}

export function createPlatformCategory(id: number, data: { name: string; code: string }) {
  return request<ApiResponse<ModelPlatformItem>>({ url: `${modelPlatformsUrl}/${id}/categories`, method: 'post', data })
}

export function renameModelCategory(code: string, name: string) {
  return request<ApiResponse<null>>({
    url: `/api/v1/nasub/model-categories/${encodeURIComponent(code)}`, method: 'patch', data: { name }
  })
}

export function removePlatformCategory(id: number, code: string) {
  return request<ApiResponse<ModelPlatformItem>>({
    url: `${modelPlatformsUrl}/${id}/categories/${encodeURIComponent(code)}`, method: 'delete'
  })
}

export function updateModelPlatformStatus(id: number, enabled: boolean) {
  return request<ApiResponse<ModelPlatformItem>>({ url: `${modelPlatformsUrl}/${id}/status`, method: 'put', data: { enabled }})
}

export function deleteModelPlatform(id: number) {
  return request<ApiResponse<unknown>>({ url: `${modelPlatformsUrl}/${id}`, method: 'delete' })
}

// ---- 平台数据看板（首页，缓存数据包） ----

/** 一个小时×模型的消耗切片：分布图的堆叠单元，金额按站点额度单位换算成美元。 */
export interface BoardModelHour {
  hour: number
  model: string
  count: number
  tokens: number
  quota_usd: number
}

/** 一个站点的看板切片：24h 指标卡数字 + 实时 rpm/tpm + 分布序列（小时 24h /
 *  日历天 29 天，周粒度由前端从天序列再聚合）。up=false 的站点是拉取失败的；
 *  stale=true 表示保留的是上一轮旧值。 */
export interface BoardSite {
  pool_id: number
  name: string
  up: boolean
  stale: boolean
  requests: number
  tokens: number
  quota_usd: number
  rpm: number
  tpm: number
  online_accounts: number
  series: BoardModelHour[]
  daily: BoardModelHour[]
}

/** 全平台（在线站点）合计，服务端已算好。 */
export interface BoardTotals {
  requests: number
  tokens: number
  quota_usd: number
  rpm: number
  tpm: number
  online_accounts: number
}

/** worker 维护的缓存数据包；generated_at 是内容版本——只在数据变化时移动。 */
export interface BoardPackage {
  generated_at: number
  window_hours: number
  sites: BoardSite[]
  totals: BoardTotals
}

export interface BoardEnvelope {
  generated_at: number
  unchanged: boolean
  /** 服务端按缓存行心跳判断的写入侧存活状态（时钟以服务端为准，不受客户端时差影响）。 */
  worker_stale: boolean
  package: BoardPackage | null
}

/** 读看板缓存包：version 与服务端 generated_at 相同则只回 unchanged（不带载荷）。 */
export function getBoard(version?: number) {
  return request<ApiResponse<BoardEnvelope>>({
    url: '/api/v1/nasub/board', method: 'get', params: version ? { version } : undefined
  })
}

// ---- 代理池（供货管理：出口代理集中管理 + 后台心跳保状态） ----

/** 代理池一行：协议 http/https/socks5/socks5h（与出口代理机制同规则）。
 *  凭据不回显——hasAuth 只标记有无；status 由后台心跳维护（0 未检测 /
 *  1 可用 / 2 不可用），页面只读，lastCheckAt 为 0 表示从未检测。 */
export interface ProxyPoolItem {
  id: number
  label: string
  scheme: string
  host: string
  hasAuth: boolean
  status: number
  latencyMs: number
  failCount: number
  lastCheckAt: number
  lastError: string
  createBy: number
  createdAt: number
}

/** 批量入库的一条代理：前端把「备注输入框 + 多行地址」解析成结构（备注
 *  对整批复用），后端再校验并按 host:port 去重。 */
export interface ProxyPoolAddItem {
  label?: string
  url: string
}

/** 入库结果：added 条落库；skipped 逐条带原因（格式非法 / 本批重复 / 已在池中）。 */
export interface ProxyPoolAddResult {
  added: number
  skipped: { url: string; reason: string }[]
}

/** 代理池列表（服务端分页）；status 过滤取 alive / dead / unknown。 */
export function listProxyPool(params?: Record<string, unknown>) {
  return request<ApiResponse<{ list: ProxyPoolItem[]; count: number; pageIndex?: number; pageSize?: number }>>({
    url: '/api/v1/nasub/proxy-pool', method: 'get', params
  })
}

/** 批量入库：逐条校验 + 去重，成功后服务端唤醒心跳立即探测。 */
export function addProxyPool(items: ProxyPoolAddItem[]) {
  return request<ApiResponse<ProxyPoolAddResult>>({
    url: '/api/v1/nasub/proxy-pool', method: 'post',
    data: { items }
  })
}

/** 删除一条代理（硬删，审计留档）。引用它的渠道立即迁到池内可用代理
 *  （删除即更换，与心跳判死同一机制），返回迁移条数；池内没有可用替补
 *  时引用渠道的代理重置为空（改为直连），返回清空条数。 */
export function deleteProxyPool(id: number) {
  return request<ApiResponse<{ migrated: number; cleared: number }>>({
    url: `/api/v1/nasub/proxy-pool/${id}`, method: 'delete'
  })
}
