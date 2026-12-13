<template>
  <div ref="el" class="board-chart" />
</template>

<script setup lang="ts">
/**
 * 模型消耗分布图（echarts 按需动态加载——首页是首屏页面，图表库不进
 * 首屏包）。堆叠柱状图或面积图，按模型或按厂商聚合，与参考看板的经典
 * 模式一致。序列（y 轴）是美元消耗。时间轴粒度（小时/天/周）与轴标签
 * 格式对齐 new-api 的数据看板（formatChartTime）：小时 `MM-DD HH:00`、
 * 天 `MM-DD`、周 `MM-DD - MM-DD`。rows 由 BoardPanel 按所选粒度/范围备好
 * （空序列由面板直接渲染空态，不进本组件）；小时粒度下轴铺满所选窗口
 * （近 24/36/48 小时）的整点桶，缺口补零，不再只画有数据的桶。
 */
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { BoardModelHour } from '@/api/nasub'
import { isDarkScheme } from '@/utils/color-scheme'
import { formatAxisUsd, vendorOf } from './format'
import { axisLabel, hourSlots, type TimeGranularity } from './timeline'

const props = defineProps<{
  rows: BoardModelHour[]
  groupBy: 'model' | 'vendor'
  chartType: 'bar' | 'area'
  granularity: TimeGranularity
  windowHours: number
}>()

const el = ref<HTMLDivElement>()
const compact = ref(false)
let chart: {
  setOption(o: unknown, opts?: { replaceMerge?: string[] }): void
  resize(): void
  dispose(): void
} | null = null
let ro: ResizeObserver | null = null

onMounted(async() => {
  const echarts = await import('echarts/core')
  const { BarChart, LineChart } = await import('echarts/charts')
  const { GridComponent, TooltipComponent, LegendComponent } = await import('echarts/components')
  const { CanvasRenderer } = await import('echarts/renderers')
  echarts.use([BarChart, LineChart, GridComponent, TooltipComponent, LegendComponent, CanvasRenderer])
  if (!el.value) return
  compact.value = el.value.clientWidth <= 520
  chart = echarts.init(el.value)
  chart.setOption(buildOption(props))
  ro = new ResizeObserver(([entry]) => {
    compact.value = entry.contentRect.width <= 520
    chart?.resize()
  })
  ro.observe(el.value)
})

watch(() => [props.rows, props.groupBy, props.chartType, props.granularity, props.windowHours, isDarkScheme.value, compact.value], () => {
  chart?.setOption(buildOption(props), { replaceMerge: ['series'] })
})

onBeforeUnmount(() => {
  ro?.disconnect()
  chart?.dispose()
  chart = null
})

function buildOption({ rows, groupBy, chartType, granularity, windowHours }:
{
  rows: BoardModelHour[]; groupBy: 'model' | 'vendor'; chartType: 'bar' | 'area'; granularity: TimeGranularity; windowHours: number
}) {
  const hours = new Set<number>()
  const totals = new Map<string, number>()
  const amounts = new Map<string, Map<number, number>>()
  for (const row of rows) {
    const name = groupBy === 'vendor' ? vendorOf(row.model) : row.model
    hours.add(row.hour)
    totals.set(name, (totals.get(name) ?? 0) + row.quota_usd)
    let values = amounts.get(name)
    if (!values) {
      values = new Map<number, number>()
      amounts.set(name, values)
    }
    values.set(row.hour, (values.get(row.hour) ?? 0) + row.quota_usd)
  }
  // 小时粒度铺满整点桶（连续时间轴，缺口为零值）；天/周仍只画有数据的桶。
  const buckets = granularity === 'hour' && rows.length
    ? hourSlots(windowHours)
    : [...hours].sort((a, b) => a - b)
  const names = [...totals.entries()].sort((a, b) => b[1] - a[1]).map(([name]) => name)
  const dark = isDarkScheme.value
  const narrow = compact.value
  const text = dark ? '#b6c8d3' : '#50677a'
  const rule = dark ? '#324451' : '#dce6eb'
  const series = names.map(name => ({
    id: name,
    name,
    type: chartType === 'bar' ? 'bar' : 'line',
    stack: 'total',
    barMaxWidth: 34,
    barCategoryGap: '28%',
    showSymbol: false,
    lineStyle: { width: 2 },
    areaStyle: chartType === 'area' ? { opacity: dark ? 0.44 : 0.28 } : undefined,
    emphasis: { focus: 'series' },
    data: buckets.map(hour => amounts.get(name)?.get(hour) ?? 0)
  }))
  return {
    color: dark
      ? ['#68bde9', '#54c9b5', '#879ce9', '#d0a16a', '#99b7c5', '#c393cc', '#81b777', '#71a1d1']
      : ['#2c75a2', '#249a91', '#617ac0', '#b78245', '#668c9d', '#9b71a5', '#6c955f', '#4a8dbd'],
    textStyle: { fontFamily: getComputedStyle(el.value!).fontFamily },
    animation: !window.matchMedia('(prefers-reduced-motion: reduce)').matches,
    animationDuration: 300,
    animationDurationUpdate: 180,
    tooltip: {
      trigger: 'axis',
      confine: true,
      backgroundColor: dark ? '#1b2a34' : '#ffffff',
      borderColor: rule,
      textStyle: { color: dark ? '#e5edf2' : '#203b4c', fontSize: 12 },
      axisPointer: {
        type: chartType === 'bar' ? 'shadow' : 'line',
        shadowStyle: { color: dark ? 'rgba(116, 184, 203, .10)' : 'rgba(44, 117, 162, .07)' },
        lineStyle: { color: text, type: 'dashed' }
      },
      valueFormatter: (v: number) => formatAxisUsd(v)
    },
    legend: {
      type: 'scroll', data: names, bottom: 0, left: 4, right: 4,
      icon: 'roundRect', itemHeight: 8, itemWidth: 12, itemGap: narrow ? 11 : 18,
      textStyle: { color: text, fontSize: narrow ? 11 : 12 },
      formatter: (name: string) => {
        const limit = narrow ? 16 : 28
        return name.length > limit ? name.slice(0, limit - 1) + '…' : name
      },
      pageIconColor: text, pageTextStyle: { color: text }, pageIconSize: 11,
      tooltip: { show: true }
    },
    grid: { left: narrow ? 0 : 5, right: narrow ? 8 : 16, top: narrow ? 14 : 22, bottom: 45, containLabel: true },
    xAxis: {
      type: 'category',
      data: buckets.map(h => axisLabel(h, granularity)),
      axisLine: { lineStyle: { color: rule }},
      axisTick: { show: false },
      axisLabel: { color: text, fontSize: narrow ? 10 : 11, margin: narrow ? 8 : 12, hideOverlap: true }
    },
    yAxis: {
      type: 'value', splitNumber: narrow ? 3 : 4,
      splitLine: { lineStyle: { color: rule, type: 'dashed' }},
      axisLabel: { color: text, fontSize: narrow ? 10 : 11, margin: narrow ? 6 : 10, formatter: (v: number) => formatAxisUsd(v) }
    },
    series
  }
}
</script>

<style lang="scss" scoped>
.board-chart {
  width: 100%;
  height: clamp(255px, 28vw, 340px);
}
</style>
