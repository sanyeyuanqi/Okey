/**
 * 供应商 schema 注册表（模板/上号两处动态表单的唯一数据源）。
 *
 * 目录与 go-admin 的 models.AllowedChannelTypes 白名单一一对应：大厂官方
 * 渠道（国外 + 智谱）；字段浓缩自 new-api 各类型的渠道配置。模板表单按
 * baseUrlInChannel 决定地址是否在模板层出现（Azure 的 endpoint 逐资源
 * 不同，随密钥走上号层）；上号表单按 fields 渲染密钥及与其绑定的类型
 * 附加配置（other/settings/organization/base_url），提交时按 target 组装
 * extra。增删供应商只改这份注册表（后端同步改白名单）。
 */
import type { JsonFieldRef } from '@/composables/jsonFieldGuard'
import type { TokenProvider } from './channelKeyMode'

export type ProviderCategory = 'overseas' | 'domestic'

export interface ProviderFieldOption {
  value: string
  /** i18n 键（nasub.channels.tf.*） */
  labelKey?: string
  /** 技术名词直出，如 invoke_model / mantle */
  label?: string
}

export interface ProviderField {
  /** form model 键 */
  key: string
  /** buildPayload 落点：other / settings / openai_organization */
  target: 'other' | 'settings' | 'organization' | 'base_url'
  /** target=settings 时的键名，如 vertex_key_type */
  settingKey?: string
  widget: 'input' | 'radio' | 'switch' | 'vertexRegion'
  /** i18n 键（nasub.channels.tf.*） */
  labelKey: string
  placeholderKey?: string
  placeholder?: string
  /** i18n 键：字段下方的说明行（无则不渲染） */
  hintKey?: string
  required?: boolean
  /** 上传时由接收模板提供，已有渠道仍可查看和调整。 */
  editOnly?: boolean
  options?: ProviderFieldOption[]
  /** 条件显隐：model[visibleWhen.key] === visibleWhen.equals 才渲染 */
  visibleWhen?: { key: string; equals: string }
}

export interface NasubChannelType {
  id: number
  name: string
  code?: string
  category: ProviderCategory
  /** 地址随密钥走上号层（仅 Azure：endpoint 逐资源不同且与 API 版本一起
   *  编进三段式密钥的第一/第三段），模板层不再出现 */
  baseUrlInChannel?: boolean
  /** 上号表单的动态字段（密钥 + 与密钥绑定的类型附加配置） */
  fields: ProviderField[]
  /** 显示在密钥输入框或预览下方的格式说明 i18n 键。 */
  keyHintKey?: string
  /** 密钥输入占位（单个上传）：类型专属格式示例，空 = 通用占位 */
  keyPlaceholderSingle?: string
  /** 密钥输入占位（批量/聚合）：一行一把的多行示例，\n 换行 */
  keyPlaceholderMulti?: string
  /** 密钥实时校验器（上号页逐行统计与报错）。 */
  keyValidator?: 'azure' | 'azureClaude' | 'bedrock' | TokenProvider
  /** 该分类提交到上传接口时使用的 key_mode。 */
  uploadKeyMode?: string
  /** 密钥支持文件上传（Vertex 的服务账号 JSON）：accept 值 */
  keyUploadAccept?: string
}

export const PROVIDER_CATEGORY_ORDER: ProviderCategory[] = ['overseas', 'domestic']

/** Vertex 部署区域的内置默认值（模板未配置区域基线时，「填入默认值」按钮用它）。 */
export const DEFAULT_VERTEX_REGION = '{"default":"global"}'
export const VERTEX_CLAUDE_REGION = '{"default":"us-east5"}'

const vertexRegionField: ProviderField = {
  key: 'other', target: 'other', widget: 'vertexRegion',
  labelKey: 'nasub.channels.tf.vertexRegion', required: true
}

const vertexKeyTypeField: ProviderField = {
  key: 'vertexKeyType', target: 'settings', settingKey: 'vertex_key_type', widget: 'radio',
  labelKey: 'nasub.channels.tf.vertexKeyType', required: true,
  options: [
    { value: 'json', labelKey: 'nasub.channels.tf.vertexJson' },
    { value: 'api_key', labelKey: 'nasub.channels.tf.vertexApiKey' }
  ]
}

const vertexProjectField: ProviderField = {
  key: 'vertexProjectId', target: 'settings', settingKey: 'vertex_project_id', widget: 'input',
  labelKey: 'nasub.channels.tf.vertexProjectId', placeholder: 'my-cloud-project',
  visibleWhen: { key: 'vertexKeyType', equals: 'api_key' }
}

const vertexCredentials = {
  keyHintKey: 'nasub.channels.tf.vertexKeyHint',
  keyUploadAccept: '.json,application/json',
  keyPlaceholderSingle: 'AQ.example1',
  keyPlaceholderMulti: 'AQ.example1\nAQ.example2'
}

export const CHANNEL_TYPE_CATALOG: NasubChannelType[] = [
  {
    id: 1,
    name: 'OpenAI',
    code: 'openai_gpt',
    category: 'overseas',
    // 对齐 tokenrio：OpenAI 上号只有密钥本身（sk-...，走官方地址），组织等
    // 附加配置不再作为表单字段
    fields: [],
    keyHintKey: 'nasub.channels.tf.openaiKeyHint',
    keyPlaceholderSingle: 'sk-...',
    keyPlaceholderMulti: 'sk-xxx1\nsk-xxx2',
    keyValidator: 'openai'
  },
  {
    id: 3,
    name: 'Azure GPT',
    code: 'azure_gpt',
    category: 'overseas',
    baseUrlInChannel: true,
    // 密钥是三段式「资源段|密钥|API版本」（资源段=资源名/完整地址/地区，
    // 后端 parseAzureKey 解析成渠道级 base_url，版本进 extra.other）——
    // 地址/版本/Responses 版本都不再是表单字段，全部随密钥走
    fields: [],
    keyHintKey: 'nasub.channels.tf.azureKeyHint',
    // 三段式密钥的占位示例（批量多行 / 单个单行），格式与后端 parseAzureKey 同一口径
    keyPlaceholderSingle: 'citoai-xxx|ApiKey|2025-04-01-preview',
    keyPlaceholderMulti: 'resource-a|key1|2025-04-01-preview\nresource-a|key2|2025-04-01-preview',
    keyValidator: 'azure'
  },
  {
    id: 14,
    name: 'Anthropic',
    code: 'anthropic_claude',
    category: 'overseas',
    // 对齐 tokenrio「官方 API」：只有密钥本身（sk-ant-...，走官方地址）
    fields: [],
    keyHintKey: 'nasub.channels.tf.anthropicKeyHint',
    keyPlaceholderSingle: 'sk-ant-...',
    keyPlaceholderMulti: 'sk-ant-xxx1\nsk-ant-xxx2',
    keyValidator: 'anthropic'
  },
  {
    id: 20,
    name: 'OpenRouter',
    code: 'openrouter_claude',
    category: 'overseas',
    // 对齐 tokenrio 默认分组：只有密钥本身（sk-or-v1-...，系统自动走官方地址）
    fields: [],
    keyHintKey: 'nasub.channels.tf.openrouterKeyHint',
    keyPlaceholderSingle: 'sk-or-v1-...',
    keyPlaceholderMulti: 'sk-or-v1-xxx1\nsk-or-v1-xxx2',
    keyValidator: 'openrouter'
  },
  {
    id: 24,
    name: 'Gemini',
    code: 'google_as_gemini',
    category: 'overseas',
    // 对齐 tokenrio「AI Studio · Gemini」：只有密钥本身（AIza...，走 Google
    // AI Studio 官方地址），URL 版本由 new-api 系统设置按模型下发
    fields: [],
    keyHintKey: 'nasub.channels.tf.geminiKeyHint',
    keyPlaceholderSingle: 'AIza...',
    keyPlaceholderMulti: 'AIza-xxx1\nAIza-xxx2',
    keyValidator: 'google'
  },
  {
    id: 33,
    name: 'AWS',
    code: 'aws_bedrock',
    category: 'overseas',
    fields: [],
    uploadKeyMode: 'bedrock',
    keyHintKey: 'nasub.channels.tf.awsBedrockHint',
    keyPlaceholderSingle: 'AKIAxxx1|secret1',
    keyPlaceholderMulti: 'AKIAxxx1|secret1\nAKIAxxx2|secret2\n\nABSKxxx3|us-east-1',
    keyValidator: 'bedrock'
  },
  {
    id: 41,
    name: 'Vertex AI',
    code: 'google_vt_gemini',
    category: 'overseas',
    fields: [vertexKeyTypeField, vertexRegionField],
    ...vertexCredentials
  },
  {
    id: 10003, name: 'Azure Claude', code: 'azure_claude', category: 'overseas',
    baseUrlInChannel: true, fields: [], keyValidator: 'azureClaude',
    keyHintKey: 'nasub.channels.tf.azureClaudeKeyHint',
    keyPlaceholderSingle: 'resource-a|ApiKey',
    keyPlaceholderMulti: 'resource-a|key1\nresource-a|key2'
  },
  {
    id: 10041, name: 'Vertex AI Claude', code: 'google_vt_claude', category: 'overseas',
    fields: [vertexKeyTypeField, vertexProjectField, { ...vertexRegionField, editOnly: true }],
    ...vertexCredentials
  },
  {
    id: 10014, name: 'Vercel Claude', code: 'vercel_claude', category: 'overseas',
    fields: [], keyValidator: 'vercel', keyHintKey: 'nasub.channels.tf.vercelKeyHint',
    keyPlaceholderSingle: 'vck_...', keyPlaceholderMulti: 'vck_example1\nvck_example2'
  }
]

/** id → 目录项；未收录的类型（存量旧渠道）也能显示编号。 */
const BY_ID = new Map(CHANNEL_TYPE_CATALOG.map(t => [t.id, t]))
const categoryNames = new Map(CHANNEL_TYPE_CATALOG.map(type => [type.code, type.name]))

export function modelCategoryName(category: { code?: string; name?: string; displayName?: string; display_name?: string }, t: (key: string) => string) {
  const override = category.displayName || category.display_name
  if (override) return override
  if (category.code === 'anthropic_claude') return t('modelQuotes.editor.anthropicOfficial')
  return categoryNames.get(category.code) || category.name || category.code || '—'
}

export function channelCategoryName(row: { category_code?: string; category_name?: string; category_display_name?: string }, t: (key: string) => string) {
  return modelCategoryName({ code: row.category_code, name: row.category_name, displayName: row.category_display_name }, t)
}

export function channelTypeOf(id: number): NasubChannelType {
  return BY_ID.get(id) ?? { id, name: `Type ${id}`, category: 'overseas', fields: [] }
}

/** 按 schema 的 target 组装上号 extra：空值不送，settings 收集为一个 JSON 字符串。 */
export function buildExtra(fields: ProviderField[], model: Record<string, unknown>): Record<string, unknown> | undefined {
  const extra: Record<string, unknown> = {}
  const settings: Record<string, unknown> = {}
  const visible = (f: ProviderField) => !f.visibleWhen || model[f.visibleWhen.key] === f.visibleWhen.equals
  for (const f of fields) {
    if (!visible(f)) continue
    const v = model[f.key]
    const s = typeof v === 'string' ? v.trim() : v
    // 开关（settings 布尔）显式提交 false：否则「关掉开关再保存」会被跳过，
    // 远端永远保持 true——false 必须可表达。字符串空值仍跳过（留空=不动）。
    if (s === '' || s === undefined || s === null) continue
    if (s === false && !(f.widget === 'switch' && f.target === 'settings')) continue
    if (f.target === 'other') extra.other = s
    else if (f.target === 'organization') extra.openai_organization = s
    else if (f.target === 'base_url') extra.base_url = s
    else if (f.target === 'settings' && f.settingKey) settings[f.settingKey] = s
  }
  if (Object.keys(settings).length > 0) extra.settings = JSON.stringify(settings)
  return Object.keys(extra).length > 0 ? extra : undefined
}

/** 上号必填项是否齐了（含条件显隐字段）。 */
export function providerFieldsReady(fields: ProviderField[], model: Record<string, unknown>): boolean {
  const visible = (f: ProviderField) => !f.visibleWhen || model[f.visibleWhen.key] === f.visibleWhen.equals
  return fields.every(f => !f.required || !visible(f) || String(model[f.key] ?? '').trim() !== '')
}

/** 上号动态字段的初始 model（切换模板时重置用）。 */
export function blankProviderModel(fields: ProviderField[]): Record<string, unknown> {
  const model: Record<string, unknown> = {}
  for (const f of fields) model[f.key] = f.widget === 'switch' ? false : f.options ? f.options[0]?.value ?? '' : ''
  return model
}

/** 类型附加字段里的 JSON 编辑框在页面上的定位 id（编辑器的 data-json-field
 *  与保存闸门共用）。带上前缀：同一个表单里还有模型映射那类字段。 */
export const providerJsonFieldId = (key: string) => `pf:${key}`

/** 类型附加字段里渲染成 JSON 编辑框的那些（当前只有 Vertex 的部署区域），
 *  按保存闸门要的形状列出。reveal 由调用方按自己的布局补——上号页在右栏、
 *  修改弹窗在「路由与映射」Tab。 */
export function providerJsonFields(
  fields: ProviderField[],
  model: Record<string, unknown>,
  label: (labelKey: string) => string
): JsonFieldRef[] {
  return fields
    .filter(f => f.widget === 'vertexRegion' && (!f.visibleWhen || model[f.visibleWhen.key] === f.visibleWhen.equals))
    .map(f => ({
      field: providerJsonFieldId(f.key),
      value: String(model[f.key] ?? ''),
      name: label(f.labelKey),
      example: DEFAULT_VERTEX_REGION
    }))
}
