import { computed, nextTick, onMounted, onUnmounted, type Ref, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { toast } from 'vue-sonner'

import {
  assignProblemComment,
  createProblem,
  getAlertContext,
  getProblem,
  listProblems,
  listUnassignedComments,
  unassignProblemComment,
  updateProblem,
} from '@/api/api'
import { get, post } from '@/api/client'
import type { AlertContext, ProblemCard, ProblemComment } from '@/api/types'
import type {
  ProblemCategory,
  ProblemDetailData,
  ProblemTab,
  ProblemUpdatePayload,
} from '@/components/problems/types'
import type { SessionUser } from '@/lib/auth'
import { errMsg } from '@/lib/errors'

export interface ScrollContainer {
  getScrollTop: () => number
  setScrollTop: (top: number) => void
}

export function useProblems(
  datasetId: Ref<string>,
  workflowActive: Ref<boolean>,
  commentPanelRef: Ref<ScrollContainer | null>,
) {
  const route = useRoute()
  const router = useRouter()

  const busy = ref(false)
  const error = ref('')
  const interactionBusy = computed(() => busy.value || workflowActive.value)
  const category = ref<ProblemCategory>('problem')
  const praise = ref<ProblemCard | null>(null)
  const selectedComments = ref<string[]>([])

  const cards = ref<ProblemCard[]>([])
  const selectedId = ref('')
  const detail = ref<ProblemDetailData | null>(null)
  const detailFormVersion = ref(0)
  const detailPage = ref(1)
  const unassigned = ref<ProblemComment[]>([])
  const unassignedTotal = ref(0)
  const unassignedPage = ref(1)
  const loadedCardsDataset = ref('')
  const loadedCommentsPage = ref('')
  const assistInputsReady = computed(
    () =>
      loadedCardsDataset.value === datasetId.value &&
      loadedCommentsPage.value === `${datasetId.value}:${unassignedPage.value}`,
  )
  const activeTab = ref<ProblemTab>('unassigned')
  const alertContext = ref<AlertContext | null>(null)
  const newTitle = ref('')
  const members = ref<SessionUser[]>([])

  async function refreshCards() {
    if (!datasetId.value) return
    const currentDataset = datasetId.value
    const result = await listProblems(currentDataset)
    if (datasetId.value !== currentDataset) return
    cards.value = result.filter((card) => card.kind !== 'praise')
    loadedCardsDataset.value = currentDataset
    praise.value = result.find((card) => card.kind === 'praise') ?? null
    if (category.value === 'praise') {
      selectedId.value = praise.value?.id ?? ''
      return
    }
    if (!cards.value.some((card) => card.id === selectedId.value)) {
      const requested = typeof route.query.problem === 'string' ? route.query.problem : ''
      if (requested && !cards.value.some((card) => card.id === requested)) {
        try {
          const historical = await getProblem(currentDataset, requested, 1)
          if (datasetId.value !== currentDataset) return
          if (
            historical.problem.mergedInto &&
            result.some((card) => card.id === historical.problem.mergedInto)
          ) {
            selectedId.value = historical.problem.mergedInto
            toast.info(`“${historical.problem.title}”已合并，已打开保留的问题类型`)
            return
          }
        } catch {
          /* 旧链接不存在时显示当前问题列表 */
        }
      }
      selectedId.value =
        cards.value.find((card) => card.id === requested)?.id ?? cards.value[0]?.id ?? ''
    }
  }

  async function refreshUnassigned() {
    if (!datasetId.value) return
    const currentDataset = datasetId.value
    const currentPage = unassignedPage.value
    const result = await listUnassignedComments(currentDataset, currentPage)
    if (datasetId.value !== currentDataset || unassignedPage.value !== currentPage) return
    unassigned.value = result.comments
    unassignedTotal.value = result.total
    loadedCommentsPage.value = `${currentDataset}:${currentPage}`
    if (!result.comments.length && unassignedPage.value > 1) unassignedPage.value--
  }

  async function refreshDetail(resetForm = true) {
    if (!datasetId.value || !selectedId.value) {
      detail.value = null
      return
    }
    const currentDataset = datasetId.value
    const currentProblem = selectedId.value
    const currentPage = detailPage.value
    const result = await getProblem(currentDataset, currentProblem, currentPage)
    if (
      datasetId.value !== currentDataset ||
      selectedId.value !== currentProblem ||
      detailPage.value !== currentPage
    )
      return
    if (!result.comments.length && detailPage.value > 1) {
      detailPage.value--
      return
    }
    detail.value = result
    if (resetForm) detailFormVersion.value++
  }

  async function refreshAll(resetForm = true) {
    await Promise.all([
      refreshCards(),
      refreshUnassigned(),
      get<{ users: SessionUser[] }>('/users').then((r) => {
        members.value = r.users
      }),
    ])
    await refreshDetail(resetForm)
  }

  function onWorkflowFinished(event: Event) {
    if ((event as CustomEvent<string>).detail === datasetId.value)
      void refreshAll().catch((cause) => {
        error.value = errMsg(cause)
      })
  }
  onMounted(() => window.addEventListener('insight:workflow-finished', onWorkflowFinished))
  onUnmounted(() => window.removeEventListener('insight:workflow-finished', onWorkflowFinished))

  watch(
    datasetId,
    async (id) => {
      cards.value = []
      unassigned.value = []
      unassignedTotal.value = 0
      loadedCardsDataset.value = ''
      loadedCommentsPage.value = ''
      praise.value = null
      category.value = 'problem'
      selectedId.value = ''
      detailPage.value = 1
      detail.value = null
      alertContext.value = null
      unassignedPage.value = 1
      activeTab.value = 'unassigned'
      if (!id) return
      try {
        await refreshAll()
      } catch (e) {
        if (datasetId.value === id) error.value = errMsg(e)
      }
    },
    { immediate: true },
  )

  watch(selectedId, async (id) => {
    if (!id || !datasetId.value) return
    activeTab.value = 'linked'
    unassignedPage.value = 1
    if (detailPage.value !== 1) {
      detailPage.value = 1
      return
    }
    try {
      await refreshDetail()
    } catch (e) {
      error.value = errMsg(e)
    }
  })

  watch(detailPage, async () => {
    if (!selectedId.value || !datasetId.value) return
    try {
      await refreshDetail(false)
    } catch (e) {
      error.value = errMsg(e)
    }
  })

  watch(
    () => route.query.problem,
    (id) => {
      if (typeof id === 'string' && cards.value.some((card) => card.id === id))
        selectedId.value = id
    },
  )

  watch(unassignedPage, async () => {
    try {
      await refreshUnassigned()
    } catch (e) {
      error.value = errMsg(e)
    }
  })

  watch(
    [() => route.query.alert, datasetId],
    async ([id, currentDataset]) => {
      alertContext.value = null
      if (typeof id !== 'string' || !currentDataset) return
      try {
        const context = await getAlertContext(id)
        if (context.datasetId === currentDataset) alertContext.value = context
      } catch (e) {
        error.value = errMsg(e)
      }
    },
    { immediate: true },
  )

  async function act(
    action: () => Promise<unknown>,
    message: string | (() => string),
    resetForm = true,
    toastId?: string,
  ) {
    if (busy.value || workflowActive.value) return
    busy.value = true
    error.value = ''
    try {
      await action()
      await refreshAll(resetForm)
      toast.success(typeof message === 'function' ? message() : message, { id: toastId })
    } catch (e) {
      error.value = errMsg(e)
    } finally {
      busy.value = false
    }
  }

  async function addCard() {
    const title = newTitle.value.trim()
    if (!title) return
    await act(async () => {
      const card = await createProblem(datasetId.value, title)
      selectedId.value = card.id
      newTitle.value = ''
    }, '问题卡片已创建')
  }

  /** @deprecated 旧好评卡切换和归属逻辑保留，后续由正面情感维度承接。 */
  function switchCategory(value: ProblemCategory) {
    if (category.value === value) {
      activeTab.value = 'linked'
      return
    }
    category.value = value
    selectedId.value = value === 'praise' ? (praise.value?.id ?? '') : (cards.value[0]?.id ?? '')
    detail.value = null
    activeTab.value = 'linked'
  }

  async function moveComment(commentId: string, destination: 'praise' | string) {
    await act(
      async () => {
        let target = destination
        if (destination === 'praise') {
          const response = await post<{ problem: ProblemCard }>(
            `/datasets/${datasetId.value}/problems/praise`,
            {},
          )
          target = response.problem.id
        }
        await assignProblemComment(datasetId.value, target, commentId)
      },
      '评论已移动',
      false,
    )
  }

  async function saveCard(payload: ProblemUpdatePayload) {
    if (!selectedId.value) return false
    let saved = false
    await act(
      async () => {
        await updateProblem(datasetId.value, selectedId.value, {
          ...payload,
          dueAt: payload.dueAt ? new Date(payload.dueAt).toISOString() : null,
          effectiveAt: payload.effectiveAt ? new Date(payload.effectiveAt).toISOString() : undefined,
        })
        saved = true
      },
      '处理记录已保存',
    )
    return saved
  }

  async function dismissRecurrence(note: string) {
    const reason = note.trim()
    if (!reason) {
      error.value = '请先在备注中填写排除复发的依据'
      return
    }
    await act(
      () =>
        post(`/datasets/${datasetId.value}/problems/${selectedId.value}/recurrence/dismiss`, {
          reason,
          commentId: String(detail.value?.problem.recurrenceCommentId ?? ''),
        }),
      '已排除疑似复发',
    )
  }

  async function assign(commentId: string) {
    if (!selectedId.value) {
      error.value = '请先选择或创建问题卡片'
      return
    }
    const scrollTop = commentPanelRef.value?.getScrollTop() ?? 0
    await act(
      () => assignProblemComment(datasetId.value, selectedId.value, commentId),
      '评论已归入问题',
      false,
    )
    await nextTick()
    commentPanelRef.value?.setScrollTop(scrollTop)
    if (alertContext.value) alertContext.value = await getAlertContext(alertContext.value.alertId)
  }

  async function unassign(commentId: string) {
    const scrollTop = commentPanelRef.value?.getScrollTop() ?? 0
    await act(
      () => unassignProblemComment(datasetId.value, selectedId.value, commentId),
      '评论已移出问题',
      false,
    )
    await nextTick()
    commentPanelRef.value?.setScrollTop(scrollTop)
  }

  async function batchComments(action: 'assign' | 'unassign') {
    if (!selectedId.value || !selectedComments.value.length || busy.value) return
    const id = datasetId.value
    const problem = selectedId.value
    busy.value = true
    try {
      const result = await post<{ results: { commentId: string; ok: boolean; error?: string }[] }>(
        `/datasets/${id}/problems/${problem}/comments/batch`,
        { action, commentIds: selectedComments.value },
      )
      if (datasetId.value !== id || selectedId.value !== problem) return
      const failures = result.results.filter((row) => !row.ok)
      const success = result.results.length - failures.length
      selectedComments.value = failures.map((row) => row.commentId)
      error.value = failures.length
        ? `成功 ${success} 条，失败 ${failures.length} 条：${failures.map((row) => `#${row.commentId} ${row.error}`).join('；')}`
        : ''
      await refreshAll(false)
      if (success) toast.success(`已处理 ${success} 条评论`)
    } catch (e) {
      error.value = errMsg(e)
    } finally {
      busy.value = false
    }
  }

  function selectCard(id: string) {
    selectedId.value = id
    activeTab.value = 'linked'
    void router.replace({ query: { ...route.query, problem: id } })
  }

  function handleMerged(sourceId: string, targetId: string) {
    cards.value = cards.value.filter((card) => card.id !== sourceId)
    selectedId.value = targetId
  }

  return {
    error,
    interactionBusy,
    category,
    praise,
    selectedComments,
    cards,
    selectedId,
    detail,
    detailFormVersion,
    detailPage,
    unassigned,
    unassignedTotal,
    unassignedPage,
    assistInputsReady,
    activeTab,
    alertContext,
    newTitle,
    members,
    refreshAll,
    addCard,
    switchCategory,
    moveComment,
    saveCard,
    dismissRecurrence,
    assign,
    unassign,
    batchComments,
    selectCard,
    handleMerged,
  }
}
