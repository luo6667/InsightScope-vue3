import { http, post } from '@/api/client'
import type { AiConfig } from '@/stores/settings'

export interface ProblemCluster {
  title: string
  comments: { id: string; content: string }[]
}

type EmbeddingConfig = Pick<AiConfig, 'baseUrl' | 'apiKey' | 'model'>

interface ClusterPreview {
  clusters: ProblemCluster[]
  scanned: number
  limited: boolean
}

function clusterPath(datasetId: string) {
  return `/datasets/${encodeURIComponent(datasetId)}/problems/semantic-clusters`
}

export async function previewProblemClusters(
  datasetId: string,
  config: EmbeddingConfig | undefined,
  signal: AbortSignal,
) {
  const { data } = await http.post<ClusterPreview>(`${clusterPath(datasetId)}/preview`, { config }, { signal })
  return data
}

export function confirmProblemCluster(datasetId: string, title: string, commentIds: string[]) {
  return post<{ problemId: string }>(`${clusterPath(datasetId)}/confirm`, { title, commentIds })
}
