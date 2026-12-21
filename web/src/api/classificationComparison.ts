import { get } from '@/api/client'
import { getCSRFToken, getSessionEpoch, notifyUnauthorized } from '@/lib/auth'
import { apiUrl } from '@/lib/env'
import type { AiConfig } from '@/stores/settings'

export interface ComparisonArm {
  elapsedMs: number
  requests: number
  failedRequests: number
  valid: number
  correct: number
  usageRequests: number
  usage: { prompt_tokens: number; completion_tokens: number; total_tokens: number }
}

export interface ClassificationComparison {
  sampleSize: number
  enrichedBatches: number
  alternateSample?: boolean
  wikiTitle?: string
  baseline: ComparisonArm
  enhanced: ComparisonArm
}

export const listComparisonWiki = (datasetId: string) =>
  get<{ pages: { id: string; title: string }[] }>(`/datasets/${encodeURIComponent(datasetId)}/classification-comparison/wiki`)

export async function compareClassifications(
  datasetId: string,
  config: AiConfig,
  onProgress: (completed: number, total: number) => void,
  signal: AbortSignal,
  wikiId?: string,
): Promise<ClassificationComparison> {
  const csrf = getCSRFToken()
  const epoch = getSessionEpoch()
  const search = wikiId ? `?${new URLSearchParams({ wikiId })}` : ''
  const response = await fetch(apiUrl(`/datasets/${encodeURIComponent(datasetId)}/classification-comparison${search}`), {
    method: 'POST',
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', ...(csrf ? { 'X-CSRF-Token': csrf } : {}) },
    body: JSON.stringify(config),
    signal,
  })
  if (response.status === 401 && epoch === getSessionEpoch()) notifyUnauthorized()
  if (response.status === 403) window.dispatchEvent(new Event('insight:permissions-changed'))
  if (!response.ok || !response.body) {
    const payload: { error?: string } | null = await response.json().catch(() => null)
    throw new Error(payload?.error || `归类对照请求失败（${response.status}）`)
  }

  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader()
  let pending = ''
  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) break
      pending += value
      const lines = pending.split('\n')
      pending = lines.pop() ?? ''
      for (const line of lines) {
        if (!line.startsWith('data:')) continue
        const event: { error?: string; result?: ClassificationComparison; completed: number; total?: number } = JSON.parse(line.slice(5))
        if (event.error) throw new Error(event.error)
        if (event.result) return event.result
        if (event.total) onProgress(event.completed, event.total)
      }
    }
  } finally {
    reader.releaseLock()
  }
  throw new Error('对照连接已中断，未收到完整结果')
}
