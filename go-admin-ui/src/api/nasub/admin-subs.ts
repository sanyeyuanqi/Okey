import request from '@/utils/request'
import type { ApiResponse, PageQuery, PageResult } from '@/types/api'

export interface AdminSubAccount {
  userId: number
  username: string
  nickName: string
  status: string
  parentId: number
  parentUsername: string
  parentNickName: string
  channels: number
  /** Cached consumption in USD; null when no reliable conversion is available. */
  usedUsd: number | null
  madeAt: number
}

export function listAdminSubAccounts(query: PageQuery) {
  return request<ApiResponse<PageResult<AdminSubAccount>>>({
    url: '/api/v1/nasub/admin/sub-accounts', method: 'get', params: query
  })
}

/** The server assigns the sub-account role and the fixed initial password. */
export function createAdminSubAccount(data: { username: string; nickName: string; parentId: number }) {
  return request<ApiResponse<number>>({
    url: '/api/v1/nasub/admin/sub-accounts', method: 'post', data
  })
}

/** Parent and role are deliberately absent: editing never changes ownership. */
export function updateAdminSubAccount(id: number, data: { nickName: string; password?: string; status: string }) {
  return request<ApiResponse<unknown>>({
    url: `/api/v1/nasub/admin/sub-accounts/${id}`, method: 'put', data
  })
}
