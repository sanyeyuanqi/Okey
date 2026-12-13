import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ModelQuote } from '@/api/nasub/model-quotes'

export function useQuotePriceText() {
  const { t, locale } = useI18n()
  const numberFormat = computed(() => new Intl.NumberFormat(locale.value, { minimumFractionDigits: 2, maximumFractionDigits: 4 }))
  return (quote: Pick<ModelQuote, 'rate' | 'priceUnit' | 'priceMode' | 'tiers'>) => {
    const formatRate = (value: number) => {
      const rate = numberFormat.value.format(value)
      return quote.priceUnit === 'cny_per_usd' ? t('modelQuotes.perDollar', { rate }) : rate + '×'
    }
    if (quote.priceMode === 'tiered') {
      return (quote.tiers ?? []).map(tier => t('modelQuotes.tierAt', { amount: tier.fromAmount, rate: formatRate(tier.rate) })).join(' · ')
    }
    return formatRate(quote.rate)
  }
}
