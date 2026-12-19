import { onBeforeUnmount, ref, watch, type Ref } from 'vue'
import { toast } from 'vue-sonner'

import { get, post } from '@/api/client'
import { useInvalidateDataset } from '@/composables/useInvalidateDataset'

interface ImportJob {
  id: string
  datasetId: string
  status: string
  totalCount: number
  processedCount: number
  addedCount: number
  skippedCount: number
  failedCount: number
  errorMessage: string
}

const pollInterval = 1500

function isTerminal(status: string) {
  return ['succeeded', 'failed', 'cancelled'].includes(status)
}

export function useImportJobPolling(target: Ref<string>, onError: (error: unknown) => void) {
  const invalidate = useInvalidateDataset()
  const job = ref<ImportJob | null>(null)
  const history = ref<ImportJob[]>([])
  const historyRevision = ref(0)
  const actionPending = ref(false)
  const seenSuccesses = new Set<string>()
  let generation = 0
  let timer: ReturnType<typeof setTimeout> | undefined
  let notifyOnSuccess = false

  watch([target, historyRevision], async ([id, revision], previous, onCleanup) => {
    if (id !== previous?.[0]) history.value = []
    if (!id || id === 'new') return
    let active = true
    onCleanup(() => { active = false })
    const isCurrent = () => active && id === target.value && revision === historyRevision.value
    try {
      const { jobs } = await get<{ jobs: ImportJob[] }>(`/datasets/${id}/import-jobs`)
      if (isCurrent()) history.value = jobs
    } catch (error) {
      if (isCurrent()) onError(error)
    }
  }, { immediate: true })

  function stop() {
    clearTimeout(timer)
    timer = undefined
    actionPending.value = false
    return ++generation
  }

  function clear() {
    stop()
    job.value = null
  }

  // 仅在组件卸载时停止，数据页切换标签会保留 KeepAlive 实例。
  onBeforeUnmount(stop)

  async function poll(snapshot: ImportJob, current: number) {
    let latest = snapshot
    try {
      const result = await get<{ job: ImportJob }>(`/import-jobs/${snapshot.id}`)
      latest = result.job
    } catch (error) {
      if (current !== generation) return
      onError(error)
    }
    if (current !== generation) return

    job.value = latest
    if (!isTerminal(latest.status)) {
      notifyOnSuccess = true
      timer = setTimeout(() => { void poll(latest, current) }, pollInterval)
      return
    }

    if (latest.datasetId) {
      invalidate.importBatches(latest.datasetId)
      if (latest.datasetId === target.value) historyRevision.value++
    }
    if (latest.status === 'succeeded') {
      invalidate.datasets()
      if (notifyOnSuccess && !seenSuccesses.has(latest.id)) {
        toast.success(`导入完成，新增 ${latest.addedCount} 条`)
      }
      seenSuccesses.add(latest.id)
    }
  }

  async function runCommand(request: () => Promise<ImportJob>, announce: boolean) {
    if (actionPending.value) return
    const current = stop()
    actionPending.value = true
    try {
      const updated = await request()
      if (current !== generation) return
      job.value = updated
      notifyOnSuccess = announce
    } catch (error) {
      if (current !== generation) return
      onError(error)
    } finally {
      if (current === generation) actionPending.value = false
    }

    if (job.value) await poll(job.value, current)
  }

  function start(input: { previewId: string; datasetId: string; name: string; platform: string }) {
    return runCommand(async () => {
      const result = await post<{ job: ImportJob }>('/import-jobs', input)
      return result.job
    }, true)
  }

  function cancel() {
    const snapshot = job.value
    if (!snapshot) return
    return runCommand(async () => {
      const { status } = await post<{ status: string }>(`/import-jobs/${snapshot.id}/cancel`)
      return { ...snapshot, status }
    }, notifyOnSuccess)
  }

  function retry() {
    const snapshot = job.value
    if (!snapshot) return
    return runCommand(async () => {
      await post(`/import-jobs/${snapshot.id}/retry`)
      return { ...snapshot, status: 'pending', errorMessage: '' }
    }, true)
  }

  function open(snapshot: ImportJob) {
    const current = stop()
    job.value = snapshot
    notifyOnSuccess = !isTerminal(snapshot.status)
    return poll(snapshot, current)
  }

  return { job, history, actionPending, start, cancel, retry, open, clear }
}
