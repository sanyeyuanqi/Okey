/**
 * 添加供货页的密钥纯逻辑（页面与单测共用）：行扫描 / 去重计数、按粘贴
 * 内容自动识别添加模式、Vertex JSON 凭据的逐段校验、提交体组装。
 * 口径与后端 create.go 对齐：CleanKey 逐行 trim 丢空行、dedupKeys 本批
 * 去重保序、mode 三态、multi_key_mode 仅多密钥聚合携带。
 */

export type UploadMode = 'single' | 'batch' | 'multi_to_single'

// These examples describe configured categories that have no upload adapter.
// They are for display only and do not determine submission type or validation.
const supplementaryKeyExamples = new Map<string, readonly string[]>([
  ['anthropic_enterprise', ['sk-ant-oat01-xxx1', 'sk-ant-oat01-xxx2']],
  ['azure_claude', ['resource-a|key1|2025-04-01-preview', 'resource-b|key2|2025-04-01-preview']],
  ['google_vt_claude', ['example-a', 'example-b'].map(project => JSON.stringify({
    type: 'service_account', project_id: project, private_key: '...', client_email: `service@${project}.iam.gserviceaccount.com`
  }))],
  ['vercel_claude', ['API_KEY_1', 'API_KEY_2']]
])

export function supplementaryKeyExample(code: string, mode: 'single' | 'batch'): string {
  const examples = supplementaryKeyExamples.get(code)
  if (!examples) return ''
  return mode === 'single' ? examples[0]! : examples.join('\n')
}

export interface KeyScan {
  /** 去重后的密钥（保序） */
  keys: string[]
  /** 非空行数 */
  count: number
  /** 本批重复行数 */
  deduped: number
}

/** 按行扫描密钥：trim、丢空行、去重保序（首个出现者胜）。 */
export function scanKeys(raw: string): KeyScan {
  const lines = (raw ?? '').split(/\r?\n/).map(s => s.trim()).filter(Boolean)
  const seen = new Set<string>()
  const keys: string[] = []
  for (const line of lines) {
    if (!seen.has(line)) {
      seen.add(line)
      keys.push(line)
    }
  }
  return { keys, count: lines.length, deduped: lines.length - keys.length }
}

/** Vertex JSON 凭据（非 api_key 模式）：每段密钥须是合法 JSON；返回第一段
 *  非法文本的序号（1 起），全部合法返回 0。 */
export function vertexJsonBadAt(raw: string): number {
  let i = 0
  for (const line of (raw ?? '').split(/\r?\n/)) {
    const s = line.trim()
    if (!s) continue
    i++
    try {
      JSON.parse(s)
    } catch {
      return i
    }
  }
  return 0
}

/** Azure 三段式密钥（资源段|密钥|API版本）逐行校验统计（与后端 parseAzureKey
 *  同口径：每行恰好三段且段段非空；聚合多行的资源段/版本一致性交给后端，
 *  这里只管「形状像不像」）。total 数非空行，ok 数可上传行，firstBad 是第一
 *  处不合规格的行号（1 起，全合法为 0）。 */
export interface KeyStats {
  ok: number
  bad: number
  total: number
  firstBad: number
  /** AWS 代理输入区分缺少字段与地址格式错误。 */
  firstBadKind?: 'shape' | 'url'
}

function checkKeyLines(raw: string, valid: (line: string) => boolean): KeyStats {
  const stats: KeyStats = { ok: 0, bad: 0, total: 0, firstBad: 0 }
  for (const rawLine of raw.split(/\r?\n/)) {
    const line = rawLine.trim()
    if (!line) continue
    stats.total++
    if (valid(line)) {
      stats.ok++
      continue
    }
    stats.bad++
    if (stats.firstBad === 0) stats.firstBad = stats.total
  }
  return stats
}

export function azureKeyStats(raw: string): KeyStats {
  return checkKeyLines(raw, line => {
    const parts = line.split('|').map(part => part.trim())
    if (parts.length !== 3) return false
    const [resource, key, version] = parts as [string, string, string]
    return Boolean(resource) && tokenProvider(resource) !== 'aws' &&
      isBareToken(key) && !tokenProvider(key) && isBareToken(version)
  })
}

/** Foundry's Anthropic endpoint takes a resource name or a complete Foundry URL. */
export function azureClaudeKeyStats(raw: string): KeyStats {
  const resourceName = /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/i
  const foundryUrl = /^https:\/\/[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.services\.ai\.azure\.com(?::443)?(?:\/anthropic(?:\/v1(?:\/messages)?)?)?\/?$/i
  return checkKeyLines(raw, line => {
    const parts = line.split('|').map(part => part.trim())
    if (parts.length !== 2 && parts.length !== 3) return false
    const [resource, key, version] = parts as [string, string, string?]
    return (resourceName.test(resource) || foundryUrl.test(resource)) &&
      isBareToken(key) && !tokenProvider(key) && (version === undefined || isBareToken(version))
  })
}

export type TokenProvider = 'openai' | 'anthropic' | 'openrouter' | 'google' | 'vercel'

function isBareToken(token: string): boolean {
  return Boolean(token) && !/[\s|,{}[\]"\p{Cc}]/u.test(token) && !/^https?:\/\//i.test(token)
}

function tokenProvider(token: string): TokenProvider | 'aws' | 'anthropic_enterprise' | undefined {
  if (token.startsWith('sk-ant-oat')) return 'anthropic_enterprise'
  if (token.startsWith('sk-ant-')) return 'anthropic'
  if (token.startsWith('sk-or-')) return 'openrouter'
  if (token.startsWith('AIza')) return 'google'
  if (token.startsWith('vck_') || token.startsWith('gw_')) return 'vercel'
  if (token.startsWith('sk-proj-') || token.startsWith('sk-svcacct-')) return 'openai'
  if (token.startsWith('ABSK') || /^(AKIA|ASIA)[A-Z0-9]{16}$/.test(token)) return 'aws'
}

/** Examples in the UI use common prefixes. Opaque tokens also work unless
 * their structure or known prefix belongs to a different credential type. */
export function providerTokenStats(raw: string, provider: TokenProvider): KeyStats {
  if (provider === 'vercel') return checkKeyLines(raw, token => /^(?:vck|gw)_[a-zA-Z0-9_-]+$/.test(token))
  return checkKeyLines(raw, line => {
    const identified = tokenProvider(line)
    return isBareToken(line) && (!identified || identified === provider)
  })
}

export function bedrockKeyStats(raw: string, sharedChannel = true): KeyStats & { incompatible?: true } {
  const regionPattern = /^[a-z]{2}(?:-[a-z0-9]+)+-[0-9]+$/
  let scope: string | undefined
  let incompatible = false
  const stats = checkKeyLines(raw, line => {
    const parts = line.split('|')
    const accessKey = parts[0]!
    const provider = tokenProvider(accessKey)
    if ((provider && provider !== 'aws') || !parts.every(isBareToken)) return false
    const apiKey = accessKey.startsWith('ABSK')
    if (apiKey) {
      if (accessKey.length === 4 || parts.length > 2 || (parts.length === 2 && !regionPattern.test(parts[1]!))) return false
    } else if (parts.length !== 2) {
      return false
    }
    const lineScope = apiKey ? `absk:${parts[1] ?? ''}` : 'ak_sk'
    scope ??= lineScope
    incompatible ||= sharedChannel && lineScope !== scope
    return true
  })
  return incompatible ? { ...stats, incompatible: true } : stats
}

export function normalizeVertexUpload(raw: string): string {
  try {
    const decoded = JSON.parse(raw)
    return Array.isArray(decoded) ? decoded.map(entry => JSON.stringify(entry)).join('\n') : JSON.stringify(decoded)
  } catch {
    return raw
  }
}

const googleTokenEndpoints = new Set([
  'https://oauth2.googleapis.com/token',
  'https://accounts.google.com/o/oauth2/token',
  'https://www.googleapis.com/oauth2/v4/token'
])

export function vertexCredentialStats(raw: string, claude = false): KeyStats {
  return checkKeyLines(raw, line => {
    try {
      const decoded = JSON.parse(line)
      if (claude && decoded?.type !== undefined && decoded.type !== 'service_account') return false
      if (claude && decoded?.token_uri && !googleTokenEndpoints.has(decoded.token_uri)) return false
      return decoded && ['project_id', 'private_key', 'client_email'].every(field =>
        typeof decoded[field] === 'string' && decoded[field].trim())
    } catch {
      return false
    }
  })
}

/** 每行填写密钥与接口地址。最终域名匹配由后端使用管理员当前的白名单验证。 */
export function awsClaudeProxyStats(raw: string): KeyStats {
  const st: KeyStats = { ok: 0, bad: 0, total: 0, firstBad: 0 }
  let i = 0
  for (const line of (raw ?? '').split(/\r?\n/)) {
    const s = line.trim()
    if (!s) continue
    i++
    st.total++
    const parts = s.split(/[, \t]+/).filter(Boolean)
    const token = parts[0]?.trim() ?? ''
    const identified = tokenProvider(token)
    const keyOk = parts.length === 2 && isBareToken(token) && (!identified || identified === 'anthropic' || identified === 'aws')
    const baseOk = keyOk && awsClaudeProxyBaseOk(parts[1]!)
    if (baseOk) {
      st.ok++
    } else {
      st.bad++
      if (st.firstBad === 0) {
        st.firstBad = i
        st.firstBadKind = keyOk ? 'url' : 'shape'
      }
    }
  }
  return st
}

function awsClaudeProxyBaseOk(base: string): boolean {
  try {
    const url = new URL(base.includes('://') ? base : 'https://' + base)
    return url.protocol === 'https:' && url.hostname.includes('.') && url.pathname === '/' &&
      !url.username && !url.password && !url.search && !url.hash && !url.port
  } catch {
    return false
  }
}

/** 自动识别添加模式：单行 = 单个、多行 = 批量；限制为 singleOnly 的分类
 *  恒为单个；Vertex JSON 模式按完整 JSON 对象计数（手动粘贴半截
 *  对象不计，落定后自然归单个）。 */
export function autoMode(raw: string, opts: { singleOnly?: boolean; vertexJson?: boolean } = {}): UploadMode {
  if (opts.singleOnly) return 'single'
  if (opts.vertexJson) {
    let objects = 0
    for (const line of (raw ?? '').split(/\r?\n/)) {
      const s = line.trim()
      if (!s) continue
      try {
        JSON.parse(s)
        objects++
      } catch { /* 半截输入不计 */ }
    }
    return objects > 1 ? 'batch' : 'single'
  }
  return scanKeys(raw).count > 1 ? 'batch' : 'single'
}

/** 可接收该分类的站点模板声明的模型，按目录顺序去重。 */
export function modelsOfType(rows: { type: number; models?: string }[], type: number): string[] {
  const names = new Set<string>()
  for (const row of rows) {
    if (row.type !== type) continue
    for (const model of (row.models || '').split(',')) {
      if (model.trim()) names.add(model.trim())
    }
  }
  return [...names]
}

export interface MatchPayloadInput {
  type: number
  categoryCode?: string
  platformId?: number
  label: string
  key: string
  mode: UploadMode
  models: string[]
  /** 出口代理：匹配口径只有共用一行（命中数由系统算出，无行序可对应） */
  proxy?: string
  /** AWS 的密钥形态（bedrock / claude_proxy）：随提交下发，后端按形态
   *  解析密钥（claude_proxy = 每行 密钥,BaseURL）；空 = 类型默认形态 */
  key_mode?: string
  rpm_limit?: number
  rpm_ramp_minutes?: number
  extra?: Record<string, unknown>
}

/** 目标由服务端按接收实例、渠道类型和可选模型确定。 */
export function buildMatchPayload(input: MatchPayloadInput): Record<string, unknown> {
  const payload: Record<string, unknown> = {
    type: input.type,
    label: input.label.trim(),
    // 各站点独立判断是否接收重复密钥，提交时保留原始行。
    key: input.key,
    mode: input.mode,
    models: input.models.join(',')
  }
  if (input.categoryCode) payload.category_code = input.categoryCode
  if (input.platformId != null) payload.platform_id = input.platformId
  if (input.mode === 'multi_to_single') payload.multi_key_mode = 'random'
  if (input.key_mode) {
    payload.key_mode = input.key_mode
  }
  if (input.proxy && input.proxy.trim()) {
    payload.proxy = input.proxy.trim()
  }
  if (input.rpm_limit && input.rpm_limit > 0) {
    payload.rpm_limit = input.rpm_limit
  }
  if (input.rpm_ramp_minutes && input.rpm_ramp_minutes > 0) {
    payload.rpm_ramp_minutes = input.rpm_ramp_minutes
  }
  if (input.extra && Object.keys(input.extra).length > 0) {
    payload.extra = input.extra
  }
  return payload
}
