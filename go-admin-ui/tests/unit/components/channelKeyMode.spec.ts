import { describe, it, expect } from 'vitest'
import {
  scanKeys, autoMode, vertexJsonBadAt, azureKeyStats, azureClaudeKeyStats, providerTokenStats, awsClaudeProxyStats,
  bedrockKeyStats, normalizeVertexUpload, vertexCredentialStats, buildMatchPayload, modelsOfType
} from '@/constants/channelKeyMode'

/**
 * 添加供货页的密钥纯逻辑：行扫描 / 去重与后端 dedupKeys 同口径，模式
 * 自动识别（单行=单个、多行=批量、Vertex JSON 按对象计数、singleOnly 恒
 * 单个），提交体与后端 CreateRequest 字段一一对应。
 */

describe('scanKeys', () => {
  it('trim、丢空行、保序去重并计数', () => {
    const r = scanKeys('  a \n\n b \na\n')
    expect(r.keys).toEqual(['a', 'b'])
    expect(r.count).toBe(3) // 非空行
    expect(r.deduped).toBe(1)
  })

  it('空输入得空清单', () => {
    expect(scanKeys('').keys).toEqual([])
    expect(scanKeys('  \n \n').count).toBe(0)
  })
})

describe('autoMode', () => {
  it('单行 = 单个，多行 = 批量', () => {
    expect(autoMode('sk-1')).toBe('single')
    expect(autoMode('sk-1\nsk-2')).toBe('batch')
    expect(autoMode('')).toBe('single')
  })

  it('显式限定 singleOnly 时恒为单个', () => {
    expect(autoMode('k1\nk2', { singleOnly: true })).toBe('single')
  })

  it('Vertex JSON 模式按完整对象计数：一个 = 单个，两个 = 批量', () => {
    const obj = '{"type":"service_account"}'
    expect(autoMode(obj, { vertexJson: true })).toBe('single')
    expect(autoMode(`${obj}\n${obj}`, { vertexJson: true })).toBe('batch')
    // 半截对象不计：落定前归单个
    expect(autoMode('{"type":', { vertexJson: true })).toBe('single')
  })
})

describe('vertexJsonBadAt', () => {
  it('逐段校验，返回第一段非法的序号（1 起）', () => {
    expect(vertexJsonBadAt('{"a":1}\n{"b":2}')).toBe(0)
    expect(vertexJsonBadAt('{"a":1}\nnot-json')).toBe(2)
    expect(vertexJsonBadAt('')).toBe(0)
    expect(vertexJsonBadAt('\n \n{"a":1}')).toBe(0) // 空行跳过
  })
})

describe('model selection and upload payload', () => {
  it('combines models from all accepting templates of the chosen type', () => {
    expect(modelsOfType([
      { type: 1, models: 'm1,m2' }, { type: 14, models: 'other' },
      { type: 1, models: 'm2, m3' }
    ], 1)).toEqual(['m1', 'm2', 'm3'])
  })

  it('sends a selected model subset and lets the server select destinations', () => {
    const payload = buildMatchPayload({ type: 1, label: ' A ', key: 'k', mode: 'single', models: ['m1', 'm2'] })
    expect(payload).toEqual({ type: 1, label: 'A', key: 'k', mode: 'single', models: 'm1,m2' })
  })

  it('passes configured provider and relay options', () => {
    const payload = buildMatchPayload({
      type: 33, key: 'sample', label: '', mode: 'single', models: [], key_mode: 'bedrock',
      proxy: '  https://example.org  ', rpm_limit: 100, rpm_ramp_minutes: 3,
      extra: { other: '2025-04-01-preview' }
    })
    expect(payload).toMatchObject({
      key_mode: 'bedrock', proxy: 'https://example.org', rpm_limit: 100, rpm_ramp_minutes: 3,
      extra: { other: '2025-04-01-preview' }
    })
  })

  it('preserves repeated batch keys so each destination can apply its own policy', () => {
    const payload = buildMatchPayload({ type: 1, categoryCode: 'openai_gpt', label: '', key: 'a\nb\na\n', mode: 'multi_to_single', models: [] })
    expect(payload).toEqual({ type: 1, category_code: 'openai_gpt', label: '', key: 'a\nb\na\n', mode: 'multi_to_single', multi_key_mode: 'random', models: '' })
  })
})

// Azure 三段式密钥（资源段|密钥|API版本）逐行校验：口径与后端 parseAzureKey
// 一致——恰好三段且段段非空；完整地址作首段、地区作首段都放行，聚合多行
// 的一致性由后端把关。统计行（可上传/格式错误/共几行）直接驱动上号页的
// 实时展示与提交闸门。
describe('azureKeyStats', () => {
  it('混合行统计：可上传/格式错误/总行数 + 首个坏行号', () => {
    const st = azureKeyStats(
      'resource-a|key1|2025-04-01-preview\nhttps://x.services.ai.azure.com|key2|v\nbad||x\neastus|key4|v'
    )
    expect(st).toEqual({ ok: 3, bad: 1, total: 4, firstBad: 3 })
  })

  it('空文本全零；两段/四段/空段都算格式错误', () => {
    expect(azureKeyStats('')).toEqual({ ok: 0, bad: 0, total: 0, firstBad: 0 })
    expect(azureKeyStats('a|b')).toEqual({ ok: 0, bad: 1, total: 1, firstBad: 1 })
    expect(azureKeyStats('a|b|c|d')).toEqual({ ok: 0, bad: 1, total: 1, firstBad: 1 })
    expect(azureKeyStats('a||c')).toEqual({ ok: 0, bad: 1, total: 1, firstBad: 1 })
  })
})

describe('provider credentials', () => {
  it('accepts Foundry resources and Claude endpoint paths with an optional API version', () => {
    const keys = [
      'my-foundry|local-fixture',
      'https://my-foundry.services.ai.azure.com:443/anthropic/v1/messages/|local-fixture|2024-01-01',
      'https://other.example.invalid/anthropic|local-fixture',
      'https://my-foundry.services.ai.azure.com/custom-path|local-fixture',
      'my-foundry|local-fixture|'
    ]
    expect(azureClaudeKeyStats(keys.join('\n'))).toEqual({ ok: 2, bad: 3, total: 5, firstBad: 3 })
  })

  it('recognizes both Vercel Gateway prefixes and rejects other token formats', () => {
    expect(providerTokenStats('vck_example-1\ngw_example_2\nopaque\nvck_\nvck_bad.path', 'vercel'))
      .toEqual({ ok: 2, bad: 3, total: 5, firstBad: 3 })
  })

  it('limits Vertex Claude credentials to service accounts with Google token endpoints', () => {
    const account = { project_id: 'example', private_key: 'fixture', client_email: 'example@invalid' }
    const entries = [
      account, { ...account, type: 'service_account', token_uri: 'https://oauth2.googleapis.com/token' },
      { ...account, token_uri: 'https://accounts.google.com/o/oauth2/token' },
      { ...account, token_uri: 'https://www.googleapis.com/oauth2/v4/token' },
      { ...account, type: 'authorized_user' }, { ...account, token_uri: 'https://other.example.invalid/token' }
    ]
    expect(vertexCredentialStats(entries.map(entry => JSON.stringify(entry)).join('\n'), true))
      .toEqual({ ok: 4, bad: 2, total: 6, firstBad: 5 })
  })

  it('flags obvious provider and structure mismatches while accepting opaque tokens', () => {
    expect(providerTokenStats('sk-aaa\nopaque-token\nsk-ant-wrong\nresource|key|version', 'openai'))
      .toEqual({ ok: 2, bad: 2, total: 4, firstBad: 3 })
    expect(providerTokenStats('AIza-example', 'google').bad).toBe(0)
    expect(providerTokenStats('sk-proj-example', 'openrouter').bad).toBe(1)
  })

  it('accepts Bedrock API keys with optional regions and keeps shared channel credentials compatible', () => {
    expect(bedrockKeyStats('access|secret\naccess|secret|us-gov-west-1\nABSK-test\nABSK-test|us-east-1\naccess|secret|sessionToken\nabc', false))
      .toEqual({ ok: 3, bad: 3, total: 6, firstBad: 2 })
    expect(bedrockKeyStats('ABSK\nABSK|us-east-1\nABSK-one|bad').bad).toBe(3)
    expect(bedrockKeyStats('ABSK-one\nABSK-two')).toEqual({ ok: 2, bad: 0, total: 2, firstBad: 0 })
    expect(bedrockKeyStats('ABSK-one\nABSK-two|us-east-1').incompatible).toBe(true)
    expect(bedrockKeyStats('ABSK-one|us-east-1\nABSK-two|us-east-1'))
      .toEqual({ ok: 2, bad: 0, total: 2, firstBad: 0 })
    expect(bedrockKeyStats('ABSK-one|us-east-1\nABSK-two|us-west-2').incompatible).toBe(true)
    expect(bedrockKeyStats('access|secret\nABSK-one|us-east-1').incompatible).toBe(true)
  })

  it('normalizes a JSON array and rejects a Vertex credential missing required fields', () => {
    const credential = { project_id: 'test-project', private_key: 'fixture', client_email: 'example@invalid' }
    const raw = normalizeVertexUpload(JSON.stringify([credential, {}], null, 2))
    expect(raw).toBe(JSON.stringify(credential) + '\n{}')
    expect(vertexCredentialStats(raw)).toEqual({ ok: 1, bad: 1, total: 2, firstBad: 2 })
  })
})

// 代理地址按形状校验，域名白名单由后端在上传时检查。
describe('awsClaudeProxyStats', () => {
  it('混合行统计 + 区分坏行原因', () => {
    const st = awsClaudeProxyStats(
      'abc\nsk-ant-xxx,https://bedrock-mantle.us-east-1.api.aws\nsk-ant-yyy,https://example.com/path'
    )
    expect(st).toEqual({ ok: 1, bad: 2, total: 3, firstBad: 1, firstBadKind: 'shape' })
    const invalid = awsClaudeProxyStats('sk-ant-yyy,http://example.com')
    expect(invalid.firstBadKind).toBe('url')
  })

  it('合法写法放行：逗号/空格分隔、scheme 可省、region 任意', () => {
    expect(awsClaudeProxyStats('sk-ant-a,https://bedrock-mantle.us-east-1.api.aws').ok).toBe(1)
    expect(awsClaudeProxyStats('sk-ant-a bedrock-runtime.us-east-1.amazonaws.com').ok).toBe(1)
    expect(awsClaudeProxyStats('sk-ant-a,aws-external-anthropic.eu-west-1.api.aws').ok).toBe(1)
    expect(awsClaudeProxyStats('sk-ant-a,https://custom.example.com').ok).toBe(1)
    expect(awsClaudeProxyStats('sk-ant-a,https://custom.example.com?query=1').ok).toBe(0)
    expect(awsClaudeProxyStats('sk-ant-a').ok).toBe(0)
  })
})
