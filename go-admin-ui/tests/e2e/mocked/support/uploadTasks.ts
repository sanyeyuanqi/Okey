import { expect, type Page } from '@playwright/test'
import type { ChannelUploadTask } from '../../../../src/api/nasub'
import { json } from './crud'

export async function mockUploadTasks(page: Page) {
  const uploads: Record<string, unknown>[] = []
  const tasks = new Map<string, ChannelUploadTask>()
  await page.route('**/api/v1/nasub/channels?upload_tasks=1', route => {
    expect(route.request().method()).toBe('POST')
    return route.fulfill(json({ code: 200, data: [...tasks.values()].reverse() }))
  })
  await page.route('**/api/v1/nasub/channels?upload_task=*', route => {
    expect(route.request().method()).toBe('POST')
    const task = tasks.get(new URL(route.request().url()).searchParams.get('upload_task')!)
    expect(task).toBeDefined()
    return route.fulfill(json({ code: 200, data: task }))
  })
  await page.route('**/api/v1/nasub/channels?async=1', route => {
    expect(route.request().method()).toBe('POST')
    const body = route.request().postDataJSON()
    expect(typeof body.request_id).toBe('string')
    uploads.push(body)
    const previous = tasks.get(body.request_id)
    if (!previous || (previous.status === 'failed' && previous.retryable)) {
      tasks.set(body.request_id, {
        request_id: body.request_id, status: 'pending', label: body.label || '', category_code: body.category_code || '',
        submitted_at: new Date().toISOString(), key_count: body.mode === 'single' ? 1 : String(body.key).trim().split('\n').length
      })
    }
    return route.fulfill(json({ code: 200, data: tasks.get(body.request_id) }))
  })
  return { uploads, tasks }
}
