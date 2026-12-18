import { useQuery } from '@tanstack/vue-query'
import { computed, type MaybeRefOrGetter, toValue } from 'vue'

import { get } from '@/api/client'

export interface WorkflowJob {
  id: string
  datasetId: string
  status: 'pending' | 'running' | 'paused' | 'stopped' | 'failed' | 'partial' | 'completed'
  stage: 'analysis' | 'classification' | 'report' | 'done'
  total: number
  analysisDone: number
  processed: number
  failed: number
  unassigned: number
  assigned: number
  reportId: number | null
  attempt: number
  error: string
}

export function useWorkflow(datasetId: MaybeRefOrGetter<string>) {
  const query = useQuery({
    queryKey: computed(() => ['workflow', toValue(datasetId)]),
    queryFn: () => get<{ job?: WorkflowJob | null }>(`/datasets/${toValue(datasetId)}/workflows/current`).then((result) => result.job ?? null),
    enabled: computed(() => !!toValue(datasetId)),
    refetchInterval: 2500,
  })
  const active = computed(() => !!query.data.value && ['pending', 'running', 'paused'].includes(query.data.value.status))
  return { ...query, active }
}
