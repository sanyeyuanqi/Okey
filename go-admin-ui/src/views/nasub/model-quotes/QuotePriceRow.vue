<template>
  <div :class="isDefault ? 'default-quote' : 'quote-entry'">
    <div class="entry-heading">
      <el-tag v-if="isDefault" type="primary" size="small">{{ $t('modelQuotes.defaultDiscount') }}</el-tag>
      <strong :class="{ 'tiered-price': entry.first.priceMode === 'tiered' }">{{ price }}</strong>
      <div class="entry-details">
        <span class="entry-period">{{ period }}</span>
        <el-tag :type="current ? 'success' : 'warning'" size="small">{{ $t(current ? 'modelQuotes.activeStatus' : 'modelQuotes.upcoming') }}</el-tag>
        <small v-if="!isDefault">{{ $t('modelQuotes.modelsCount', { count: entry.rows.length }) }}</small>
        <div class="entry-actions">
          <small v-if="entry.first.actor">{{ entry.first.actor }}</small>
          <DateCell v-if="entry.first.updatedAt" :value="entry.first.updatedAt" />
          <el-button v-permisaction="['nasub:modelQuotes:edit']" link type="primary" @click="$emit('adjust')"><i class="ri-pencil-line" />{{ $t('modelQuotes.adjust') }}</el-button>
          <el-button v-permisaction="['nasub:modelQuotes:edit']" link type="primary" @click="$emit('end')"><i class="ri-calendar-line" />{{ $t('modelQuotes.endAction') }}</el-button>
        </div>
      </div>
    </div>
    <p v-if="entry.first.note" class="entry-note">{{ entry.first.note }}</p>
    <div v-if="!isDefault" class="entry-models">
      <el-tag v-for="row in entry.rows" :key="row.id" type="info" size="small">{{ row.model }}</el-tag>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import DateCell from '@/components/DateCell/index.vue'
import type { ModelQuote } from '@/api/nasub/model-quotes'

const props = defineProps<{
  entry: { first: ModelQuote; rows: ModelQuote[] }
  price: string
  period: string
  current: boolean
}>()
defineEmits<{ adjust: []; end: [] }>()
const isDefault = computed(() => props.entry.first.model === '*')
</script>

<style scoped>
.quote-entry { margin-inline: 13px; padding: 13px 0; }
.quote-entry + .quote-entry { border-top: 1px solid var(--ga-border-light); }
.entry-heading, .entry-details, .entry-actions, .entry-models { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.entry-heading { font-size: 13px; color: var(--ga-text-2); overflow-wrap: anywhere; }
.quote-entry .entry-heading { display: grid; grid-template-columns: 6rem minmax(0, 1fr); }
.quote-entry .tiered-price { grid-column: 1 / -1; }
.quote-entry .entry-details { grid-column: 2; }
.default-quote .entry-details { display: contents; }
.entry-period { font-variant-numeric: tabular-nums; }
.entry-heading strong { font-size: 14px; font-weight: 600; color: var(--ga-text-1); font-variant-numeric: tabular-nums; }
.entry-actions, .entry-heading small { font-size: 12px; color: var(--ga-text-3); }
.entry-actions { margin-inline-start: auto; }
.entry-actions i { margin-inline-end: 5px; }
.entry-actions .el-button { margin: 0; }
.entry-note { margin: 5px 0 0; color: var(--ga-text-2); white-space: pre-wrap; overflow-wrap: anywhere; font-size: 13px; }
.entry-models { gap: 5px; margin-top: 7px; }
.entry-models .el-tag { max-width: 100%; height: auto; white-space: normal; overflow-wrap: anywhere; }
@media (max-width: 767px) {
  .quote-entry .entry-heading { grid-template-columns: minmax(0, 1fr); }
  .quote-entry .entry-details { grid-column: 1; }
  .entry-actions { flex-basis: 100%; margin: 0; }
}
</style>
