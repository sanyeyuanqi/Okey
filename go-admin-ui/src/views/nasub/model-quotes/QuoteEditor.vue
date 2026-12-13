<template>
  <el-dialog
    v-model="form.visible"
    class="quote-editor"
    top="5vh"
    :title="$t(adjusting ? 'modelQuotes.adjustTitle' : 'modelQuotes.createTitle')"
    append-to-body
    destroy-on-close
    :close-on-click-modal="false"
    :close-on-press-escape="!form.submitting"
    :show-close="!form.submitting"
  >
    <el-form :ref="form.bindFormRef" :model="form.model" :rules="form.rules" :disabled="form.submitting" label-position="top" @submit.prevent="form.submit">
      <section>
        <h3><span>1</span>{{ $t('modelQuotes.editor.who') }}</h3>
        <el-form-item :label="$t('modelQuotes.editor.group')" prop="groupIds">
          <el-select v-model="form.model.groupIds" multiple filterable :aria-label="$t('modelQuotes.editor.group')">
            <el-option v-for="group in groups" :key="group.id" :value="group.id" :label="`${group.name} (${group.supplierCount})`" />
          </el-select>
          <p>{{ $t('modelQuotes.editor.groupHint') }}</p>
        </el-form-item>
      </section>
      <section>
        <h3><span>2</span>{{ $t('modelQuotes.editor.which') }}</h3>
        <el-form-item :label="$t('modelQuotes.editor.family')" prop="channelType">
          <el-select v-model="form.model.channelType" filterable popper-class="quote-family-dropdown" :placeholder="$t('modelQuotes.editor.searchFamily')" :aria-label="$t('modelQuotes.editor.family')" @change="changeFamily">
            <el-option v-for="provider in providers" :key="provider.value" :label="provider.label" :value="provider.value" :disabled="provider.disabled">
              <span>{{ provider.name }}</span> <span v-if="provider.code" class="family-code">({{ provider.code }})</span>
              <small v-if="provider.disabled" class="family-status">{{ $t('modelQuotes.editor.configOnly') }}</small>
            </el-option>
          </el-select>
        </el-form-item>
        <el-form-item :label="$t('modelQuotes.model')" prop="models">
          <div class="model-picker">
            <el-select v-model="form.model.models" multiple filterable default-first-option :allow-create="canCreateModel" :filter-method="filterModels" :disabled="!form.model.channelType" :placeholder="$t('modelQuotes.modelPlaceholder')" :aria-label="$t('modelQuotes.model')">
              <el-option v-if="showDefaultModel" :value="defaultModelCode" :label="defaultModelLabel" />
              <el-option v-for="model in filteredModels" :key="model" :value="model" :label="model" />
            </el-select>
            <el-button :disabled="!form.model.channelType" @click="invertModels">{{ $t('modelQuotes.editor.invert') }}</el-button>
          </div>
          <p>{{ $t('modelQuotes.editor.modelHint') }}</p>
        </el-form-item>
      </section>
      <section>
        <h3><span>3</span>{{ $t('modelQuotes.editor.pricing') }}</h3>
        <div class="field-pair">
          <el-form-item :label="$t('modelQuotes.editor.unit')">
            <el-segmented v-model="form.model.priceUnit" :options="unitOptions" :aria-label="$t('modelQuotes.editor.unit')" block @change="form.formRef?.clearValidate(['rate', 'tiers'])" />
          </el-form-item>
          <el-form-item :label="$t('modelQuotes.editor.mode')">
            <el-segmented v-model="form.model.priceMode" :options="modeOptions" :aria-label="$t('modelQuotes.editor.mode')" block />
          </el-form-item>
        </div>
        <el-form-item v-if="form.model.priceMode === 'flat'" :label="$t('modelQuotes.editor.price')" prop="rate">
          <el-input-number v-model="form.model.rate" :controls="false" :placeholder="form.model.priceUnit === 'discount' ? '0.85' : '6.00'" :aria-label="$t('modelQuotes.editor.price')" />
          <p>{{ $t(form.model.priceUnit === 'discount' ? 'modelQuotes.editor.rateHint' : 'modelQuotes.editor.flatCnyHint') }}</p>
        </el-form-item>
        <el-form-item v-else prop="tiers" :aria-label="$t('modelQuotes.editor.tiered')">
          <div class="tier-editor">
            <div class="tier-panel">
              <div class="tier-heading" aria-hidden="true">
                <span>{{ $t('modelQuotes.editor.threshold') }}</span>
                <span>{{ $t('modelQuotes.editor.price') }}</span>
              </div>
              <div v-for="(tier, index) in form.model.tiers" :key="index" class="tier-line">
                <div class="tier-range">
                  <el-input-number v-model="tier.fromAmount" :controls="false" :disabled="index === 0" :aria-label="$t('modelQuotes.editor.tierStartLabel', { n: index + 1 })" />
                  <span class="tier-range-end">
                    {{ index + 1 < form.model.tiers.length ? $t('modelQuotes.editor.rangeEnd', { amount: formatAmount(form.model.tiers[index + 1].fromAmount) }) : $t('modelQuotes.editor.rangeOpen') }}
                  </span>
                </div>
                <div class="tier-price">
                  <el-input-number v-model="tier.rate" :controls="false" :placeholder="form.model.priceUnit === 'discount' ? '0.85' : '3.5'" :aria-label="$t('modelQuotes.editor.tierPriceLabel', { n: index + 1 })" />
                  <span>{{ form.model.priceUnit === 'discount' ? '×' : $t('modelQuotes.editor.cny') }}</span>
                </div>
                <el-button class="tier-remove" text :disabled="index === 0" :aria-label="$t('modelQuotes.editor.removeTier', { n: index + 1 })" @click="form.model.tiers.splice(index, 1)">
                  <i class="ri-delete-bin-line" aria-hidden="true" />
                </el-button>
              </div>
              <el-button class="tier-add" size="small" @click="form.model.tiers.push({})"><i class="ri-add-line" aria-hidden="true" />{{ $t('modelQuotes.editor.addTier') }}</el-button>
            </div>
            <p>{{ $t('modelQuotes.editor.tierHint') }}</p>
            <figure class="tier-preview">
              <figcaption>{{ $t('modelQuotes.editor.preview') }}</figcaption>
              <ol>
                <li v-for="(tier, index) in form.model.tiers" :key="index" class="tier-preview-segment">
                  <span class="tier-preview-price">{{ typeof tier.rate === 'number' ? formatPrice(tier.rate, form.model.priceUnit) : '—' }}</span>
                  <span class="tier-preview-from">{{ $t('modelQuotes.editor.previewFrom', { from: formatAmount(tier.fromAmount) }) }}</span>
                </li>
              </ol>
            </figure>
          </div>
        </el-form-item>
      </section>
      <section>
        <h3><span>4</span>{{ $t('modelQuotes.editor.when') }}</h3>
        <div class="field-pair">
          <el-form-item :label="$t('modelQuotes.from')" prop="effectiveFrom">
            <el-date-picker v-model="form.model.effectiveFrom" type="date" value-format="YYYY-MM-DD" :disabled-date="(date: Date) => calendarDay(date) < today()" />
          </el-form-item>
          <el-form-item :label="$t('modelQuotes.to')" prop="effectiveTo">
            <el-date-picker v-model="form.model.effectiveTo" type="date" clearable value-format="YYYY-MM-DD" :disabled-date="(date: Date) => calendarDay(date) < (form.model.effectiveFrom || today())" />
            <p>{{ $t('modelQuotes.editor.dateHint') }}</p>
          </el-form-item>
        </div>
        <el-form-item :label="$t('modelQuotes.note')">
          <el-input v-model="form.model.note" type="textarea" maxlength="300" :rows="2" />
        </el-form-item>
      </section>
    </el-form>
    <template #footer>
      <el-button :disabled="form.submitting" @click="form.close">{{ $t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="form.submitting" @click="form.submit">{{ $t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessageBox, type FormRules } from 'element-plus'
import { useForm } from '@/composables'
import { quoteFamily, quoteFamilyOrder } from './quoteFamilies'
import { createModelQuote, type ModelQuote, type ModelQuoteBatchCreate, type ModelQuoteOption, type PriceUnit, type QuoteTier } from '@/api/nasub/model-quotes'
import type { SupplierGroup } from '@/api/nasub/supplier-groups'

const props = defineProps<{ groups: SupplierGroup[]; options: ModelQuoteOption[] }>()
const emit = defineEmits<{ saved: [request: ModelQuoteBatchCreate] }>()
const { t, locale } = useI18n()
const amountFormat = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 6 }))
const formatAmount = (value?: number) => typeof value === 'number' ? amountFormat.value.format(value) : '—'
const formatPrice = (rate: number, unit: PriceUnit) => t(unit === 'discount' ? 'modelQuotes.editor.factor' : 'modelQuotes.editor.currencyPrice', { rate: formatAmount(rate) })
const adjusting = ref(false)
const today = () => new Date().toISOString().slice(0, 10)
const calendarDay = (date: Date) => `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
const defaultModelCode = '*'
const defaultModelLabel = computed(() => t('modelQuotes.fallbackModel'))
function isConcreteModel(name: string) {
  const trimmed = name.trim()
  return trimmed.length > 0 && !trimmed.includes('*')
}

interface Draft extends Omit<ModelQuoteBatchCreate, 'rate' | 'channelType' | 'tiers'> {
  rate?: number
  channelType?: number
  tiers: Partial<QuoteTier>[]
}
const defaultModel = (): Draft => ({
  groupIds: [], channelType: undefined, models: [], priceUnit: 'discount', priceMode: 'flat',
  rate: undefined, tiers: [{ fromAmount: 0 }, { fromAmount: 1000 }], effectiveFrom: today(), effectiveTo: null, note: ''
})
function validNumber(value: unknown, digits: number): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value === Number(value.toFixed(digits))
}
function validPrice(value: unknown, max: number) {
  return validNumber(value, 4) && value > 0 && value <= max
}
const maxPrice = (unit: PriceUnit) => unit === 'discount' ? 10 : 999.9999
function validTiers(rows: Partial<QuoteTier>[], max: number) {
  return rows.length > 0 && rows[0].fromAmount === 0 && rows.every((row, index) =>
    validNumber(row.fromAmount, 6) && (index === 0 || row.fromAmount > rows[index - 1].fromAmount!) && validPrice(row.rate, max))
}
type ValidationCallback = (error?: Error) => void
const errorIf = (invalid: boolean, message: string, done: ValidationCallback) => done(invalid ? new Error(message) : undefined)
const rules = computed<FormRules>(() => ({
  groupIds: [{ type: 'array', required: true, min: 1, message: t('modelQuotes.editor.groupRequired'), trigger: 'change' }],
  channelType: [{ required: true, message: t('modelQuotes.providerRequired'), trigger: 'change' }],
  models: [{ validator: (_rule, models: string[], done) => errorIf(!models.length || models.some(m => m !== defaultModelCode && (!isConcreteModel(m) || Array.from(m.trim()).length > 64)), t('modelQuotes.editor.modelInvalid'), done), trigger: 'change' }],
  rate: [{ validator: (_rule, value, done) => {
    const max = maxPrice(form.model.priceUnit)
    errorIf(!validPrice(value, max), t('modelQuotes.editor.priceInvalid', { max }), done)
  }, trigger: 'blur' }],
  tiers: [{ validator: (_rule, rows, done) => {
    const max = maxPrice(form.model.priceUnit)
    errorIf(!validTiers(rows, max), t('modelQuotes.editor.tierInvalid', { max }), done)
  }, trigger: 'blur' }],
  effectiveFrom: [{ validator: (_rule, value, done) => errorIf(!value || value < today(), t('modelQuotes.editor.invalidDate'), done), trigger: 'change' }],
  effectiveTo: [{ validator: (_rule, value, done) => errorIf(!!value && value < form.model.effectiveFrom, t('modelQuotes.dateRangeInvalid'), done), trigger: 'change' }]
}))
function requestFor(model: Draft): ModelQuoteBatchCreate {
  // The mounted price or tier fields have passed the mode-specific validators.
  const tiers = model.priceMode === 'tiered' ? model.tiers as QuoteTier[] : []
  return {
    groupIds: [...model.groupIds], channelType: model.channelType!, models: [...new Set(model.models.map(name => name.trim()))],
    priceUnit: model.priceUnit, priceMode: model.priceMode, tiers, rate: tiers.length ? tiers[0].rate : model.rate!,
    effectiveFrom: model.effectiveFrom, effectiveTo: model.effectiveTo || null, note: model.note.trim()
  }
}
const form = useForm<Draft>({
  defaultModel, rules,
  submit: async model => {
    const request = requestFor(model)
    const price = request.priceMode === 'tiered'
      ? request.tiers.map(row => t('modelQuotes.editor.tierSummary', { from: formatAmount(row.fromAmount), price: formatPrice(row.rate, request.priceUnit) })).join(' / ')
      : formatPrice(request.rate, request.priceUnit)
    await ElMessageBox.confirm(t('modelQuotes.editor.confirm', {
      groups: props.groups.filter(group => request.groupIds.includes(group.id)).map(group => group.name).join(', '),
      family: quoteFamily(request.channelType, t).label, models: request.models.map(name => name === defaultModelCode ? defaultModelLabel.value : name).join(', '), price,
      from: request.effectiveFrom, to: request.effectiveTo ?? t('modelQuotes.noEnd')
    }), t('common.notice'), { confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel') })
    await createModelQuote(request)
    emit('saved', request)
  },
  successMessage: () => t('modelQuotes.saved')
})
const providers = computed(() => {
  const types = new Set(props.options.map(option => option.channelType))
  if (form.model.channelType) types.add(form.model.channelType)
  const families = Array.from(types, value => ({ ...quoteFamily(value, t), value: value as string | number, disabled: false }))
  families.push({ name: 'Azure Claude', code: 'azure_claude', label: 'Azure Claude (azure_claude)', value: 'azure_claude', disabled: true })
  const rank = (code: string) => {
    const index = quoteFamilyOrder.indexOf(code)
    return index < 0 ? quoteFamilyOrder.length : index
  }
  return families.sort((a, b) => rank(a.code) - rank(b.code))
})
const seedModels = ref<string[]>([])
const modelOptions = computed(() => {
  const configured = props.options.find(option => option.channelType === form.model.channelType)?.models ?? []
  return [...new Set([...configured, ...seedModels.value, ...form.model.models].filter(isConcreteModel))]
})
const modelQuery = ref('')
const searchText = computed(() => modelQuery.value.toLowerCase())
const showDefaultModel = computed(() => !!form.model.channelType && defaultModelLabel.value.toLowerCase().includes(searchText.value))
const canCreateModel = computed(() => isConcreteModel(modelQuery.value) &&
  searchText.value !== defaultModelLabel.value.toLowerCase() && !modelOptions.value.includes(modelQuery.value))
function filterModels(query: string) {
  modelQuery.value = query.trim()
}
const filteredModels = computed(() => modelOptions.value.filter(model => model.toLowerCase().includes(searchText.value)))
function changeFamily() {
  modelQuery.value = ''
  seedModels.value = []
  form.model.models = []
}
function invertModels() {
  const inverted = modelOptions.value.filter(model => !form.model.models.includes(model))
  form.model.models = form.model.models.includes(defaultModelCode) ? [defaultModelCode, ...inverted] : inverted
}
const unitOptions = computed(() => [
  { label: t('modelQuotes.editor.discount'), value: 'discount' }, { label: t('modelQuotes.editor.cny'), value: 'cny_per_usd' }
])
const modeOptions = computed(() => [
  { label: t('modelQuotes.editor.flat'), value: 'flat' },
  { label: t('modelQuotes.editor.tiered'), value: 'tiered' }
])
function open(groupId: number, rows: ModelQuote[] = []) {
  const first = rows[0]
  adjusting.value = !!first
  modelQuery.value = ''
  seedModels.value = rows.map(row => row.model)
  form.openCreate(first ? {
    groupIds: [groupId], channelType: first.channelType, models: [...new Set(seedModels.value)],
    rate: first.rate, priceUnit: first.priceUnit || 'discount', priceMode: first.priceMode || 'flat',
    ...(first.tiers?.length ? { tiers: first.tiers.map(tier => ({ ...tier })) } : {}), note: first.note
  } : { groupIds: [groupId] })
}
defineExpose({ open })
</script>

<style scoped>
:global(.el-dialog.quote-editor:not(.is-fullscreen)) { width: min(760px, calc(100% - 24px)) !important; }
.family-code { margin-inline-start: 4px; }
.family-status { margin-inline-start: 8px; font-size: 12px; }
:global(.quote-family-dropdown .el-select-dropdown__wrap) { max-height: min(290px, 42dvh); }
section + section { margin-top: 24px; }
h3 { display: flex; align-items: center; gap: 10px; margin: 0 0 15px; color: var(--el-text-color-primary); font-size: 15px; }
h3::after { content: ''; flex: 1; height: 1px; background: var(--el-border-color-lighter); }
h3 span { display: grid; place-items: center; inline-size: 24px; block-size: 24px; border-radius: 50%; background: var(--el-color-primary); color: var(--el-color-white); font-size: 13px; }
section > .el-form-item, .field-pair { margin-inline-start: 34px; }
.field-pair { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px; }
.el-form-item p { margin: 4px 0 0; line-height: 1.5; color: var(--el-text-color-secondary); font-size: 12px; }
.model-picker { display: flex; align-items: center; gap: 8px; width: 100%; }
.model-picker .el-select { min-width: 0; }
.el-input-number, .el-segmented, .el-form-item :deep(.el-date-editor), .tier-editor { width: 100%; }
.el-input-number :deep(input) { text-align: start; }
.tier-editor { min-width: 0; }
.tier-panel {
  padding: 14px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 10px;
  background: var(--el-fill-color-lighter);
}
.tier-line, .tier-heading { display: grid; grid-template-columns: minmax(0, 1.1fr) minmax(0, 1fr) 28px; align-items: center; gap: 12px; margin-bottom: 10px; }
.tier-heading, .tier-range-end, .tier-preview-from { line-height: 1.5; font-size: 12px; color: var(--el-text-color-regular); }
.tier-range { display: flex; align-items: center; flex-wrap: wrap; gap: 4px 8px; min-width: 0; }
.tier-range .el-input-number { width: min(100%, 104px); }
.tier-range .el-input-number.is-disabled :deep(.el-input__wrapper) { background: transparent; box-shadow: none; }
.tier-range .el-input-number.is-disabled :deep(input) { color: var(--el-text-color-primary); -webkit-text-fill-color: currentColor; }
.tier-range-end { overflow-wrap: anywhere; }
.tier-price { display: flex; align-items: stretch; min-width: 0; }
.tier-price .el-input-number { min-width: 0; flex: 1; }
.tier-price :deep(.el-input__wrapper) { border-start-end-radius: 0; border-end-end-radius: 0; }
.tier-price > span {
  display: grid; place-items: center; padding-inline: 8px; white-space: nowrap;
  border: 1px solid var(--el-border-color); border-inline-start: 0; border-radius: 0 4px 4px 0;
  background: var(--el-fill-color-light); color: var(--el-text-color-regular); font-size: 12px;
}
.tier-remove { width: 28px; padding-inline: 0; }
.tier-add { border-style: dashed; }
.tier-add i { margin-inline-end: 4px; }
.tier-preview { margin: 12px 0 0; }
.tier-preview figcaption { margin-bottom: 5px; line-height: 1.5; font-size: 12px; }
.tier-preview ol { display: flex; margin: 0; padding: 0; list-style: none; overflow-x: auto; }
.tier-preview-segment { flex: 1 0 6rem; min-width: 0; }
.tier-preview-price { display: block; padding: 7px 4px; background: var(--el-color-primary-light-8); color: var(--el-text-color-primary); text-align: center; font-size: 12px; line-height: 1.5; }
.tier-preview-segment:nth-child(even) .tier-preview-price { background: var(--el-color-primary); color: var(--el-color-white); }
.tier-preview-segment:first-child .tier-preview-price { border-radius: 6px 0 0 6px; }
.tier-preview-segment:last-child .tier-preview-price { border-radius: 0 6px 6px 0; }
.tier-preview-segment:only-child .tier-preview-price { border-radius: 6px; }
.tier-preview-from { display: block; margin-top: 4px; padding-inline-end: 4px; overflow-wrap: anywhere; }
@media (max-width: 600px) {
  section > .el-form-item, .field-pair { margin-inline-start: 0; }
  .field-pair { grid-template-columns: 1fr; gap: 0; }
  .tier-panel { padding: 10px; }
  .tier-line, .tier-heading { grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) 24px; gap: 7px; }
  .tier-range { flex-direction: column; align-items: start; }
  .tier-price > span { padding-inline: 4px; }
  .tier-remove { width: 24px; }
}
</style>
