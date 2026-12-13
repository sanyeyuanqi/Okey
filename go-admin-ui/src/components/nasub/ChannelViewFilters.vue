<template>
  <div class="channel-views__filters">
    <el-radio-group v-model="mode" :aria-label="$t('nasub.grouped.view')">
      <el-radio-button value="grouped">{{ $t('nasub.grouped.groupView') }}</el-radio-button>
      <el-radio-button value="list">{{ $t('nasub.grouped.listView') }}</el-radio-button>
    </el-radio-group>
    <el-date-picker
      v-model="period"
      type="daterange"
      value-format="YYYY-MM-DD"
      :clearable="false"
      :start-placeholder="$t('nasub.grouped.startDate')"
      :end-placeholder="$t('nasub.grouped.endDate')"
      :aria-label="$t('nasub.grouped.period')"
      @change="$emit('search')"
    />
    <el-select
      v-model="category"
      popper-class="channel-category-menu"
      clearable
      filterable
      :placeholder="$t('nasub.grouped.allTypes')"
      :aria-label="$t('nasub.pools.category')"
      @change="$emit('search')"
    >
      <template #header>
        <div class="category-row category-heading">
          <span>{{ $t('nasub.pools.category') }}</span>
          <span>{{ $t('nasub.grouped.categorySpend') }}</span>
        </div>
      </template>
      <el-option v-for="option in options" :key="option.code" :label="option.label" :value="option.code">
        <div class="category-row" :class="{ 'category-total': !option.code }">
          <span class="category-name" :title="option.label">{{ option.label }}</span>
          <span>{{ formatSpend(option.amount) }}</span>
        </div>
      </el-option>
      <template v-if="otherSpend" #footer>
        <div class="category-row category-heading">
          <span>{{ $t('nasub.grouped.otherCategories') }}</span>
          <span>{{ formatSpend(otherSpend) }}</span>
        </div>
      </template>
    </el-select>
    <slot />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CategorySpend, ChannelKeyFormat } from '@/api/nasub'
import { modelCategoryName } from '@/constants/nasubChannelTypes'

const props = defineProps<{ formats: ChannelKeyFormat[]; categorySpend?: CategorySpend }>()
const { t, locale } = useI18n()
const mode = defineModel<'grouped' | 'list'>('mode', { required: true })
const period = defineModel<[string, string]>('period', { required: true })
const category = defineModel<string>('category')
defineEmits<{ search: [] }>()

const options = computed(() => [
  { code: '', label: t('nasub.grouped.allTypes'), amount: props.categorySpend?.total_dollar },
  ...props.formats.map(format => ({
    code: format.code,
    label: modelCategoryName(format, t),
    amount: props.categorySpend ? props.categorySpend.by_category[format.code] ?? 0 : undefined
  }))
])

// Historical uploads can outlive their category in the current catalogue.
const otherSpend = computed(() => {
  if (!props.categorySpend || !props.formats.length) return 0
  const known = new Set(props.formats.map(format => format.code))
  return Object.entries(props.categorySpend.by_category)
    .reduce((sum, [code, amount]) => known.has(code) ? sum : sum + amount, 0)
})

const usd = computed(() => new Intl.NumberFormat(locale.value, {
  style: 'currency', currency: 'USD', currencyDisplay: 'narrowSymbol', minimumFractionDigits: 2, maximumFractionDigits: 2
}))
function formatSpend(amount?: number) {
  return typeof amount === 'number' && Number.isFinite(amount) ? usd.value.format(amount) : '—'
}
</script>

<style scoped lang="scss">
:global(.channel-category-menu .el-select-dropdown__wrap) { max-height: min(410px, 49vh); }
:global(.channel-category-menu .el-select-dropdown__item) { padding: 0 16px; }
.category-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  font-variant-numeric: tabular-nums;
  > :last-child { flex: none; }
}
.category-heading {
  min-width: min(278px, calc(100vw - 58px));
  margin: 0 6px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.category-name {
  max-width: min(180px, 40vw);
  overflow: hidden;
  text-overflow: ellipsis;
}
.category-total { font-weight: 600; }
.channel-views__filters {
  min-width: 0;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;

  :deep(.el-date-editor) { flex: 0 1 260px; max-width: 100%; }
  > .el-select { width: 180px; }
}
@media (max-width: 767px) {
  .channel-views__filters {
    :deep(.el-date-editor) { flex: 1 1 230px; }
    > .el-select { flex: 1 1 135px; }
  }
}
</style>
