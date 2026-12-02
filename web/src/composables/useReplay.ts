import { useQuery } from '@tanstack/vue-query'
import { useEventListener } from '@vueuse/core'
import { computed, onScopeDispose, type Ref, ref, watch } from 'vue'

import { controlReplay, emptyReplay, getReplay, type ReplaySnapshot } from '@/api/replay'
import { getCurrentUser, getSessionEpoch, SESSION_CHANGED_EVENT } from '@/lib/auth'
import { errMsg } from '@/lib/errors'
import { getSocket } from '@/lib/socket'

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
  const socket = getSocket()
  const connected = ref(socket.connected)
  const lastLiveUpdate = ref(0)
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
      lastLiveUpdate.value = 0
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
    refetchInterval: (query) =>
      connected.value && Date.now() - lastLiveUpdate.value < 1500
        ? 5000
        : query.state.data?.snapshot.status === 'playing'
          ? 500
          : 2000,
  })
  watch(
    [query.data, allowed],
    ([value, permitted]) => {
      if (permitted && value?.scope === scope.value) accept(value.snapshot)
    },
    { immediate: true },
  )
  const error = computed(() => actionError.value || query.error.value?.message || '')
  const onConnect = () => {
    connected.value = true
    lastLiveUpdate.value = 0
    void query.refetch()
  }
  const onDisconnect = () => {
    connected.value = false
    lastLiveUpdate.value = 0
  }
  const onUpdate = (value: unknown) => {
    if (!value || typeof value !== 'object' || !allowed.value) return
    const update = value as { userId?: string; datasetId?: string; snapshot?: ReplaySnapshot }
    if (
      update.userId !== getCurrentUser()?.id ||
      update.datasetId !== dataset.value ||
      !update.snapshot ||
      !Number.isFinite(update.snapshot.revision) ||
      !['idle', 'playing', 'paused', 'completed'].includes(update.snapshot.status) ||
      update.snapshot.revision < state.value.revision
    )
      return
    lastLiveUpdate.value = Date.now()
    accept(update.snapshot)
  }
  socket.on('connect', onConnect)
  socket.on('disconnect', onDisconnect)
  socket.on('replay:update', onUpdate)
  onScopeDispose(() => {
    socket.off('connect', onConnect)
    socket.off('disconnect', onDisconnect)
    socket.off('replay:update', onUpdate)
  })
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
