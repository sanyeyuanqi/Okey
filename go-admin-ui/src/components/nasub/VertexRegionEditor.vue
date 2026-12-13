<template>
  <div class="vreg" role="group" :aria-label="t('nasub.upload.vxFooter')" :data-json-field="field">
    <div class="vreg-head">
      <div class="vreg-tabs">
        <button type="button" class="vreg-tab" :aria-pressed="mode === 'visual'" @click="mode !== 'visual' && toVisual()">
          {{ t('nasub.upload.vxVisual') }}
        </button>
        <button type="button" class="vreg-tab" :aria-pressed="mode === 'manual'" @click="mode !== 'manual' && toManual()">
          {{ t('nasub.upload.vxManual') }}
        </button>
      </div>
      <el-button size="small" @click="fillTemplate">{{ t('nasub.upload.vxFillDefault') }}</el-button>
    </div>

    <template v-if="mode === 'visual'">
      <div class="vreg-default">
        <label class="vreg-label" :for="defaultRegionId">{{ t('nasub.upload.vxDefaultRegion') }}</label>
        <el-input :id="defaultRegionId" v-model="def" placeholder="global" />
      </div>
      <div class="vreg-models" role="group" :aria-label="t('nasub.upload.vxModelRegions')">
        <div class="vreg-models-head">
          <span class="vreg-label">{{ t('nasub.upload.vxModelRegions') }}</span>
          <el-button type="primary" link :icon="Plus" @click="rows.push({ model: '', region: '' })">
            {{ t('nasub.upload.vxAddModel') }}
          </el-button>
        </div>
        <div v-for="(r, i) in rows" :key="i" class="vreg-row">
          <el-input v-model="r.model" :aria-label="t('nasub.upload.vxModelPh')" :placeholder="t('nasub.upload.vxModelPh')" />
          <el-input v-model="r.region" :aria-label="t('nasub.upload.vxRegionPh')" :placeholder="t('nasub.upload.vxRegionPh')" />
          <el-button
            class="vreg-trash"
            text
            :icon="Delete"
            :aria-label="`${t('nasub.upload.vxRemove')} ${r.model || i + 1}`"
            :title="t('nasub.upload.vxRemove')"
            @click="rows.splice(i, 1)"
          />
        </div>
      </div>
    </template>

    <div v-else class="vreg-manual">
      <el-input v-model="manual" type="textarea" :rows="4" :aria-label="t('nasub.upload.vxManual')" />
      <p v-if="manualBad" role="alert" class="vreg-bad">{{ t('nasub.upload.vxJsonBad') }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
/**
 * Vertex 部署区域编辑器：可视化编辑默认区域及模型专用区域，手动编辑
 * JSON 原文。存储口径是 JSON 对象字符串
 * （{"default":"global", 模型: 区域, ...}），全空 = 未设置（emit ''，模板
 * 基线生效）。可视化态的改动即改即存；手动态的原文原样上送（后端
 * NormalizeVertexRegion 会把裸区域包成对象）。data-json-field 是保存闸门
 * （guardJsonFields）定位编辑器用的锚点。
 */
import { ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Delete, Plus } from '@element-plus/icons-vue'

interface RegionRow { model: string; region: string }

const props = withDefaults(defineProps<{
  /** JSON 对象字符串；'' = 未设置 */
  modelValue: string
  /** 保存闸门的编辑器定位标记（providerJsonFieldId） */
  field?: string
  /** 模板下发的部署地区基线（「填入模板」用，无则默认 global） */
  templateBaseline?: string
}>(), { field: '', templateBaseline: '' })

const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const { t } = useI18n()
const defaultRegionId = useId()

const mode = ref<'visual' | 'manual'>(props.modelValue && !looksLikeObject(props.modelValue) ? 'manual' : 'visual')
const def = ref('')
const rows = ref<RegionRow[]>([])
const manual = ref(props.modelValue)
const manualBad = ref(props.modelValue !== '' && !looksLikeObject(props.modelValue))
/** 本组件最近一次 emit 的字符串：父级回流的同值不重灌内部状态（避免输入
 *  时行数组重建导致光标/焦点丢失）。 */
let lastEmitted = props.modelValue

function looksLikeObject(v: string): boolean {
  try {
    const parsed: unknown = JSON.parse(v)
    return typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)
  } catch {
    return false
  }
}

function parseInto(v: string): boolean {
  if (!looksLikeObject(v)) return false
  const obj = JSON.parse(v) as Record<string, unknown>
  def.value = typeof obj.default === 'string' ? obj.default : ''
  rows.value = Object.entries(obj)
    .filter(([k, val]) => k !== 'default' && typeof val === 'string')
    .map(([k, val]) => ({ model: k, region: val as string }))
  return true
}

// 外部回填（模板基线合并/换分类重置）：与最近 emit 不同才重灌
watch(() => props.modelValue, v => {
  if (v === lastEmitted) return
  lastEmitted = v
  if (mode.value === 'visual' && parseInto(v)) return
  manual.value = v
  if (!looksLikeObject(v)) mode.value = 'manual'
})

// 初始灌入：合法对象走可视化，否则手动
if (props.modelValue && parseInto(props.modelValue)) {
  mode.value = 'visual'
} else {
  manual.value = props.modelValue
}

/** 序列化可视化状态：default 在前、行次序保持；全空 = 未设置（''）。 */
function serialize(): string {
  const obj: Record<string, string> = {}
  if (def.value.trim()) obj.default = def.value.trim()
  for (const r of rows.value) {
    if (r.model.trim() && r.region.trim()) obj[r.model.trim()] = r.region.trim()
  }
  return Object.keys(obj).length > 0 ? JSON.stringify(obj) : ''
}

function emitVisual(): void {
  lastEmitted = serialize()
  emit('update:modelValue', lastEmitted)
}

function toVisual(): void {
  if (!parseInto(manual.value)) {
    manualBad.value = true
    return
  }
  manualBad.value = false
  mode.value = 'visual'
}

function toManual(): void {
  manual.value = lastEmitted
  mode.value = 'manual'
}

/** 填入模板：模板基线优先，无基线用内置默认区域（global）。 */
function fillTemplate(): void {
  const target = props.templateBaseline.trim() || '{"default":"global"}'
  lastEmitted = target
  emit('update:modelValue', target)
  parseInto(target)
  mode.value = 'visual'
}

watch([def, rows], emitVisual, { deep: true })
watch(manual, v => {
  lastEmitted = v
  manualBad.value = false
  emit('update:modelValue', v)
})
</script>

<style lang="scss" scoped>
.vreg {
  box-sizing: border-box;
  container: vertex-region / inline-size;
  display: grid;
  width: 100%;
  min-width: 0;
  gap: 12px;
  padding: 12px 14px;
  border: 1px solid var(--ga-border-light);
  border-radius: var(--ga-radius-lg);
  background: var(--ga-bg-container);
  line-height: 1.4;
}

.vreg-head,
.vreg-models-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 10px;
}

.vreg-tabs {
  display: inline-flex;
  padding: 2px;
  border: 1px solid var(--ga-border-light);
  border-radius: var(--ga-radius);
  background: var(--ga-bg-subtle);
}

.vreg-tab {
  padding: 4px 10px;
  border: 0;
  border-radius: var(--ga-radius-sm);
  background: transparent;
  color: var(--ga-text-2);
  font: inherit;
  font-size: 13px;
  line-height: 20px;
  cursor: pointer;

  &[aria-pressed='true'] {
    background: var(--ga-bg-container);
    box-shadow: 0 1px 3px rgb(0 0 0 / 10%);
    color: var(--ga-brand);
    font-weight: 600;
  }

  &:focus-visible {
    outline: 2px solid var(--ga-brand);
    outline-offset: -2px;
  }
}

.vreg-default {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr);
  align-items: center;
  gap: 6px 12px;
}

.vreg-label {
  color: var(--ga-text-1);
  font-size: 13px;
  font-weight: 600;
}

.vreg-models {
  display: grid;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--ga-border-light);
}

.vreg-row {
  display: grid;
  grid-template-columns: minmax(0, 3fr) minmax(0, 2fr) auto;
  align-items: center;
  gap: 6px;
}

.vreg-trash {
  width: 32px;
  padding: 0;
  color: var(--ga-text-2);

  &:hover, &:focus-visible { color: var(--el-color-danger); }
}

.vreg-manual :deep(textarea) {
  font-family: var(--ga-font-mono);
}

.vreg-bad {
  margin: 4px 0 0;
  color: var(--el-color-danger);
  font-size: 12px;
}

@container vertex-region (max-width: 360px) {
  .vreg-default { grid-template-columns: 1fr; }

  .vreg-row {
    grid-template-columns: minmax(0, 1fr) auto;
    padding-top: 8px;
    border-top: 1px solid var(--ga-border-light);
  }

  .vreg-row .el-input { grid-column: 1; }
  .vreg-trash { grid-column: 2; grid-row: 1 / 3; }
}
</style>
