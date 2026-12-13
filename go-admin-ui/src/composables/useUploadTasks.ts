import { onDeactivated, onUnmounted, ref } from 'vue'
import { getUploadTask, type ChannelUploadTask } from '@/api/nasub'

const inProgress = (task: ChannelUploadTask) => task.status === 'pending' || task.status === 'running'

export function useUploadTasks() {
  const tasks = ref<ChannelUploadTask[]>([])
  const refreshFailed = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  let generation = 0
  let checking = false

  function merge(incoming: ChannelUploadTask[]) {
    const byId = new Map(tasks.value.map(task => [task.request_id, task]))
    for (const task of incoming) {
      const old = byId.get(task.request_id)
      if (old) {
        const age = Date.parse(task.submitted_at) - Date.parse(old.submitted_at)
        if (age < 0) continue
        if (age === 0 && !inProgress(old) && inProgress(task)) continue
        if (age === 0 && old.status === 'running' && task.status === 'pending') continue
      }
      byId.set(task.request_id, task)
    }
    tasks.value = [...byId.values()]
      .sort((a, b) => Date.parse(b.submitted_at) - Date.parse(a.submitted_at))
      .filter((task, index) => index < 20 || inProgress(task))
  }

  function schedule() {
    clearTimeout(timer)
    if (checking || !tasks.value.some(inProgress)) return
    timer = setTimeout(refresh, refreshFailed.value ? 5000 : 1500)
  }

  // Manual refresh and reconnect must only poll tasks submitted during this visit.
  async function refresh() {
    if (checking) return
    const pending = tasks.value.filter(inProgress)
    if (!pending.length) return
    checking = true
    const version = generation
    try {
      const updates = await Promise.allSettled(pending.map(task => getUploadTask(task.request_id)))
      if (version !== generation) return
      const next: ChannelUploadTask[] = []
      const missing = new Set<string>()
      let failed = false
      updates.forEach((update, i) => {
        if (update.status === 'fulfilled') next.push(update.value.data)
        else if (update.reason?.status === 404) missing.add(pending[i].request_id)
        else failed = true
      })
      tasks.value = tasks.value.filter(task => !missing.has(task.request_id))
      merge(next)
      refreshFailed.value = failed
    } catch {
      if (version === generation) refreshFailed.value = true
    } finally {
      if (version === generation) {
        checking = false
        schedule()
      }
    }
  }

  function track(task: ChannelUploadTask) {
    merge([task])
    schedule()
  }

  function clearVisit() {
    generation++
    clearTimeout(timer)
    checking = false
    tasks.value = []
    refreshFailed.value = false
  }

  onDeactivated(clearVisit)
  onUnmounted(clearVisit)
  return { tasks, refreshFailed, refresh, track, currentVisit: () => generation }
}
