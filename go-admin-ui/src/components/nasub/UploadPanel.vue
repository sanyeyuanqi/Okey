<template>
  <div class="upload-page">
    <!-- 表单卡：提交成功不切页，表单保留（密钥就地清空） -->
    <div class="form-card">
      <h2 class="page-title">{{ $t('nasub.upload.title') }}</h2>

      <!-- 补齐失败命中：批次行跳转而来（?retry=），配置沿用主表只贴密钥 -->
      <el-alert
        v-if="types.length && retryOfSupply > 0"
        :title="$t('nasub.upload.retryBanner', { label: retryLabel })"
        type="warning"
        :closable="false"
        class="retry-banner"
        show-icon
      />

      <el-alert
        v-if="catalogFailed"
        type="warning"
        :title="$t('nasub.upload.categoryLoadFailed')"
        :closable="false"
        show-icon
      />
      <el-alert
        v-else-if="catalogLoaded && !platforms.length"
        type="info"
        :title="$t('nasub.upload.noPlatforms')"
        :closable="false"
        show-icon
      />
      <div v-if="platforms.length" class="upload-grid">
        <div class="pane upload-options">
          <CategoryPicker
            v-model:category-code="categoryCode"
            :platforms="platforms"
            :selected-platform="selectedPlatform"
            :available-types="receivingTypeIds"
            :receiving="hasReceivingCategory"
            @select-platform="selectPlatform"
          />
          <div class="label-item">
            <div class="batch-label-heading">
              <label :for="batchLabelId">{{ t('nasub.upload.labelGroup') }}</label>
              <el-tooltip v-if="!retryOfSupply" :content="t('nasub.upload.labelHelp')" placement="top" :trigger="['hover', 'focus']">
                <button type="button" class="batch-label-help" :aria-label="t('nasub.upload.labelHelpTitle')">
                  <i class="ri-question-line" aria-hidden="true" />
                </button>
              </el-tooltip>
              <span v-if="!retryOfSupply" class="optional-mark">{{ t('nasub.upload.optionalMark') }}</span>
            </div>
            <el-input
              :id="batchLabelId"
              v-model="label"
              :disabled="!canCollect"
              :readonly="retryOfSupply > 0"
              maxlength="40"
              :placeholder="retryOfSupply ? '' : t('nasub.upload.labelPh')"
              :clearable="!retryOfSupply"
            >
              <template #prefix><el-icon aria-hidden="true"><PriceTag /></el-icon></template>
            </el-input>
          </div>
          <button
            v-if="showAdvancedOptions"
            type="button"
            class="advanced-toggle"
            aria-haspopup="dialog"
            :aria-expanded="advancedOpen"
            :aria-controls="advancedFieldsId"
            @click="advancedOpen = true"
          >
            <span>{{ $t('nasub.upload.advanced') }}</span>
            <el-icon class="advanced-arrow" aria-hidden="true"><ArrowRight /></el-icon>
          </button>
        </div>

        <el-drawer
          v-if="showAdvancedOptions"
          :id="advancedFieldsId"
          v-model="advancedOpen"
          :title="$t('nasub.upload.advanced')"
          class="upload-advanced-drawer"
          body-class="advanced-fields"
          direction="rtl"
          size="min(520px, 100%)"
          append-to-body
        >
          <el-form class="adv-stack model-options" :disabled="!canCollect" label-position="top" @submit.prevent>
            <el-form-item :label="$t('nasub.upload.modelsPicker')" class="models-item">
              <el-select
                v-model="pickedModels"
                multiple
                filterable
                :disabled="retryOfSupply > 0 || !candidateModels.length"
                :placeholder="$t(candidateModels.length ? 'nasub.upload.modelsPh' : 'nasub.upload.noCategoryModels')"
              >
                <el-option v-for="m in candidateModels" :key="m" :label="m" :value="m" />
              </el-select>
            </el-form-item>

            <div class="rpm-block">
              <div class="rpm-switch-row">
                <el-switch v-model="rpmEnabled" :aria-label="$t('nasub.upload.rpmEnable')" />
                <span class="rpm-switch-label">{{ $t('nasub.upload.rpmEnable') }}</span>
              </div>
              <template v-if="rpmEnabled">
                <el-form-item :label="$t('nasub.upload.rpmCap')" class="rpm-item">
                  <el-input-number v-model="rpmLimit" :min="0" :max="1000000" :step="100" controls-position="right" />
                  <span class="form-hint">{{ $t('nasub.upload.rpmCapHint') }}</span>
                </el-form-item>
                <el-form-item :label="$t('nasub.upload.rpmRamp')" class="rpm-item">
                  <el-input-number v-model="rpmRamp" :min="0" :max="60" :step="1" controls-position="right" />
                  <span class="form-hint">{{ $t('nasub.upload.rpmRampHint') }}</span>
                </el-form-item>
              </template>
            </div>

            <el-form-item :label="$t('nasub.upload.proxyLabel')" class="proxy-item">
              <div class="proxy-toolbar">
                <el-button link type="primary" size="small" @click="fillProxyExample">
                  {{ $t('nasub.upload.fillExample') }}
                </el-button>
              </div>
              <el-input
                v-model="proxyRaw"
                type="textarea"
                :rows="2"
                :placeholder="$t('nasub.upload.proxyPh')"
              />
              <div class="form-hint">{{ $t('nasub.upload.proxyHint') }}</div>
            </el-form-item>
          </el-form>
        </el-drawer>

        <div class="pane upload-credentials">
          <el-tabs v-model="activeTab" class="upload-tabs">
            <el-tab-pane name="batch" :label="$t('nasub.upload.tabBatch')" :disabled="singleOnly || (bedrockRefill && activeTab === 'single')" />
            <el-tab-pane name="single" :label="$t('nasub.upload.tabSingle')" :disabled="bedrockRefill && activeTab === 'batch'" />
          </el-tabs>
          <div
            v-if="canCollect"
            class="mode-row"
            :class="{
              'claude-credentials': claudeVertex,
              'batch-key-list': activeTab === 'batch',
              'gemini-json': vertexJsonMode && currentType.code === 'google_vt_gemini'
            }"
          >
            <h3 v-if="claudeVertex" class="field-heading">{{ t('nasub.upload.keySingleLabel') }}</h3>
            <div v-if="vertexFormatField" class="vertex-key-format">
              <span>{{ t(vertexFormatField.labelKey) }}</span>
              <el-segmented
                :model-value="String(providerModel.vertexKeyType)"
                :options="vertexFormatOptions"
                :aria-label="t(vertexFormatField.labelKey)"
                @update:model-value="onFieldSet('vertexKeyType', $event)"
              />
            </div>
            <ChannelKeyInput
              :key="[platformId, categoryCode, activeTab, vertexJsonMode, inputRevision].join(':')"
              v-model:content="keyRaw"
              :label="keyLabel"
              :mode="activeTab"
              :batch-only="activeTab === 'batch'"
              hide-mode
              :single-only="singleOnly"
              :vertex-json="vertexJsonMode"
              :claude-json-entry="claudeVertex && vertexJsonMode"
              :key-placeholder="keyPlaceholder"
              :key-upload-accept="vertexJsonMode ? currentType.keyUploadAccept : ''"
              :single-line-single="singleOnly"
              :invalid="Boolean(keyErrorText)"
              hide-note
              @reading-change="readingFiles = $event"
            />
            <div v-if="keyCheck" class="key-stats">
              <span class="key-stat-ok">{{ t('nasub.upload.azureOk', { n: keyCheck.ok }) }}</span>
              <span v-if="keyCheck.bad > 0" class="key-stat-bad">{{ t('nasub.upload.azureBad', { n: keyCheck.bad }) }}</span>
              <span class="key-stat-total">{{ t('nasub.upload.azureTotal', { n: keyCheck.total }) }}</span>
            </div>
            <p v-if="keyErrorText" class="key-format-error" aria-live="polite">{{ keyErrorText }}</p>
          </div>
          <template v-else>
            <div class="field-heading">{{ keyLabel }}</div>
            <div class="key-preview" :class="{ 'batch-preview': activeTab === 'batch' }">{{ keyPlaceholder || t('nasub.upload.noFormatPreview') }}</div>
          </template>
          <p v-if="vertexJsonMode && activeTab === 'batch' && !(claudeVertex && canCollect)" class="credential-hint">{{ keyHint }}</p>
          <el-alert
            v-if="!vertexJsonMode && activeTab === 'single' && keyHint"
            type="info"
            class="format-hint"
            :description="keyHint"
            :closable="false"
            show-icon
          />
          <el-form v-if="visibleChannelFields.length" class="provider-fields" label-position="top" @submit.prevent>
            <ProviderFields
              :fields="visibleChannelFields"
              :model="providerModel"
              @set="onFieldSet"
            />
          </el-form>
        </div>

        <div class="submit-row">
          <el-button v-if="canCollect" :disabled="submitting" @click="resetForm">{{ $t('nasub.upload.reset') }}</el-button>
          <el-button type="primary" :loading="submitting" :disabled="!ready" @click="submit()">
            {{ t(activeTab === 'batch' ? 'nasub.upload.submitBatch' : 'nasub.upload.submit') }}
          </el-button>
        </div>
      </div>
    </div>

    <UploadTaskList
      :tasks="tasks"
      :categories="categoryNames"
      :error="submitError"
      :refresh-failed="refreshFailed"
      @refresh="refresh()"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onDeactivated, reactive, ref, useId, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, PriceTag } from '@element-plus/icons-vue'

import CategoryPicker from '@/components/nasub/CategoryPicker.vue'
import ChannelKeyInput from '@/components/nasub/ChannelKeyInput.vue'
import ProviderFields from '@/components/nasub/ProviderFields.vue'
import UploadTaskList from '@/components/nasub/UploadTaskList.vue'
import { useUploadTasks } from '@/composables/useUploadTasks'
import {
  azureKeyStats, azureClaudeKeyStats, bedrockKeyStats, buildMatchPayload, modelsOfType,
  normalizeVertexUpload, providerTokenStats, scanKeys, supplementaryKeyExample, vertexCredentialStats
} from '@/constants/channelKeyMode'
import {
  blankProviderModel, buildExtra, channelTypeOf, modelCategoryName, providerFieldsReady, providerJsonFields
} from '@/constants/nasubChannelTypes'
import { guardJsonFields } from '@/composables/jsonFieldGuard'
import {
  startUploadTask, listChannelTypes, listUploadPlatforms,
  type ChannelTypeView, type UploadPlatform
} from '@/api/nasub'

const { t } = useI18n()
const { tasks, refreshFailed, refresh, track, currentVisit } = useUploadTasks()
const submitError = ref('')

const route = useRoute()
const retryOfSupply = ref(Number(route.query.retry ?? 0) || 0)
const retryType = retryOfSupply.value ? Number(route.query.type) || 0 : 0
const types = ref<ChannelTypeView[]>([])
const directory = ref<UploadPlatform[]>([])
const platforms = computed(() => directory.value.map(platform => ({
  ...platform,
  categories: (platform.categories ?? [])
    .filter(category => !retryType || category.channel_type === retryType)
    .map(category => ({ ...category, name: modelCategoryName(category, t) }))
})).filter(platform => platform.categories.length))
const categoryNames = computed(() => Object.fromEntries(platforms.value.flatMap(platform =>
  platform.categories.map(category => [category.code, category.name]))))
const platformId = ref<number>()
const categoryCode = ref('')
const selectedPlatform = computed(() => platforms.value.find(item => item.id === platformId.value))
const selectedCategory = computed(() => selectedPlatform.value?.categories.find(item => item.code === categoryCode.value))
const pickedType = computed(() => selectedCategory.value?.upload_supported ? selectedCategory.value.channel_type ?? 0 : 0)
const receivingTypeIds = computed(() => new Set(types.value.map(item => item.type)))
type Category = UploadPlatform['categories'][number]
const supportsUpload = (item: Category) => item.upload_supported && (item.channel_type ?? 0) > 0
const isReceiving = (item: Category) => supportsUpload(item) && receivingTypeIds.value.has(item.channel_type ?? 0)
const hasReceivingCategory = computed(() => platforms.value.some(platform => platform.categories.some(isReceiving)))
const canCollect = computed(() => !catalogFailed.value && pickedType.value > 0 && receivingTypeIds.value.has(pickedType.value))

function selectPlatform(platform?: UploadPlatform) {
  if (platform && selectedPlatform.value?.id === platform.id && selectedCategory.value) return
  platformId.value = platform?.id
  const options = platform?.categories ?? []
  const initial = options.find(isReceiving) ?? options.find(supportsUpload) ?? options[0]
  categoryCode.value = initial?.code ?? ''
}

const catalogLoaded = ref(false)
const catalogFailed = ref(false)
const catalogLoading = ref(false)
async function loadOnce() {
  if (catalogLoading.value) return
  catalogLoading.value = true
  catalogFailed.value = false
  try {
    const [catalog, receiving] = await Promise.allSettled([listUploadPlatforms(), listChannelTypes('upload')])
    directory.value = catalog.status === 'fulfilled' ? catalog.value.data ?? [] : []
    types.value = receiving.status === 'fulfilled' ? receiving.value.data ?? [] : []
    catalogFailed.value = catalog.status === 'rejected' || receiving.status === 'rejected'
    if (!selectedCategory.value) {
      const preferred = hasReceivingCategory.value ? isReceiving : supportsUpload
      selectPlatform(selectedPlatform.value ?? platforms.value.find(platform => platform.categories.some(preferred)) ?? platforms.value[0])
    }
    if (!retryOfSupply.value) {
      pickedModels.value = pickedModels.value.filter(model => candidateModels.value.includes(model))
    }
    if (catalogFailed.value) return
    catalogLoaded.value = true
  } catch {
    catalogFailed.value = true
  } finally {
    catalogLoading.value = false
  }
}
void loadOnce()
let returning = false
onDeactivated(() => {
  returning = true
  advancedOpen.value = false
  submitError.value = ''
  submitting.value = false
})
onActivated(() => {
  if (returning) void loadOnce()
  returning = false
})

// ---- 补齐失败命中（?retry=<批次id>）：失联渠道页
// 的批次行跳转过来——配置沿用批次主表（服务端以主表为准，retry_of_supply
// 挂回原批次不新建行），这里只预填定位字段方便核对；密钥必须重新粘贴。
const retryLabel = String(route.query.label ?? '')
const originalModels = retryOfSupply.value
  ? String(route.query.models ?? '').split(',').map(model => model.trim()).filter(Boolean)
  : []

const activeTab = ref<'batch' | 'single'>(retryOfSupply.value && route.query.mode === 'single' ? 'single' : 'batch')
const bedrockRefill = computed(() => retryOfSupply.value > 0 && pickedType.value === 33)
const submissionMode = computed(() => {
  if (activeTab.value === 'single') return 'single'
  if (retryOfSupply.value) return route.query.mode === 'batch' ? 'batch' : 'multi_to_single'
  return categoryCode.value === 'aws_bedrock' ? 'batch' : 'multi_to_single'
})
const pickedModels = ref<string[]>([...originalModels])
const providerModel = reactive<Record<string, unknown>>({})

/** Vertex 上号预填的部署地区默认（对齐 tokenrio）：默认 global + 常用模型
 *  专用区域，供应商可改；清空 = 未设置（提交时模板基线补底）。 */
const VERTEX_REGION_PREFILL = JSON.stringify({
  default: 'global',
  'gemini-1.5-pro-002': 'europe-west2',
  'gemini-1.5-flash-002': 'europe-west2',
  'claude-3-5-sonnet-20240620': 'europe-west1'
})

const candidateModels = computed(() => selectedCategory.value?.models ?? modelsOfType(types.value, pickedType.value))
const showAdvancedOptions = computed(() => pickedType.value > 0 || candidateModels.value.length > 0)

const currentType = computed(() => channelTypeOf(pickedType.value))
const claudeVertex = computed(() => currentType.value.code === 'google_vt_claude')
const channelFields = computed(() => currentType.value.fields.filter(field => !field.editOnly))
const vertexFormatField = computed(() => channelFields.value.find(field => field.key === 'vertexKeyType'))
const vertexFormatOptions = computed(() => (vertexFormatField.value?.options ?? []).map(option => ({
  value: option.value,
  label: option.labelKey ? t(option.labelKey) : option.value
})))
const vertexApiKeyMode = computed(() => Boolean(vertexFormatField.value) && providerModel.vertexKeyType === 'api_key')
const vertexJsonMode = computed(() => Boolean(currentType.value.keyUploadAccept) && !vertexApiKeyMode.value)
const singleOnly = computed(() => pickedType.value === 57)

watch(singleOnly, only => {
  if (only && activeTab.value === 'batch') activeTab.value = 'single'
})

watch([activeTab, vertexApiKeyMode], () => {
  keyRaw.value = ''
})

/** 类型附加字段：随所选分类的 schema；模板基线由后端按命中模板合并。 */
const visibleChannelFields = computed(() => {
  if (!canCollect.value) return []
  return channelFields.value.filter(field => field !== vertexFormatField.value &&
    (!field.visibleWhen || providerModel[field.visibleWhen.key] === field.visibleWhen.equals))
})

// ---- 密钥（无模式切换：模式由 Tab 决定） ----
const keyRaw = ref('')
const readingFiles = ref(false)
const inputRevision = ref(0)
const keyLabel = computed(() => {
  if (vertexApiKeyMode.value) return t(activeTab.value === 'batch' ? 'nasub.channels.tf.vertexApiKeyHint' : 'nasub.channels.tf.vertexApiKey')
  if (vertexJsonMode.value) return t('nasub.channels.tf.vertexJson')
  return t(activeTab.value === 'batch' ? 'nasub.upload.keyListLabel' : 'nasub.upload.keySingleLabel')
})

const keyHint = computed(() => {
  if (vertexApiKeyMode.value) return ''
  const hintKey = currentType.value.keyHintKey
  return hintKey ? t(hintKey) : ''
})
const keyExample = computed(() => {
  if (!pickedType.value) return supplementaryKeyExample(categoryCode.value, activeTab.value)
  if (vertexJsonMode.value) return t('nasub.channels.tf.vertexJsonPlaceholder')
  return activeTab.value === 'batch'
    ? currentType.value.keyPlaceholderMulti ?? ''
    : currentType.value.keyPlaceholderSingle ?? ''
})
const keyPlaceholder = computed(() => activeTab.value === 'batch' && !vertexJsonMode.value
  ? [keyExample.value, keyHint.value].filter(Boolean).join('\n\n')
  : keyExample.value)
watch(canCollect, () => { keyRaw.value = '' })
const uploadKey = computed(() => vertexJsonMode.value ? normalizeVertexUpload(keyRaw.value) : keyRaw.value)
const scannedKeys = computed(() => scanKeys(uploadKey.value))
const keyCheck = computed(() => {
  if (!scannedKeys.value.count) return null
  const raw = uploadKey.value
  if (vertexApiKeyMode.value) return providerTokenStats(raw, 'google')
  if (vertexJsonMode.value) return vertexCredentialStats(raw, claudeVertex.value)
  const validator = currentType.value.keyValidator
  if (validator === 'azure') return azureKeyStats(raw)
  if (validator === 'azureClaude') return azureClaudeKeyStats(raw)
  if (validator === 'bedrock') return bedrockKeyStats(raw)
  return validator ? providerTokenStats(raw, validator) : null
})

const keyErrorText = computed(() => {
  const kc = keyCheck.value
  if (kc?.firstBad) {
    const n = kc.firstBad
    if (vertexJsonMode.value) {
      return t(claudeVertex.value ? 'nasub.upload.vertexClaudeCredentialBad' : 'nasub.upload.vertexCredentialBad', { n })
    }
    if (currentType.value.keyValidator === 'azure') return t('nasub.upload.azureBadLine', { n })
    if (currentType.value.keyValidator === 'azureClaude') return t('nasub.upload.azureClaudeBadLine', { n })
    if (currentType.value.keyValidator === 'vercel') return t('nasub.upload.vercelBadLine', { n })
    if (currentType.value.keyValidator === 'bedrock') return t('nasub.upload.bedrockBadLine', { n })
    return t('nasub.upload.providerKeyBadLine', { n })
  }
  if (activeTab.value === 'single' && scannedKeys.value.count > 1) return t('nasub.upload.singleKeyLimit')
  if (kc && 'incompatible' in kc && kc.incompatible) return t('nasub.upload.bedrockBatchMismatch')
  const keyCount = submissionMode.value === 'batch' ? scannedKeys.value.keys.length : scannedKeys.value.count
  if (keyCount > 500) return t('nasub.upload.tooMany')
  return ''
})

// ---- 出口代理 / RPM 保护 ----
const advancedOpen = ref(false)
const advancedFieldsId = `upload-advanced-${useId()}`
const rpmEnabled = ref(false)
const rpmLimit = ref(1000)
const rpmRamp = ref(5)
const proxyRaw = ref('')

/** 代理示例（socks5 口径）：「填入示例」按钮带入，可改可清空。写公网地址——
 *  服务端拒收内网/回环代理（出口代理由站点去拨），127.0.0.1 填了也提交不了。 */
const PROXY_EXAMPLE = 'socks5://user:pass@proxy.example.com:1080'
const fillProxyExample = () => { proxyRaw.value = PROXY_EXAMPLE }

const proxyLines = computed(() =>
  proxyRaw.value.split(/\r?\n/).map(s => s.trim()).filter(Boolean))

function onFieldSet(key: string, value: unknown) {
  providerModel[key] = value
}

/** 换分类后重置模型，并按 schema 重置动态字段（批次名称保留）。
 *  Vertex 选中即预填部署地区默认值（默认 global + 常用模型专用区域，
 *  对齐 tokenrio Vertex AI · Gemini 分组）。 */
function resetProviderFields() {
  for (const key of Object.keys(providerModel)) delete providerModel[key]
  Object.assign(providerModel, blankProviderModel(channelFields.value))
  if (pickedType.value === 41) {
    providerModel.other = VERTEX_REGION_PREFILL
  }
}

watch([platformId, categoryCode, pickedType], () => {
  pickedModels.value = [...originalModels]
  resetProviderFields()
  keyRaw.value = ''
  resetRelay()
})

/** RPM 回到默认（关闭保护、上限 1000、爬坡 5 分钟）；代理从零填写。 */
function resetRelay() {
  rpmEnabled.value = false
  rpmLimit.value = 1000
  rpmRamp.value = 5
  proxyRaw.value = ''
}

// ---- 提交 ----
const label = ref(retryOfSupply.value ? retryLabel : '')
const batchLabelId = useId()
const submitting = ref(false)

const ready = computed(() =>
  canCollect.value && !catalogLoading.value && !readingFiles.value && scannedKeys.value.count > 0 && !keyErrorText.value &&
  providerFieldsReady(channelFields.value, providerModel))

async function runSubmit() {
  if (!ready.value || submitting.value) return
  const visit = currentVisit()
  submitting.value = true
  try {
    const payload = buildMatchPayload({
      type: pickedType.value,
      categoryCode: retryOfSupply.value ? undefined : categoryCode.value,
      platformId: retryOfSupply.value ? undefined : platformId.value,
      label: label.value,
      key: uploadKey.value,
      mode: submissionMode.value,
      models: pickedModels.value,
      proxy: proxyRaw.value,
      key_mode: currentType.value.uploadKeyMode,
      rpm_limit: rpmEnabled.value ? rpmLimit.value : 0,
      rpm_ramp_minutes: rpmEnabled.value ? rpmRamp.value : 0,
      extra: buildExtra(channelFields.value, providerModel)
    })
    if (!requestId.value) requestId.value = nextRequestId()
    const draftId = requestId.value
    payload.request_id = draftId
    if (retryOfSupply.value > 0) payload.retry_of_supply = retryOfSupply.value
    submitError.value = ''
    const { data } = await startUploadTask(payload)
    if (visit === currentVisit()) track(data)
    // Acceptance may arrive while the user is editing the next batch.
    if (requestId.value === draftId) {
      keyRaw.value = ''
      requestId.value = ''
    }
  } catch(error) {
    if (visit === currentVisit()) {
      submitError.value = error instanceof Error && error.message ? error.message : t('nasub.upload.taskSubmitError')
    }
  } finally {
    if (visit === currentVisit()) submitting.value = false
  }
}

async function submit() {
  if (!canCollect.value || submitting.value) return
  if (proxyLines.value.length > 1) {
    submitError.value = t('nasub.upload.proxySingleLine')
    return
  }
  // JSON 字段的闸门：编辑器是所见即所存的，写坏的文本就留在表单里——提交
  // 这一步逐个校验，有一处不合法就拦下并带到它面前，不拿坏值去请求
  const fields = providerJsonFields(channelFields.value, providerModel, key => t(key))
  const visit = currentVisit()
  if (!await guardJsonFields(fields)) return
  if (visit === currentVisit() && ready.value) await runSubmit()
}

function resetForm() {
  if (claudeVertex.value && vertexJsonMode.value) inputRevision.value++
  keyRaw.value = ''
  label.value = retryOfSupply.value ? retryLabel : ''
  pickedModels.value = [...originalModels]
  resetRelay()
  resetProviderFields()
  requestId.value = ''
}

// 时间戳是本批首次提交的时间，服务器据此生成可重放的默认批次标签。
function nextRequestId(): string {
  const nonce = globalThis.crypto?.randomUUID?.() ?? Math.random().toString(36).slice(2)
  return `${Date.now()}-${nonce}`
}
const requestId = ref('')
// Only retries of the same draft share a request ID after a lost response.
watch([label, keyRaw, readingFiles, platformId, categoryCode, activeTab, pickedModels, proxyRaw, rpmEnabled,
  rpmLimit, rpmRamp, providerModel], () => {
  requestId.value = ''
  submitError.value = ''
}, { deep: true, flush: 'sync' })
</script>

<style lang="scss" scoped>
.upload-page {
  width: 100%;
  max-width: clamp(1180px, 52.5vw, 1340px);
  margin-inline: auto;
}

.form-card {
  container: upload-form / inline-size;
  padding: 20px 24px;
  background: var(--el-bg-color);
  border-radius: var(--ga-radius);
  border: 1px solid var(--el-border-color-lighter);
}

.page-title {
  margin: 0 0 12px;
  font-size: 18px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.upload-tabs {
  margin-bottom: 18px;

  :deep(.el-tabs__header) { margin: 0; }
  :deep(.el-tabs__nav-wrap::after), :deep(.el-tabs__active-bar) { display: none; }
  :deep(.el-tabs__nav) {
    padding: 3px;
    border-radius: 8px;
    background: var(--el-fill-color-light);
  }
  :deep(.el-tabs__item.is-top) {
    height: 32px;
    padding: 0 16px;
    border-radius: 5px;
    color: var(--el-text-color-regular);
  }
  :deep(.el-tabs__item.is-active) {
    color: var(--el-color-primary);
    background: var(--el-bg-color);
    box-shadow: var(--el-box-shadow-lighter);
  }
  :deep(.el-tabs__item.is-disabled) { color: var(--el-text-color-disabled); }
  :deep(.el-tabs__item:focus-visible) { outline: 2px solid var(--el-color-primary); outline-offset: -2px; }
}

.retry-banner {
  margin-bottom: 14px;
}

.el-alert + .upload-grid { margin-top: 14px; }

.upload-grid {
  display: grid;
  grid-template:
    "options credentials" auto
    "actions credentials" 1fr / minmax(0, 11fr) minmax(0, 13fr);
  gap: 20px 28px;
  align-items: start;
  padding: 20px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 12px;

  @container upload-form (max-width: 730px) {
    grid-template: "options" "credentials" "actions" / minmax(0, 1fr);
    row-gap: 14px;
    padding: 14px;
  }
}

.pane { min-width: 0; }
.upload-options { grid-area: options; }
.upload-credentials { grid-area: credentials; }
.batch-key-list :deep(.el-textarea__inner),
.batch-key-list :deep(.json-drop),
.batch-preview {
  // Reserve space for the page header and upload tabs.
  height: clamp(260px, 86svh - 320px, 558px);
  @container upload-form (max-width: 730px) {
    height: clamp(192px, 32svh, 280px);
  }
}
.batch-key-list.gemini-json :deep(.el-textarea__inner) {
  height: clamp(192px, 32svh, 272px);
}
.field-heading { margin-bottom: 8px; font-size: 13px; font-weight: 600; color: var(--el-text-color-primary); }
.claude-credentials > .field-heading { margin: 0 0 8px; }
.claude-credentials .vertex-key-format {
  gap: 8px;
  margin-bottom: 8px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}
.format-hint { margin-top: 12px; }
.vertex-key-format {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
  margin-bottom: 12px;
  color: var(--el-text-color-regular);
  font-size: 13px;

  .el-segmented {
    --el-segmented-item-selected-bg-color: var(--el-bg-color);
    --el-segmented-item-selected-color: var(--el-color-primary);
    max-width: 100%;
  }
  :deep(.el-segmented__item-selected) { box-shadow: var(--el-box-shadow-lighter); }
  :deep(.el-segmented__item-selected.is-focus-visible::before) { outline-color: var(--el-color-primary); }
}
.credential-hint {
  margin: 6px 0 0;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.6;
}
.key-preview {
  min-height: 36px;
  box-sizing: border-box;
  padding: 8px 12px;
  border: 1px solid var(--el-border-color);
  border-radius: var(--el-border-radius-base);
  background: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
  font: 12px/1.6 var(--ga-font-mono, monospace);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.batch-preview { overflow: auto; }

.label-item {
  width: 100%;
  margin-top: 16px;
}

.batch-label-heading {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-bottom: 8px;
  color: var(--el-text-color-primary);
  font-size: 14px;
  line-height: 20px;
}

.batch-label-help {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 0 2px;
  border: 0;
  background: transparent;
  color: var(--el-text-color-secondary);
  font: inherit;
  cursor: help;

  &:hover, &:focus-visible { color: var(--el-color-primary); }
  &:focus-visible { outline: 2px solid currentColor; outline-offset: 2px; }
}

.optional-mark {
  color: var(--el-text-color-secondary);
}

// Azure 三段式逐行校验：统计行（可上传/格式错误/共几行）与首个坏行报错
.key-stats {
  display: flex;
  gap: 10px;
  margin-top: 6px;
  font-size: 12px;

  .key-stat-ok { color: var(--el-color-success); }
  .key-stat-bad { color: var(--el-color-danger); }
  .key-stat-total { color: var(--el-text-color-secondary); }
}

.key-format-error {
  margin: 4px 0 0;
  color: var(--el-color-danger);
  font-size: 12px;
  line-height: 1.4;
}

.provider-fields {
  margin-top: 18px;
  :deep(.el-form-item:last-child) { margin-bottom: 0; }
  :deep(.el-form-item__label) {
    color: var(--el-text-color-primary);
    font-size: 13px;
    font-weight: 600;
  }
}

.advanced-toggle {
  display: grid;
  grid-template-columns: 20px minmax(0, 1fr) 20px;
  align-items: center;
  width: 100%;
  min-height: 44px;
  margin-top: 6px;
  padding: 6px 8px;
  border: solid var(--el-border-color-lighter);
  border-width: 1px 0;
  background: transparent;
  color: var(--el-text-color-primary);
  font: inherit;
  font-size: 13px;
  line-height: 1.5;
  cursor: pointer;

  > span { grid-column: 2; text-align: center; }
  .advanced-arrow { justify-self: end; }
  &:hover { color: var(--el-color-primary); }
  &:focus-visible { outline: 2px solid var(--el-color-primary); outline-offset: 2px; }
}

:global(.upload-advanced-drawer .el-drawer__header) {
  margin-bottom: 0;
  padding: 16px 20px;
  border-bottom: 1px solid var(--el-border-color-lighter);
}

.adv-stack {
  min-width: 0;
  display: flex;
  flex-direction: column;
  align-items: stretch;

  :deep(.el-form-item) {
    display: block;
    width: 100%;
  }

  :deep(.el-form-item__label) {
    display: flex;
    justify-content: flex-start;
    width: 100%;
    height: auto;
    margin-bottom: 8px;
    line-height: 20px;
  }

  :deep(.el-form-item__content) {
    display: flex;
    flex-direction: column;
    align-items: stretch;

    .form-hint { margin-left: 0; margin-top: 4px; }
  }
}

.rpm-block {
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--el-border-color-lighter);
}

.rpm-switch-row {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}

.rpm-switch-label {
  font-size: 13px;
  color: var(--el-text-color-primary);
}

.rpm-item :deep(.el-input-number) { width: 160px; }

.proxy-item { margin-top: 12px; }

.proxy-toolbar {
  display: flex;
  justify-content: flex-end;
  width: 100%;
}

.submit-row {
  grid-area: actions;
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px;

  .el-button + .el-button { margin-inline-start: 0; }
  .el-button--primary { min-width: 108px; }
  @container upload-form (max-width: 730px) {
    padding-top: 12px;
    border-top: 1px solid var(--el-border-color-lighter);
  }
}

</style>
