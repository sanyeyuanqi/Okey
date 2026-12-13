<template>
  <div class="board-panel">
    <header class="board-overview surface">
      <div class="board-toolbar">
        <el-select v-model="selected" class="site-select" :aria-label="t('dashboard.board.site')">
          <template #prefix><el-icon><Location /></el-icon></template>
          <el-option :label="t('dashboard.board.allSites')" :value="0" />
          <el-option
            v-for="s in pkg?.sites ?? []"
            :key="s.pool_id"
            :label="siteLabel(s)"
            :value="s.pool_id"
          >
            <span class="site-option">
              <span class="dot" :class="{ up: s.up }" />
              {{ siteLabel(s) }}
            </span>
          </el-option>
        </el-select>
        <span v-if="syncText" class="sync" :class="syncTone">{{ syncText }}</span>
        <el-button
          class="refresh-button"
          :icon="Refresh"
          :title="t('dashboard.board.refresh')"
          :aria-label="t('dashboard.board.refresh')"
          :loading="loading"
          @click="load(true)"
        />
      </div>

      <div v-if="view" class="board-summary">
        <article class="stat-card metric-spend">
          <div class="metric-heading">
            <span class="metric-icon"><el-icon><Coin /></el-icon></span>
            <h2>{{ t('dashboard.board.spend') }}</h2>
          </div>
          <strong class="metric-value">{{ formatUsd(view.quota_usd) }}</strong>
          <span class="metric-period">{{ t('dashboard.board.last24') }}</span>
        </article>

        <section class="operations" :aria-label="t('dashboard.board.operations')">
          <dl class="operations-list">
            <div v-for="card in operationMetrics" :key="card.key" class="stat-card operations-row">
              <dt class="metric-heading">
                <span class="metric-icon"><el-icon><component :is="card.icon" /></el-icon></span>
                {{ card.name }}
              </dt>
              <dd>
                <strong class="metric-value">{{ card.value }}</strong>
                <span class="metric-period">{{ card.sub }}</span>
              </dd>
            </div>
          </dl>
        </section>
      </div>
    </header>

    <section v-if="view" class="chart-card surface" :aria-label="t('dashboard.board.modelSpend')">
      <div class="chart-toggles">
        <div class="control-group">
          <el-radio-group v-model="granularity" size="small" :aria-label="t('dashboard.board.granularity')">
            <el-radio-button value="hour">{{ t('dashboard.board.granularityHour') }}</el-radio-button>
            <el-radio-button value="day">{{ t('dashboard.board.granularityDay') }}</el-radio-button>
            <el-radio-button value="week">{{ t('dashboard.board.granularityWeek') }}</el-radio-button>
          </el-radio-group>
          <el-select v-model="range" class="range-select" size="small" :aria-label="t('dashboard.board.timeRange')">
            <el-option v-for="v in rangePresets" :key="v" :label="rangeLabel(v)" :value="v" />
          </el-select>
        </div>
        <div class="control-group">
          <el-radio-group v-model="groupBy" size="small" :aria-label="t('dashboard.board.grouping')">
            <el-radio-button value="model">{{ t('dashboard.board.byModel') }}</el-radio-button>
            <el-radio-button value="vendor">{{ t('dashboard.board.byVendor') }}</el-radio-button>
          </el-radio-group>
          <el-radio-group v-model="chartType" size="small" :aria-label="t('dashboard.board.chartType')">
            <el-radio-button value="bar">{{ t('dashboard.board.bar') }}</el-radio-button>
            <el-radio-button value="area">{{ t('dashboard.board.area') }}</el-radio-button>
          </el-radio-group>
        </div>
      </div>
      <BoardChart
        v-if="chartRows.length"
        :rows="chartRows"
        :group-by="groupBy"
        :chart-type="chartType"
        :granularity="granularity"
        :window-hours="chartWindow"
      />
      <div v-else class="chart-empty">
        <span class="empty-icon" aria-hidden="true"><el-icon><DataAnalysis /></el-icon></span>
        <strong>{{ t('dashboard.board.chartEmpty') }}</strong>
        <span>{{ t('dashboard.board.chartEmptyHint') }}</span>
      </div>
    </section>
    <section v-else class="empty-card surface" role="status">
      <el-icon aria-hidden="true"><DataAnalysis /></el-icon>
      <span>{{ failed ? t('dashboard.board.unavailable') : t('dashboard.board.empty') }}</span>
    </section>
  </div>
</template>

<script setup lang="ts">
/**
 * 平台数据看板面板：读后台缓存数据包（worker 每轮整包重写，读接口永不
 * 触碰站点），前端 60s 轮询一次并带 version 短路——页面隐藏即暂停，回
 * 来即补拉。站点切换与时间轴切换都纯前端过滤聚合，不产生任何额外请求；
 * 高并发访问首页时站点侧负载为零。
 *
 * 时间轴对齐 new-api 数据看板：粒度 小时/天/周，切换粒度联动默认范围
 * （24 小时/7 天/29 天）；小时档可选 24/36/48 小时（裁到后端序列窗口），
 * 天/周档预设 7/14/29 天。
 */
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Coin, Odometer, Lightning, Refresh, DataAnalysis, Location
} from '@element-plus/icons-vue'
import { getBoard, type BoardModelHour, type BoardPackage, type BoardSite } from '@/api/nasub'
import { useVisiblePolling } from '@/composables/useVisiblePolling'
import { formatCompact, formatCount, formatUsd } from './format'
import {
  DAY_RANGE_PRESETS, DEFAULT_RANGE, HOUR_RANGE_PRESETS, clipHours, filterDays,
  foldWeeks, type TimeGranularity
} from './timeline'
import BoardChart from './BoardChart.vue'

defineOptions({ name: 'BoardPanel' })

const { t } = useI18n()

// 首页与站点同步统一 3 分钟一轮：后端 boardevery 默认 180s，前端取同一
// 节奏轮询。轮询带 version 短路，内容未变即 {unchanged:true} 空响应；
// 页面隐藏即暂停，回来后的下一跳自动补。写入侧是否存活由服务端
// worker_stale 判断（按缓存行心跳，时钟以服务端为准）；内容版本只在数据
// 变化时移动。同步文案据此分两态：版本动了是“数据更新于 …”，版本原地
// 是“数据无变化 · 最后变动 …”——静默是健康态，别让时间戳自己说话。
const POLL_MS = 180_000

const pkg = ref<BoardPackage | null>(null)
const version = ref(0)
// 最近一次成功加载里版本是否原地没动（轮询短路或整包内容相同）：文案据此
// 区分“刚有更新”与“链路确认过无变化”，后者正是容易被读成“数据停更”的状态。
const quiet = ref(false)
const workerStale = ref(false)
const loading = ref(false)
const failed = ref(false)
const selected = ref(0)
const groupBy = ref<'model' | 'vendor'>('model')
const chartType = ref<'bar' | 'area'>('bar')
const granularity = ref<TimeGranularity>('hour')
// 范围值的单位随粒度：小时档是小时（24/36/48），天/周档是天（7/14/29）。
// 初值取自初始粒度——联动 watch 只在切换时触发，首帧不算。
const range = ref<number>(DEFAULT_RANGE[granularity.value])

/** 切粒度联动默认范围（new-api 的 TIME_RANGE_BY_GRANULARITY 口径）。 */
watch(granularity, g => {
  range.value = DEFAULT_RANGE[g]
})

/** 当前档位的可选项与标签单位。 */
const rangePresets = computed(() =>
  granularity.value === 'hour' ? HOUR_RANGE_PRESETS : DAY_RANGE_PRESETS)

function rangeLabel(v: number): string {
  return granularity.value === 'hour'
    ? t('dashboard.board.rangeHours', { h: v })
    : t('dashboard.board.rangeDays', { d: v })
}

/** 当前视图：所有站点用服务端合计，单站点用该站行；序列按选择拼接。
 *  sites 容忍 null（旧缓存包或空轮次）。 */
const view = computed(() => {
  const p = pkg.value
  const sites = p?.sites ?? []
  if (!p || !sites.length) return null
  if (selected.value === 0) {
    return {
      name: t('dashboard.board.allSites'),
      ...p.totals,
      series: sites.flatMap(s => s.series),
      daily: sites.flatMap(s => s.daily ?? [])
    }
  }
  const site = sites.find(s => s.pool_id === selected.value)
  return site ? { ...site, daily: site.daily ?? [] } : null
})

/** 后端小时序列的窗口（近 N 小时；旧缓存包按 24 兜底）。小时档位选得再
 *  大也只能裁到这个窗口——后端没升级时选 36/48 自动回落到 24。 */
const maxHourWindow = computed(() => pkg.value?.window_hours ?? 24)

/** 图表的小时窗口：所选小时档位裁到后端序列窗口内。 */
const chartWindow = computed(() => Math.min(range.value, maxHourWindow.value))

/** 图表数据按所选粒度/范围从缓存包里裁剪聚合——不发任何请求。小时序列
 *  先裁进所选小时窗口：停摆站保留的旧序列带着几天前的小时桶，会串味。 */
const chartRows = computed<BoardModelHour[]>(() => {
  const v = view.value
  if (!v) return []
  if (granularity.value === 'hour') return clipHours(v.series, chartWindow.value)
  const days = filterDays(v.daily, range.value)
  return granularity.value === 'week' ? foldWeeks(v.daily, range.value) : days
})

const operationMetrics = computed(() => {
  const v = view.value
  if (!v) return []
  return [
    { key: 'rpm', icon: Odometer, name: t('dashboard.board.rpm'), value: formatCount(v.rpm), sub: t('dashboard.board.rpmDesc') },
    { key: 'tpm', icon: Lightning, name: t('dashboard.board.tpm'), value: formatCompact(v.tpm), sub: t('dashboard.board.tpmDesc') }
  ]
})

/** 写入侧心跳超龄（服务端判断并随响应下发）：内容版本不随轮次移动后，
 *  “没有新包”不再等于“链路停了”——静默是健康态，心跳停了才是。 */
const isStale = computed(() => workerStale.value && !failed.value)

const syncTone = computed(() =>
  (failed.value ? 'failed' : isStale.value ? 'stale' : ''))

const syncText = computed(() => {
  if (!version.value) return ''
  if (failed.value) return t('dashboard.board.backendUnreachable')
  if (isStale.value) return t('dashboard.board.syncStale')
  const at = new Date(version.value * 1000)
  const p = (v: number) => String(v).padStart(2, '0')
  const hhmmss = `${p(at.getHours())}:${p(at.getMinutes())}:${p(at.getSeconds())}`
  return quiet.value
    ? `${t('dashboard.board.syncedQuiet')} ${hhmmss}`
    : `${t('dashboard.board.syncedAt')} ${hhmmss}`
})

function siteLabel(s: BoardSite): string {
  return s.up ? s.name : `${s.name} · ${t('dashboard.board.offline')}`
}

/** force=true 不带 version——手动刷新一定拿整包；轮询带 version，未变即短
 *  路（服务端只回 generated_at 与 worker_stale），高并发轮询的响应体接近
 *  于零。 */
async function load(force = false) {
  loading.value = true
  const before = version.value
  try {
    const res = await getBoard(force ? undefined : version.value || undefined)
    const env = res.data
    if (env.package) {
      pkg.value = env.package
    }
    workerStale.value = !!env.worker_stale
    version.value = env.generated_at
    // 版本原地没动 = 这一轮（含手动刷新的整包）向服务端确认过内容无变化。
    // 比较的是版本本身，不碰两端时钟，静默多久都不误判。
    quiet.value = before === env.generated_at
    failed.value = false
  } catch {
    // 拦截器已提示过一次；首页不重复弹错，仅在无数据时落空态。
    failed.value = true
  } finally {
    loading.value = false
  }
}

const poll = () => load(false)
// 首次进入、以及从 keep-alive 缓存回到首页，都整包重取（force）并带 loading：
// 离开了多久没数，带 version 短路的轻量轮询留给定时节拍。
const reload = () => load(true)

// 轮询只在页面看得见时进行：页面隐藏跳过节拍、回到可见即补；首页在
// keep-alive 缓存里，离开时停，回来时重启一个定时器并重取一次。首挂为什么
// 走 mounted、缓存后的再进入为什么走 activated，写在 useVisiblePolling 里
// （真机实测：只挂 activated，首次进入首页不发请求；定时器不随 deactivated
// 停，每次回到首页叠一个，轮询请求随切换次数成倍增长）。
useVisiblePolling(POLL_MS, poll, reload)
onMounted(reload)
</script>

<style lang="scss" scoped>
.board-panel {
  --board-accent: var(--el-color-primary);
  --spend-accent: var(--el-color-success-dark-2);
  --board-tint: color-mix(in srgb, var(--board-accent) 8%, var(--ga-bg-container));
  --board-line: color-mix(in srgb, var(--board-accent) 9%, var(--ga-border-light));
  display: flex;
  flex-direction: column;
  gap: 16px;
  color: var(--ga-text-1);
}

html.dark .board-panel {
  --board-accent: color-mix(in srgb, var(--el-color-primary) 38%, white);
  --spend-accent: color-mix(in srgb, var(--el-color-success) 48%, white);
}

.chart-toggles, .board-toolbar, .control-group, .metric-heading,
.stat-card, .operations-row dd {
  display: flex;
  align-items: center;
}

.metric-heading h2, .operations-list, .operations-row dd { margin: 0; }

.metric-period, .chart-empty > span:last-child, .sync {
  color: var(--ga-text-2);
  font-size: 13px;
  line-height: 1.55;
}

.board-toolbar { min-width: 0; flex: 1 1 325px; }
.board-toolbar, .control-group { gap: 8px; }
.site-select { width: min(40%, 180px); min-width: 120px; }
.site-select :deep(.el-select__wrapper), .refresh-button { border-radius: 8px; }
.refresh-button { flex: none; width: 34px; padding: 0; }

.sync {
  display: inline-flex;
  align-items: baseline;
  gap: 7px;
  font-size: 12px;

  &::before {
    content: '';
    flex: none;
    height: 7px;
    width: 7px;
    border-radius: 50%;
    background: var(--el-color-success);
  }
  &.stale::before { background: var(--el-color-warning); }
  &.failed::before { background: var(--el-color-danger); }
}

.site-option { display: inline-flex; align-items: center; gap: 8px; }
.dot { width: 7px; height: 7px; border-radius: 50%; background: var(--ga-text-3); }
.dot.up { background: var(--el-color-success); }

.surface {
  min-width: 0;
  padding: clamp(16px, 1.6vw, 26px);
  border: 1px solid var(--board-line);
  border-radius: 16px;
  background: var(--ga-bg-container);
  box-shadow: var(--ga-shadow-sm);
}

.board-overview {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 16px;
}

.board-summary, .operations-list { display: flex; min-width: 0; }
.board-summary { flex: 3 1 max-content; }
.operations { flex: 2 1 max-content; min-width: 0; }
.stat-card { flex: 1 1 max-content; }
.stat-card, .operations-row dd {
  min-width: 0;
  gap: clamp(6px, .5vw, 10px);
}
.stat-card {
  border-inline-start: 1px solid var(--board-line);
  padding-inline: clamp(8px, .7vw, 16px) 6px;
}
.metric-heading { flex: none; gap: 6px; font-size: 14px; line-height: 1.4; font-weight: 600; }
.metric-heading h2 { font: inherit; }
.metric-period { font-size: 12px; }
.metric-icon, .empty-icon {
  display: inline-grid;
  place-items: center;
  flex: none;
  width: 34px;
  height: 34px;
  border-radius: 10px;
  color: var(--board-accent);
  background: var(--board-tint);
  font-size: 18px;
}

.metric-value {
  flex: none;
  white-space: nowrap;
  font-size: clamp(18px, 1.3vw, 24px);
  font-weight: 650;
  line-height: 1.17;
  font-variant-numeric: tabular-nums;
  letter-spacing: -.035em;
}

.metric-heading .metric-icon { width: 28px; height: 28px; border-radius: 8px; font-size: 16px; }
.metric-spend .metric-icon {
  color: var(--spend-accent);
  background: color-mix(in srgb, var(--spend-accent) 10%, var(--ga-bg-container));
}

.chart-card {
  display: flex;
  flex-direction: column;
  flex: 1;
}
.empty-card, .chart-empty { flex: 1 0 auto; }
.board-chart { flex: 1 0 255px; min-height: 255px; contain: size; }

.chart-toggles {
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  padding-block-end: 16px;
}
.control-group { flex-wrap: wrap; }
.range-select { width: 116px; }
.chart-toggles :deep(.el-radio-group) {
  display: inline-flex;
  flex-wrap: nowrap;
  padding: 3px;
  border-radius: 8px;
  background: var(--ga-bg-subtle);
  box-shadow: inset 0 0 0 1px var(--board-line);
}
.chart-toggles :deep(.el-radio-button .el-radio-button__inner) {
  padding: 5px 10px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: var(--ga-text-2);
  box-shadow: none;
}
.chart-toggles :deep(.el-radio-button.is-active .el-radio-button__inner) {
  color: var(--board-accent);
  background: var(--board-tint);
  box-shadow: 0 1px 3px rgb(16 39 56 / 16%);
  font-weight: 600;
}
.chart-toggles :deep(.el-radio-button__original-radio:focus-visible + .el-radio-button__inner) {
  outline: 2px solid var(--board-accent);
  outline-offset: -2px;
}
.range-select :deep(.el-select__wrapper) { min-height: 30px; border-radius: 7px; }

.chart-empty, .empty-card {
  display: grid;
  align-content: center;
  justify-items: center;
  gap: 5px;
  text-align: center;
}
.chart-empty {
  min-height: 190px;
  padding: 20px;
  border-radius: 10px;
  background: var(--ga-bg-subtle);
  border: 1px dashed var(--board-line);

  strong { font-size: 15px; }
}
.empty-icon { margin-bottom: 6px; width: 42px; height: 42px; font-size: 22px; }
.empty-card { min-height: 180px; gap: 10px; color: var(--ga-text-2); }

@container dashboard (max-width: 1020px) {
  .board-toolbar, .board-summary { flex-basis: 100%; }
  .board-summary {
    border-top: 1px solid var(--board-line);
    padding-block-start: 14px;
  }
  .metric-spend { padding-inline-start: 0; border-inline-start: 0; }
}

@container dashboard (max-width: 785px) {
  .board-summary, .operations-list { flex-direction: column; gap: 10px; }
  .stat-card { padding-inline: 0; border-inline-start: 0; }
  .metric-heading { flex-basis: min(7em, 30%); }
}

@container dashboard (max-width: 520px) {
  .board-panel { gap: 12px; }
  .chart-empty { min-height: 150px; }
}
</style>
