import request from '@/utils/request'
import type { ApiResponse } from '@/types/api'

/** Endpoints reachable before a session exists. */

/** Captcha image, as a data URI, plus the id to send back with it. */
export function getCodeImg() {
  return request<ApiResponse<{ id: string, data: string }>>({
    url: '/api/v1/captcha',
    method: 'get'
  })
}
