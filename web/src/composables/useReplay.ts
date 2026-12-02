import { useQuery } from '@tanstack/vue-query'
import { useEventListener } from '@vueuse/core'
import { computed, type Ref, ref, watch } from 'vue'

import { controlReplay, emptyReplay, getReplay, type ReplaySnapshot } from '@/api/replay'
import { getCurrentUser, getSessionEpoch, SESSION_CHANGED_EVENT } from '@/lib/auth'
import { errMsg } from '@/lib/errors'

export function useReplay(dataset: Ref<string>, allowed: Ref<boolean>) {
  const epoch = ref(getSessionEpoch())
  useEventListener(window, SESSION_CHANGED_EVENT, () => {
    epoch.value = getSessionEpoch()
  })
  const scope = computed(() => `${epoch.value}:${getCurrentUser()?.id ?? ''}:${dataset.value}`)
  const state = ref<ReplaySnapshot>(emptyReplay())
  const busy = ref(false)
  const actionError = ref('')
  const pendingReplay = ref<{ scope: string; generation: string } | null>(null)
  const accept = (value: ReplaySnapshot | undefined) => {
    // Older polls can finish after a pause or replay response. Never roll a
    // restored cursor or generation back to the earlier response.
    if (value && value.revision >= state.value.revision) state.value = value
  }
  watch(
    scope,
    () => {
      state.value = emptyReplay()
      busy.value = false
      actionError.value = ''
      pendingReplay.value = null
    },
    { flush: 'sync' },
  )
  watch(allowed, (value) => {
    if (!value) {
      state.value = emptyReplay()
      pendingReplay.value = null
    }
  })
  const query = useQuery({
    queryKey: computed(() => ['replay', scope.value]),
    queryFn: async () => {
      const requestedScope = scope.value
      const value = await getReplay(dataset.value)
      if (
        !['idle', 'playing', 'paused', 'completed'].includes(value.status) ||
        !Number.isFinite(value.revision)
      )
        throw new Error('播放状态响应不完整，请刷新或检查后端版本')
      return { scope: requestedScope, snapshot: value }
    },
    enabled: computed(() => !!dataset.value && allowed.value),
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: true,
    refetchIntervalInBackground: true,
    refetchInterval: (query) => (query.state.data?.snapshot.status === 'playing' ? 500 : 2000),
  })
  watch(
    [query.data, allowed],
    ([value, permitted]) => {
      if (permitted && value?.scope === scope.value) accept(value.snapshot)
    },
    { immediate: true },
  )
  const error = computed(() => actionError.value || query.error.value?.message || '')
  async function action(name: string, extra: Record<string, unknown> = {}) {
    if (busy.value || !allowed.value || !dataset.value) return
    const current = scope.value,
      id = dataset.value
    busy.value = true
    actionError.value = ''
    try {
      const result = await controlReplay(id, name, { generation: state.value.generation, ...extra })
      if (scope.value === current && allowed.value) {
        accept(result)
        void query.refetch()
      }
    } catch (cause) {
      if (scope.value === current) {
        actionError.value = errMsg(cause)
        void query.refetch()
      }
    } finally {
      if (scope.value === current) busy.value = false
    }
  }
  function replay() {
    if (busy.value || !allowed.value) return
    if (state.value.status === 'playing' || state.value.status === 'paused')
      pendingReplay.value = { scope: scope.value, generation: state.value.generation }
    else void action('replay')
  }
  function confirmReplay() {
    const pending = pendingReplay.value
    pendingReplay.value = null
    if (
      !pending ||
      pending.scope !== scope.value ||
      pending.generation !== state.value.generation
    ) {
      actionError.value = '播放轮次已变化，请重新确认'
      return
    }
    void action('replay')
  }
  return {
    state,
    busy,
    error,
    loading: query.isPending,
    action,
    replay,
    pendingReplay,
    confirmReplay,
    refresh: () => {
      actionError.value = ''
      return query.refetch()
    },
  }
}
