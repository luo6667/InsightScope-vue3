<script setup lang="ts">
import { AlertTriangle, ArrowRight, Layers3, Plus, RefreshCw } from 'lucide-vue-next'
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { toast } from 'vue-sonner'

import {
  assignProblemComment,
  createProblem,
  getAlertContext,
  getProblem,
  listProblems,
  listUnassignedComments,
  organizeProblems,
  unassignProblemComment,
  updateProblem,
} from '@/api/api'
import { get, post } from '@/api/client'
import type {
  AlertContext,
  ProblemCard,
  ProblemComment,
  ProblemEvent,
  ProblemPriority,
  ProblemStatus,
} from '@/api/types'
import DatasetPicker from '@/components/DatasetPicker.vue'
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  PageHeader,
  Select,
  Textarea,
} from '@/components/ui'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets } from '@/composables/useData'
import type { SessionUser } from '@/lib/auth'
import { errMsg } from '@/lib/errors'
import { formatTime } from '@/lib/format'

const route = useRoute()
const router = useRouter()
const { datasetId, setDatasetId } = useCurrentDataset()
const { data: datasets } = useDatasets()
const canHandle = computed(() => datasets.value?.find((row) => row.id === datasetId.value)?.permissions?.includes('manage_problems') ?? false)
watch(
  datasets,
  (rows) => {
    if (rows && datasetId.value && !rows.some((row) => row.id === datasetId.value)) setDatasetId('')
  },
  { immediate: true },
)
const cards = ref<ProblemCard[]>([])
const selectedId = ref('')
const detail = ref<{
  problem: ProblemCard
  comments: ProblemComment[]
  events: ProblemEvent[]
  page: number
} | null>(null)
const detailPage = ref(1)
const unassigned = ref<ProblemComment[]>([])
const unassignedTotal = ref(0)
const unassignedPage = ref(1)
const activeTab = ref<'unassigned' | 'linked' | 'history'>('unassigned')
const listScroll = ref<HTMLElement | null>(null)
const listPanel = ref<HTMLElement | null>(null)
const listPanelHeight = ref(560)
const expandedComments = ref(new Set<string>())
const alertContext = ref<AlertContext | null>(null)
const newTitle = ref('')
const editTitle = ref('')
const editStatus = ref<ProblemStatus>('pending')
const editPriority = ref<ProblemPriority>('medium')
const editNote = ref('')
const editAssigneeId = ref('')
const editDueAt = ref('')
const editEffectiveAt = ref('')
const members = ref<SessionUser[]>([])
type Trend = {
  state: 'not_resolved' | 'observing' | 'insufficient_data' | 'complete'
  before: { total: number; negativeRate: number }
  after: { total: number; negativeRate: number }
  note?: string
}
const trend = ref<Trend | null>(null)
const memberName = (id: number | null) =>
  members.value.find((user) => Number(user.id) === id)?.displayName ?? (id ? '历史成员' : '未分配')
const localDateTime = (value: string | null) => {
  if (!value) return ''
  const date = new Date(value)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}
const busy = ref(false)
const error = ref('')
function updateListPanelHeight() {
  if (!listPanel.value) return
  listPanelHeight.value = Math.max(80, Math.floor(window.innerHeight - listPanel.value.getBoundingClientRect().top - 16))
}
onMounted(() => {
  updateListPanelHeight()
  window.addEventListener('resize', updateListPanelHeight)
})
onUnmounted(() => window.removeEventListener('resize', updateListPanelHeight))
watch([datasetId, datasets, alertContext, error], () => void nextTick(updateListPanelHeight), { flush: 'post' })
const hasUnassignedNext = computed(() => unassignedPage.value * 20 < unassignedTotal.value)
const statusLabel: Record<ProblemStatus, string> = {
  pending: '待研判',
  in_progress: '处理中',
  resolved: '已解决',
  ignored: '忽略',
}

async function refreshCards() {
  if (!datasetId.value) return
  const currentDataset = datasetId.value
  const result = await listProblems(currentDataset)
  if (datasetId.value !== currentDataset) return
  cards.value = result
  if (!cards.value.some((card) => card.id === selectedId.value)) {
    const requested = typeof route.query.problem === 'string' ? route.query.problem : ''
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
  if (!result.comments.length && unassignedPage.value > 1) unassignedPage.value--
}
async function refreshDetail(resetForm = true) {
  if (!datasetId.value || !selectedId.value) {
    detail.value = null
    trend.value = null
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
  trend.value = await get<Trend>(`/datasets/${currentDataset}/problems/${currentProblem}/trend`)
  if (resetForm) {
    editTitle.value = result.problem.title
    editStatus.value = result.problem.status
    editPriority.value = result.problem.priority
    editNote.value = ''
    editAssigneeId.value = result.problem.assigneeId ? String(result.problem.assigneeId) : ''
    editDueAt.value = localDateTime(result.problem.dueAt)
    editEffectiveAt.value = localDateTime(result.problem.effectiveAt)
  }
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
watch(
  datasetId,
  async (id) => {
    cards.value = []
    selectedId.value = ''
    detailPage.value = 1
    detail.value = null
    alertContext.value = null
    unassignedPage.value = 1
    activeTab.value = 'unassigned'
    expandedComments.value.clear()
    if (!id) return
    try {
      await refreshAll()
    } catch (e) {
      error.value = errMsg(e)
    }
  },
  { immediate: true },
)
watch(selectedId, async (id) => {
  if (!id || !datasetId.value) return
  activeTab.value = 'unassigned'
  expandedComments.value.clear()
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
  if (listScroll.value) listScroll.value.scrollTop = 0
  try {
    await refreshDetail(false)
  } catch (e) {
    error.value = errMsg(e)
  }
})
watch(
  () => route.query.problem,
  (id) => {
    if (typeof id === 'string' && cards.value.some((card) => card.id === id)) selectedId.value = id
  },
)
watch(unassignedPage, async () => {
  if (listScroll.value) listScroll.value.scrollTop = 0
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
  if (busy.value) return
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
async function organize() {
  let created = 0
  let linked = 0
  await act(async () => {
    const result = await organizeProblems(datasetId.value)
    created = result.created
    linked = result.linked
  }, () => `整理完成：新建 ${created} 张卡片，归入 ${linked} 条评论`, true, 'problem-organize')
}
async function saveCard() {
  if (!selectedId.value || !editTitle.value.trim()) return
  await act(
    () =>
      updateProblem(datasetId.value, selectedId.value, {
        title: editTitle.value.trim(),
        status: editStatus.value,
        priority: editPriority.value,
        note: editNote.value,
        assigneeId: editAssigneeId.value || null,
        dueAt: editDueAt.value ? new Date(editDueAt.value).toISOString() : null,
        effectiveAt: editEffectiveAt.value
          ? new Date(editEffectiveAt.value).toISOString()
          : undefined,
      }),
    '处理记录已保存',
  )
}
async function dismissRecurrence() {
  const reason = editNote.value.trim()
  if (!reason) {
    error.value = '请先在备注中填写排除复发的依据'
    return
  }
  await act(
    () =>
      post(`/datasets/${datasetId.value}/problems/${selectedId.value}/recurrence/dismiss`, {
        reason,
      }),
    '已排除疑似复发',
  )
}
async function assign(commentId: string) {
  if (!selectedId.value) {
    error.value = '请先选择或创建问题卡片'
    return
  }
  const scrollTop = listScroll.value?.scrollTop ?? 0
  await act(
    () => assignProblemComment(datasetId.value, selectedId.value, commentId),
    '评论已归入问题',
    false,
  )
  await nextTick()
  if (listScroll.value) listScroll.value.scrollTop = scrollTop
  if (alertContext.value) alertContext.value = await getAlertContext(alertContext.value.alertId)
}
async function unassign(commentId: string) {
  const scrollTop = listScroll.value?.scrollTop ?? 0
  await act(
    () => unassignProblemComment(datasetId.value, selectedId.value, commentId),
    '评论已移出问题',
    false,
  )
  await nextTick()
  if (listScroll.value) listScroll.value.scrollTop = scrollTop
}
function toggleComment(id: string) {
  if (expandedComments.value.has(id)) expandedComments.value.delete(id)
  else expandedComments.value.add(id)
}
function selectCard(id: string) {
  selectedId.value = id
  void router.replace({ query: { ...route.query, problem: id } })
}
</script>

<template>
  <div class="mx-auto max-w-6xl px-6 py-8">
    <PageHeader title="问题处理" desc="把相似反馈整理成问题，核对原文并记录处理进展">
      <template #extra>
        <DatasetPicker
          :datasets="datasets"
          :dataset-id="datasetId"
          :on-change="setDatasetId"
          :show-count="false"
        />
      </template>
    </PageHeader>
    <EmptyState v-if="!datasetId" class="mt-8" title="选择数据集" desc="导入评论后可整理问题卡片">
      <template #icon><Layers3 :size="26" /></template>
      <template #action>
        <RouterLink
          to="/import"
          class="rounded-lg bg-accent-500 px-4 py-2 text-sm font-medium text-ink-950"
          >导入第一批反馈</RouterLink
        >
      </template>
    </EmptyState>
    <template v-else>
      <div
        v-if="datasets?.find((row) => row.id === datasetId)?.type === 'synthetic'"
        class="mt-4 rounded-lg border border-amber-800/60 bg-amber-500/5 p-3 text-xs text-amber-300"
      >
        当前为合成演示数据。评论、处理时间线和改善幅度均为程序生成，不代表真实业务效果。
      </div>
      <div v-if="error" class="mt-4 rounded-lg border border-red-800 p-3 text-sm text-red-300">
        {{ error }}
      </div>
      <Card v-if="alertContext" class="mt-5 border-amber-800/60 p-4">
        <div class="flex items-center gap-2 text-sm font-medium text-amber-300">
          <AlertTriangle :size="16" /> 告警依据
        </div>
        <p class="mt-1 text-xs text-ink-300">
          {{ alertContext.message
          }}{{ alertContext.sampled ? ' · 历史告警仅显示触发时间附近的评论样本' : '' }}
        </p>
        <div
          v-for="comment in alertContext.comments"
          :key="comment.id"
          class="mt-2 border-t border-ink-800 pt-2 text-xs text-ink-300"
        >
          <RouterLink
            v-if="comment.problemId !== '0'"
            :to="{ path: '/problems', query: { dataset: datasetId, problem: comment.problemId } }"
            class="text-accent-400 underline"
            >查看所属问题</RouterLink
          >
          <span class="ml-2">{{ comment.content }}</span>
          <Button
            v-if="comment.problemId === '0' && selectedId && canHandle"
            size="sm"
            variant="ghost"
            :disabled="busy"
            @click="assign(comment.id)"
            >归入当前问题</Button
          >
        </div>
      </Card>
      <div class="mt-5 flex flex-wrap items-center gap-2">
        <Input
          v-model="newTitle"
          class="max-w-xs"
          placeholder="新问题名称，如 登录后闪退"
          @keyup.enter="addCard"
        />
        <Button v-if="canHandle" size="sm" :disabled="busy || !newTitle.trim()" @click="addCard"
          ><Plus :size="14" />创建问题</Button
        >
        <Button v-if="canHandle" size="sm" variant="ghost" :disabled="busy" @click="organize"
          ><RefreshCw :size="14" />按主题与相似文本整理</Button
        >
        <span class="text-xs text-ink-500">自动整理仅提供候选，可手动移入或移出评论</span>
      </div>
      <div class="mt-4 grid gap-4 lg:grid-cols-[290px_minmax(0,1fr)]">
        <div
          ref="listPanel"
          class="relative min-h-0 lg:min-h-[470px]"
          :style="{ '--problem-list-max-height': `${listPanelHeight}px` }"
        >
          <div
            class="max-h-[min(65vh,560px)] space-y-2 overflow-y-auto pr-2 lg:absolute lg:inset-0 lg:h-[470px] lg:max-h-[var(--problem-list-max-height)]"
            role="region"
            aria-label="问题卡片列表"
            tabindex="0"
          >
            <Card v-if="!cards.length" class="p-4 text-sm text-ink-400"
              >暂无问题卡片，可手动创建或点击自动整理。</Card
            >
            <button
              v-for="card in cards"
              :key="card.id"
              class="w-full text-left"
              @click="selectCard(card.id)"
            >
              <Card
                class="p-3 transition-colors hover:border-accent-600"
                :class="selectedId === card.id ? 'border-accent-600' : ''"
              >
                <div class="text-sm font-medium text-ink-100">{{ card.title }}</div>
                <div class="mt-2 flex items-center gap-2 text-xs text-ink-400">
                  <Badge>{{ statusLabel[card.status] }}</Badge
                  ><span>{{ card.commentCount }} 条反馈</span
                  ><span>近 7 天 {{ card.recentCount }}</span>
                </div>
                <div class="mt-2 text-xs text-ink-500">
                  负责人：{{ memberName(card.assigneeId)
                  }}<span v-if="card.overdue" class="ml-2 text-red-400">已逾期</span
                  ><span v-if="card.recurrenceAt" class="ml-2 text-amber-400">疑似复发</span>
                </div>
              </Card>
            </button>
          </div>
        </div>
        <div class="space-y-4">
          <Card class="p-5 lg:min-h-[470px]">
            <template v-if="detail">
              <div class="grid gap-3 sm:grid-cols-[1fr_150px_130px]">
                <label class="text-xs text-ink-400"
                  >问题名称<Input v-model="editTitle" class="mt-1"
                /></label>
                <label class="text-xs text-ink-400"
                  >状态<Select v-model="editStatus" class="mt-1"
                    ><option value="pending">待研判</option>
                    <option value="in_progress">处理中</option>
                    <option value="resolved">已解决</option>
                    <option value="ignored">忽略</option></Select
                  ></label
                >
                <label class="text-xs text-ink-400"
                  >优先级<Select v-model="editPriority" class="mt-1"
                    ><option value="low">低</option>
                    <option value="medium">中</option>
                    <option value="high">高</option></Select
                  ></label
                >
              </div>
              <div class="mt-3 grid gap-3 sm:grid-cols-2">
                <label class="text-xs text-ink-400"
                  >负责人
                  <Select v-model="editAssigneeId" class="mt-1"
                    ><option value="">未分配</option>
                    <option
                      v-for="user in members.filter((row) => row.active)"
                      :key="user.id"
                      :value="user.id"
                    >
                      {{ user.displayName }}
                    </option></Select
                  >
                </label>
                <label class="text-xs text-ink-400"
                  >截止时间
                  <Input v-model="editDueAt" class="mt-1" type="datetime-local" />
                </label>
              </div>
              <label v-if="editStatus === 'resolved'" class="mt-3 block text-xs text-ink-400"
                >修复实际生效时间
                <Input v-model="editEffectiveAt" class="mt-1" type="datetime-local" />
                <span class="mt-1 block text-ink-500"
                  >解决前后指标以该时间分界；首次标记已解决时需要填写处理说明。</span
                >
              </label>
              <div v-if="detail.problem.note" class="mt-3 text-xs text-ink-400">
                最近备注：{{ detail.problem.note }}
              </div>
              <Textarea
                v-model="editNote"
                class="mt-3"
                :rows="2"
                placeholder="记录处理依据或下一步动作；忽略时须说明原因"
              />
              <Button v-if="canHandle" size="sm" class="mt-3" :disabled="busy" @click="saveCard"
                >保存处理记录</Button
              >
              <div
                v-if="detail.problem.recurrenceAt"
                class="mt-4 rounded-lg border border-amber-700/60 bg-amber-500/5 p-3 text-xs text-amber-200"
              >
                新反馈可能使这个问题复发。可将状态改为“处理中”并保存，或填写判断依据后排除。
                <RouterLink
                  v-if="detail.problem.recurrenceCommentId"
                  :to="{
                    path: '/comments',
                    query: { dataset: datasetId, comment: detail.problem.recurrenceCommentId },
                  }"
                  class="ml-2 underline"
                  >查看证据</RouterLink
                >
                <Button
v-if="canHandle"
                  size="sm"
                  variant="ghost"
                  class="ml-2"
                  :disabled="busy"
                  @click="dismissRecurrence"
                  >排除提示</Button
                >
              </div>
              <div
                v-if="detail.problem.status === 'resolved' && trend"
                class="mt-5 border-t border-ink-800 pt-4"
              >
                <div class="text-xs font-medium text-ink-300">解决前后 7 天反馈趋势</div>
                <div
                  v-if="trend.state === 'complete'"
                  class="mt-2 grid gap-2 text-xs text-ink-300 sm:grid-cols-2"
                >
                  <div class="rounded-lg bg-ink-900 p-3">
                    解决前：{{ trend.before.total }} 条相关反馈 · 负面
                    {{ Math.round(trend.before.negativeRate * 100) }}%
                  </div>
                  <div class="rounded-lg bg-ink-900 p-3">
                    解决后：{{ trend.after.total }} 条新反馈 · 负面
                    {{ Math.round(trend.after.negativeRate * 100) }}%
                  </div>
                </div>
                <p v-else class="mt-2 text-xs text-ink-400">
                  {{
                    trend.state === 'observing'
                      ? '观察中：解决后尚未满 7 天。'
                      : '观察中：解决前或解决后的反馈样本不足。'
                  }}
                </p>
                <p class="mt-2 text-xs text-ink-500">{{ trend.note }}</p>
              </div>
            </template>
            <div
              role="tablist"
              aria-label="评论归类"
              class="flex flex-wrap gap-2 border-t border-ink-800 pt-4"
            >
              <button
                v-for="tab in [
                  { id: 'unassigned', label: '未归类', count: unassignedTotal },
                  { id: 'linked', label: '已关联', count: detail?.problem.commentCount ?? 0 },
                  { id: 'history', label: '处理记录', count: detail?.events.length ?? 0 },
                ] as const"
                :key="tab.id"
                type="button"
                role="tab"
                :aria-selected="activeTab === tab.id"
                :disabled="!detail && tab.id !== 'unassigned'"
                :class="
                  activeTab === tab.id
                    ? 'border-accent-500 bg-accent-500/10 text-accent-400'
                    : 'border-ink-700 text-ink-400 hover:text-ink-100'
                "
                class="rounded-lg border px-3 py-2 text-sm disabled:opacity-50"
                @click="activeTab = tab.id"
              >
                {{ tab.label }}（{{ tab.count }}）
              </button>
            </div>
            <div
              ref="listScroll"
              role="tabpanel"
              class="mt-4 max-h-[min(65vh,560px)] overflow-y-auto pr-2"
            >
              <template v-if="activeTab === 'linked' && detail">
                <p v-if="!detail.comments.length" class="text-sm text-ink-400">暂无关联评论。</p>
                <div
                  v-for="comment in detail.comments"
                  :key="comment.id"
                  class="mt-3 border-b border-ink-800 pb-3 text-sm text-ink-200"
                >
                  <div :class="expandedComments.has(comment.id) ? '' : 'line-clamp-2'">
                    {{ comment.content }}
                  </div>
                  <button
                    v-if="comment.content.length > 60"
                    type="button"
                    class="mt-1 text-xs text-accent-400"
                    @click="toggleComment(comment.id)"
                  >
                    {{ expandedComments.has(comment.id) ? '收起' : '展开' }}
                  </button>
                  <div class="mt-1 flex items-center gap-2 text-xs text-ink-500">
                    {{ comment.author }} · {{ formatTime(comment.timestamp) }}
                    <RouterLink
                      :to="{
                        path: '/comments',
                        query: { dataset: datasetId, comment: comment.id },
                      }"
                      class="text-accent-400 underline"
                      >查看原评论</RouterLink
                    >
                    <a
                      v-if="comment.sourceUrl"
                      :href="comment.sourceUrl"
                      target="_blank"
                      rel="noopener noreferrer"
                      class="text-accent-400 underline"
                      >外部原文</a
                    >
                    <button
v-if="canHandle"
                      class="ml-auto hover:text-red-400"
                      :disabled="busy"
                      @click="unassign(comment.id)"
                    >
                      移出
                    </button>
                  </div>
                </div>
                <div
                  v-if="detail.problem.commentCount > 20"
                  class="mt-3 flex items-center gap-2 text-xs text-ink-400"
                >
                  第 {{ detailPage }} / {{ Math.ceil(detail.problem.commentCount / 20) }} 页
                  <Button size="sm" :disabled="detailPage <= 1" @click="detailPage--"
                    >上一页</Button
                  >
                  <Button
                    size="sm"
                    :disabled="detailPage * 20 >= detail.problem.commentCount"
                    @click="detailPage++"
                    >下一页</Button
                  >
                </div>
              </template>
              <template v-else-if="activeTab === 'history' && detail">
                <p v-if="!detail.events.length" class="text-sm text-ink-400">暂无处理记录。</p>
                <div
                  v-for="event in detail.events"
                  :key="event.id"
                  class="mt-2 border-b border-ink-800 pb-2 text-xs text-ink-400"
                >
                  {{ formatTime(event.createdAt) }} ·
                  {{ event.actorId ? memberName(event.actorId) : '历史操作' }} · {{ event.detail }}
                </div>
              </template>
              <template v-else>
                <p class="mt-1 text-xs text-ink-500">选择问题卡片后，可将评论归入该问题。</p>
                <p v-if="!unassigned.length" class="mt-3 text-sm text-ink-400">暂无未归类评论。</p>
                <div
                  v-for="comment in unassigned"
                  :key="comment.id"
                  class="mt-3 border-t border-ink-800 pt-3 text-xs text-ink-300"
                >
                  <div :class="expandedComments.has(comment.id) ? '' : 'line-clamp-2'">
                    {{ comment.content }}
                  </div>
                  <button
                    v-if="comment.content.length > 60"
                    type="button"
                    class="mt-1 text-accent-400"
                    @click="toggleComment(comment.id)"
                  >
                    {{ expandedComments.has(comment.id) ? '收起' : '展开' }}
                  </button>
                  <Button
v-if="canHandle"
                    size="sm"
                    variant="ghost"
                    :disabled="busy || !selectedId"
                    @click="assign(comment.id)"
                    ><ArrowRight :size="12" />归入当前问题</Button
                  >
                </div>
                <div class="mt-3 flex items-center gap-2 text-xs text-ink-400">
                  第 {{ unassignedPage }} / {{ Math.max(1, Math.ceil(unassignedTotal / 20)) }} 页
                  <Button size="sm" :disabled="unassignedPage <= 1" @click="unassignedPage--"
                    >上一页</Button
                  >
                  <Button size="sm" :disabled="!hasUnassignedNext" @click="unassignedPage++"
                    >下一页</Button
                  >
                </div>
              </template>
            </div>
          </Card>
        </div>
      </div>
    </template>
  </div>
</template>
