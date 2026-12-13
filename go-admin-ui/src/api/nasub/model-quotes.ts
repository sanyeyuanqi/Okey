import request from '@/utils/request'
import type { ApiResponse } from '@/types/api'

export type PriceUnit = 'discount' | 'cny_per_usd'
export type PriceMode = 'flat' | 'tiered'
export interface QuoteTier { fromAmount: number; rate: number }
export interface ModelQuote {
  id: number
  groupId: number
  channelType: number
  model: string
  rate: number
  priceUnit?: PriceUnit
  priceMode?: PriceMode
  tiers?: QuoteTier[]
  actor?: string
  batchId?: string
  effectiveFrom: string
  effectiveTo: string | null
  note: string
  updatedAt: string
}
export interface ModelQuoteHistory extends Omit<ModelQuote, 'updatedAt'> {
  quoteId: number
  oldEndDate: string | null
  action: 'created' | 'end_date'
  actor: string
  createdAt: string
}
export interface ModelQuoteOption { channelType: number; models: string[] }
export interface ModelQuoteCreate {
  groupId: number
  channelType: number
  model: string
  rate: number
  effectiveFrom: string
  effectiveTo: string | null
  note: string
}
export interface ModelQuoteBatchCreate extends Omit<ModelQuoteCreate, 'groupId' | 'model'> {
  groupIds: number[]
  models: string[]
  priceUnit: PriceUnit
  priceMode: PriceMode
  tiers: QuoteTier[]
}

export function listModelQuotes(groupId: number) {
  return request<ApiResponse<ModelQuote[]>>({ url: '/api/v1/nasub/model-quotes', method: 'get', params: { groupId }})
}
export function listModelQuoteOptions() {
  return request<ApiResponse<ModelQuoteOption[]>>({ url: '/api/v1/nasub/model-quotes/options', method: 'get' })
}
export function createModelQuote(data: ModelQuoteCreate | ModelQuoteBatchCreate) {
  return request<ApiResponse<unknown>>({ url: '/api/v1/nasub/model-quotes', method: 'post', data })
}
export function updateModelQuoteEndDate(id: number, effectiveTo: string | null, quoteIds?: number[]) {
  return request<ApiResponse<unknown>>({ url: `/api/v1/nasub/model-quotes/${id}/end-date`, method: 'put', data: quoteIds ? { effectiveTo, quoteIds } : { effectiveTo }})
}
export function listModelQuoteHistory(groupId: number) {
  return request<ApiResponse<ModelQuoteHistory[]>>({ url: '/api/v1/nasub/model-quotes/history', method: 'get', params: { groupId }})
}
