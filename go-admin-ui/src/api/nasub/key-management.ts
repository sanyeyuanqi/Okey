import request from '@/utils/request'
import type { ApiResponse } from '@/types/api'

const management = '/api/v1/nasub/key-management'
const channels = '/api/v1/nasub/channels'

export interface AmountSync {
  available: boolean
  state: 'idle' | 'queued' | 'running' | 'done' | 'failed'
  last_sync_at: number
  next_sync_at: number
  interval_seconds: number
  requested_at: number
  finished_at: number
}

export function amountSync(method: 'get' | 'post') {
  return request<ApiResponse<AmountSync>>({ url: management + '/amount-sync', method })
}

export function tagKeys(ids: number[], tag: string) {
  return request<ApiResponse<unknown>>({ url: channels + '/batch-tag', method: 'post', data: { ids, tag }})
}

export function setSettlementNote(id: number, note: string) {
  return request<ApiResponse<unknown>>({ url: management + '/' + id + '/settlement-note', method: 'post', data: { settlement_note: note }})
}

export function syncKeyPriority(id: number, boost?: boolean) {
  const action = boost === undefined ? '/recalculate-priority' : '/boost'
  return request<ApiResponse<{ priority_boost: boolean; all_synced: boolean }>>({
    url: channels + '/' + id + action, method: 'post', data: boost === undefined ? undefined : { enabled: boost }
  })
}

type PushResult = { pending_pools?: number[] } | null
export function resetKeyRedirects(id: number) {
  return request<ApiResponse<PushResult>>({ url: management + '/' + id + '/redirects', method: 'post' })
}

export function deleteManagedKey(id: number) {
  return request<ApiResponse<PushResult>>({ url: management + '/' + id, method: 'delete' })
}
