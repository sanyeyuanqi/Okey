import request from '@/utils/request'
import type { ApiResponse } from '@/types/api'

export interface SupplierGroup {
  id: number
  name: string
  supplierCount: number
  seriesCount?: number
  modelCount?: number
}

export function listSupplierGroups(includeQuoteCounts = false) {
  return request<ApiResponse<SupplierGroup[]>>({
    url: '/api/v1/nasub/supplier-groups',
    method: 'get',
    params: includeQuoteCounts ? { includeQuoteCounts: true } : undefined
  })
}

export function createSupplierGroup(data: { name: string }) {
  return request<ApiResponse<unknown>>({
    url: '/api/v1/nasub/supplier-groups',
    method: 'post',
    data
  })
}

export function updateSupplierGroup(id: number, data: { name: string }) {
  return request<ApiResponse<unknown>>({
    url: '/api/v1/nasub/supplier-groups/' + id,
    method: 'put',
    data
  })
}

export function assignSupplierGroup(userId: number, data: { groupId: number }) {
  return request<ApiResponse<unknown>>({
    url: '/api/v1/nasub/supplier-groups/members/' + userId,
    method: 'put',
    data
  })
}
