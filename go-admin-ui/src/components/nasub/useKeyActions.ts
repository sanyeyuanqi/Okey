import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { reassertChannelStatus, setChannelStatus, type ChannelItem } from '@/api/nasub'
import { deleteManagedKey, resetKeyRedirects, setSettlementNote, syncKeyPriority, tagKeys } from '@/api/nasub/key-management'

const titles = {
  enable: 'nasub.portal.batchEnable', disable: 'nasub.portal.batchDisable', priority: 'nasub.keys.priority',
  redirects: 'nasub.keys.redirects', remove: 'nasub.keys.remove', relist: 'nasub.keys.relist'
}
type Action = keyof typeof titles

export function useKeyActions(props: { rows: ChannelItem[]; loading: boolean; canOperate: boolean; admin: boolean }, reload: () => void) {
  const { t } = useI18n()
  const selected = ref<number[]>([])
  const working = ref(false)
  const busy = computed(() => props.loading || working.value)
  const targets = computed(() => props.rows.filter(row => selected.value.includes(row.id)))
  const all = computed(() => props.rows.length > 0 && targets.value.length === props.rows.length)
  const enableTargets = computed(() => targets.value.filter(row => row.status !== 1))
  const disableTargets = computed(() => targets.value.filter(row => row.status !== 2))
  watch(() => props.rows, () => { selected.value = [] })
  function selectPage() {
    selected.value = all.value ? [] : props.rows.map(row => row.id)
  }
  const buttons = () => ({ confirmButtonText: t('common.confirm'), cancelButtonText: t('common.cancel') })

  async function editText(kind: 'tag' | 'note', rows: ChannelItem[]) {
    if (!props.admin || busy.value || !rows.length) return
    const tagging = kind === 'tag'
    const first = rows[0]
    const limit = tagging ? 64 : 500
    working.value = true
    try {
      const { value } = await ElMessageBox.prompt(
        t(tagging ? 'nasub.keys.tagPrompt' : 'nasub.keys.notePrompt', { count: rows.length, id: first.id }),
        t(tagging ? 'nasub.keys.batchTag' : 'nasub.keys.settlement'), {
          ...buttons(), inputType: tagging ? 'text' : 'textarea',
          inputValue: tagging ? (rows.length === 1 ? first.admin_tag : '') : first.settlement_note,
          inputValidator: value => [...(value ?? '').trim()].length <= limit || t(tagging ? 'nasub.keys.tagError' : 'nasub.keys.noteError')
        })
      const text = (value ?? '').trim()
      if (tagging) await tagKeys(rows.map(row => row.id), text)
      else await setSettlementNote(first.id, text)
      ElMessage.success(t('nasub.keys.saved'))
      reload()
    } catch { /* Cancelled or handled by the request interceptor. */ } finally {
      working.value = false
    }
  }

  async function toggleBoost(row: ChannelItem) {
    if (!props.admin || busy.value) return
    working.value = true
    try {
      await ElMessageBox.confirm(t('nasub.keys.boostPrompt', { id: row.id }), t('nasub.keys.boost'), buttons())
      const { data } = await syncKeyPriority(row.id, !row.priority_boost)
      if (data.all_synced) ElMessage.success(t('nasub.keys.saved'))
      else ElMessage.warning(t('nasub.keys.partial', { ids: row.id }))
      reload()
    } catch { /* The switch stays at its last confirmed value. */ } finally {
      working.value = false
    }
  }

  async function apply(action: Action, row: ChannelItem) {
    if (action === 'priority') return (await syncKeyPriority(row.id)).data.all_synced ? 'ok' : 'fail'
    if (action === 'relist' && row.status === 1) {
      await reassertChannelStatus(row.id)
      return 'pending'
    }
    const response = await (action === 'redirects' ? resetKeyRedirects(row.id)
      : action === 'remove' ? deleteManagedKey(row.id)
        : setChannelStatus(row.id, action === 'disable' ? 2 : 1))
    return response.data?.pending_pools?.length ? 'pending' : 'ok'
  }

  async function runBulk(action: Action, rows = targets.value) {
    const allowed = action === 'enable' || action === 'disable' ? props.canOperate : props.admin
    if (busy.value || !allowed) return
    if (!rows.length) return ElMessage.info(t('nasub.keys.selectFirst'))
    const title = rows.length === 1 && action === 'remove' ? t('common.delete') : t(titles[action])
    const ids = rows.map(row => row.id).join(', ')
    const hints: Partial<Record<Action, string>> = {
      remove: 'nasub.keys.deleteHint', redirects: 'nasub.keys.redirectHint',
      relist: 'nasub.keys.relistHint', priority: 'nasub.keys.priorityHint'
    }
    const hint = hints[action] ? t(hints[action]) : ''
    working.value = true
    try {
      await ElMessageBox.confirm(t('nasub.keys.confirmTargets', { action: title, count: rows.length, ids }) + ' ' + hint, title, {
        ...buttons(), type: 'warning', confirmButtonClass: action === 'remove' ? 'el-button--danger' : ''
      })
      const results = { ok: 0, fail: 0, pending: 0 }
      const failed: number[] = []
      for (const row of rows) {
        try {
          const state = await apply(action, row)
          results[state]++
          if (state === 'fail') failed.push(row.id)
        } catch {
          results.fail++
          failed.push(row.id)
        }
      }
      const summary = t('nasub.flat.statusResult', results)
      if (failed.length) ElMessage.warning(summary + ' ' + t('nasub.keys.partial', { ids: failed.join(', ') }))
      else ElMessage({ message: summary, type: results.pending ? 'warning' : 'success' })
      reload()
    } catch { /* Cancelled. */ } finally {
      working.value = false
    }
  }
  return { busy, selected, targets, all, selectPage, enableTargets, disableTargets, editText, toggleBoost, runBulk }
}
