<script setup lang="ts">
import { ArrowRight, MessageSquare } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'

import type { ProblemCard, ProblemComment } from '@/api/types'
import { Button } from '@/components/ui'
import type { SessionUser } from '@/lib/auth'
import { formatTime } from '@/lib/format'

import {
  memberName,
  type ProblemCategory,
  type ProblemDetailData,
  type ProblemTab,
  type ReviewFilter,
} from './types'

const props = defineProps<{
  datasetId: string
  category: ProblemCategory
  selectedId: string
  detail: ProblemDetailData | null
  cards: ProblemCard[]
  unassigned: ProblemComment[]
  unassignedTotal: number
  members: SessionUser[]
  canHandle: boolean
  interactionBusy: boolean
  tabScope?: 'problem' | 'unassigned'
}>()

defineEmits<{
  assign: [commentId: string]
  unassign: [commentId: string]
  moveComment: [commentId: string, destination: 'praise' | string]
  batch: [action: 'assign' | 'unassign']
}>()

const activeTab = defineModel<ProblemTab>('activeTab', { required: true })
const detailPage = defineModel<number>('detailPage', { required: true })
const unassignedPage = defineModel<number>('unassignedPage', { required: true })
const selectedComments = defineModel<string[]>('selectedComments', { required: true })

const listScroll = ref<HTMLElement | null>(null)
const expandedComments = ref(new Set<string>())
const reviewFilter = ref<ReviewFilter>('all')
const praiseMoveTarget = ref('')

const hasUnassignedNext = computed(() => unassignedPage.value * 20 < props.unassignedTotal)
const tabs = computed(() => [
  { id: 'unassigned', label: '未归类', count: props.unassignedTotal },
  { id: 'linked', label: '已关联', count: props.detail?.problem.commentCount ?? 0 },
  ...(props.category === 'problem'
    ? [{ id: 'history', label: '处理记录', count: props.detail?.events.length ?? 0 } as const]
    : []),
] as const)
const visibleLinkedComments = computed(() =>
  (props.detail?.comments ?? []).filter(
    (comment) =>
      reviewFilter.value === 'all' ||
      (reviewFilter.value === 'legacy'
        ? !comment.assignmentSource || comment.assignmentSource === 'legacy'
        : comment.assignmentSource === reviewFilter.value),
  ),
)
const currentPageComments = computed(() =>
  activeTab.value === 'linked'
    ? visibleLinkedComments.value
    : activeTab.value === 'unassigned'
      ? props.unassigned
      : [],
)
const allPageSelected = computed(
  () =>
    currentPageComments.value.length > 0 &&
    currentPageComments.value.every((comment) => selectedComments.value.includes(comment.id)),
)

function togglePageSelection() {
  const ids = currentPageComments.value.map((comment) => comment.id)
  const selected = new Set(selectedComments.value)
  if (allPageSelected.value) ids.forEach((id) => selected.delete(id))
  else ids.forEach((id) => selected.add(id))
  selectedComments.value = [...selected]
}

function toggleComment(id: string) {
  if (expandedComments.value.has(id)) expandedComments.value.delete(id)
  else expandedComments.value.add(id)
}

watch([() => props.datasetId, () => props.selectedId], () => {
  expandedComments.value.clear()
})

watch(
  [
    () => props.datasetId,
    () => props.selectedId,
    activeTab,
    detailPage,
    unassignedPage,
    reviewFilter,
  ],
  () => {
    selectedComments.value = []
  },
)

watch([detailPage, unassignedPage], () => {
  if (listScroll.value) listScroll.value.scrollTop = 0
})

defineExpose({
  getScrollTop: () => listScroll.value?.scrollTop ?? 0,
  setScrollTop: (top: number) => {
    if (listScroll.value) listScroll.value.scrollTop = top
  },
})
</script>

<template>
  <div
    v-if="tabScope !== 'unassigned'"
    role="tablist"
    aria-label="评论归类"
    class="flex flex-wrap gap-x-4 border-b border-ink-800"
  >
    <button
      v-for="tab in tabs.filter(tab => !tabScope || tab.id !== 'unassigned')"
      :key="tab.id"
      type="button"
      role="tab"
      :aria-selected="activeTab === tab.id"
      :disabled="!detail && tab.id !== 'unassigned'"
      :class="
        activeTab === tab.id
          ? 'border-accent-500 text-accent-700 dark:text-accent-400'
          : 'border-transparent text-ink-400 hover:text-ink-100'
      "
      class="border-b-2 px-3 pt-1 pb-3 text-sm font-semibold disabled:opacity-50"
      @click="activeTab = tab.id"
    >
      {{ tab.id === 'linked' ? '已关联反馈' : tab.label }} {{ tab.count }}
    </button>
  </div>
  <div ref="listScroll" role="tabpanel" class="mt-4 max-h-[min(65vh,560px)] overflow-y-auto pr-0.5">
    <div
      v-if="canHandle && selectedId && activeTab !== 'history'"
      class="mb-2 flex items-center gap-2 text-xs text-ink-400"
    >
      <label class="flex items-center gap-2"
        ><input
          type="checkbox"
          :checked="allPageSelected"
          :disabled="!currentPageComments.length"
          @change="togglePageSelection"
        />全选当前页</label
      >
      <span>已选 {{ selectedComments.length }} 条</span>
      <Button
        size="sm"
        :disabled="interactionBusy || !selectedComments.length"
        @click="$emit('batch', activeTab === 'linked' ? 'unassign' : 'assign')"
        >{{ activeTab === 'linked' ? '批量移出' : '批量归入' }}</Button
      >
    </div>
    <p v-if="category === 'praise' && !detail" class="text-sm text-ink-400">
      暂无好评；确认 AI 好评建议后会显示在这里。
    </p>
    <p v-else-if="activeTab === 'linked' && !detail" role="status" class="text-sm text-ink-400">正在加载关联反馈…</p>
    <template v-else-if="activeTab === 'linked' && detail">
      <!-- @deprecated 保留旧归类来源筛选，问题处理页统一显示当前页评论。 -->
      <label v-if="false" class="mb-2 flex items-center gap-2 text-xs text-ink-400"
        >当前页归类来源
        <select
          v-model="reviewFilter"
          class="rounded-lg border border-ink-700 bg-ink-900 p-1 text-ink-100"
        >
          <option value="all">全部</option>
          <option value="ai">AI 建议</option>
          <option value="automation">AI 自动流程</option>
          <option value="rule">规则整理</option>
          <option value="legacy">历史无依据</option>
        </select>
      </label>
      <p v-if="!detail.comments.length" class="text-sm text-ink-400">暂无关联评论。</p>
      <p v-else-if="!visibleLinkedComments.length" class="text-sm text-ink-400">
        当前页没有符合条件的评论。
      </p>
      <div
        v-for="comment in visibleLinkedComments"
        :key="comment.id"
        class="mt-3 grid grid-cols-[auto_minmax(0,1fr)] gap-3 rounded-lg border border-ink-800 px-3 py-3 text-sm text-ink-200 sm:px-4"
      >
        <input v-if="canHandle" v-model="selectedComments" type="checkbox" :value="comment.id" aria-label="选择评论" class="mt-1 self-start" />
        <MessageSquare v-else :size="16" class="mt-0.5 text-ink-500" />
        <div class="min-w-0">
        <div class="break-words text-base font-medium text-ink-100" :class="expandedComments.has(comment.id) ? '' : 'line-clamp-2'">
          {{ comment.content }}
        </div>
        <p class="mt-1 text-xs text-ink-500">
          {{
            comment.assignmentSource === 'semantic_cluster'
              ? '语义聚类工单'
              : comment.assignmentSource === 'automation'
              ? 'AI 自动流程归类'
              : comment.assignmentSource === 'ai'
                ? 'AI 建议经人工确认'
                : comment.assignmentSource === 'rule'
                  ? '规则整理'
                  : comment.assignmentSource === 'manual'
                    ? '人工归类'
                    : '历史记录无依据'
          }}<template v-if="comment.assignmentEvidence"
            >：{{ comment.assignmentEvidence }}</template
          >
        </p>
        <Button
          v-if="comment.content.length > 60"
          type="button"
          size="sm"
          class="mt-2"
          @click="toggleComment(comment.id)"
        >
          {{ expandedComments.has(comment.id) ? '收起' : '展开' }}
        </Button>
        <div class="mt-1 text-xs text-ink-500">
          {{ comment.author }} · {{ formatTime(comment.timestamp) }}
        </div>
        <div class="mt-2 flex flex-wrap items-center gap-2">
          <RouterLink
            :to="{
              name: 'data',
              query: { tab: 'comments', dataset: datasetId, comment: comment.id },
            }"
            class="inline-flex h-8 items-center justify-center rounded-lg border border-ink-700 px-3 text-xs font-medium text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-500"
            >查看原评论</RouterLink
          >
          <Button size="sm"
            v-if="comment.sourceUrl"
            :href="comment.sourceUrl"
            target="_blank"
            rel="noopener noreferrer"
            >外部原文</Button>
          <!-- @deprecated 隐藏好评卡入口，保留写入与既有归类数据，待正面情感维度承接。 -->
          <Button
            v-if="false"
            size="sm"
            variant="outline"
            :disabled="interactionBusy"
            @click="$emit('moveComment', comment.id, 'praise')"
            >移入好评</Button
          >
          <Button
            v-if="canHandle"
            size="sm"
            variant="danger"
            :disabled="interactionBusy"
            @click="$emit('unassign', comment.id)"
          >
            移出
          </Button>
        </div>
        <div v-if="canHandle && category === 'praise'" class="mt-2 flex gap-2">
          <select
            v-model="praiseMoveTarget"
            aria-label="选择问题类型"
            class="rounded-lg border border-ink-700 bg-ink-900 p-1"
          >
            <option value="">选择问题类型</option>
            <option v-for="card in cards" :key="card.id" :value="card.id">{{ card.title }}</option>
          </select>
          <Button
            size="sm"
            variant="ghost"
            :disabled="interactionBusy || !praiseMoveTarget"
            @click="$emit('moveComment', comment.id, praiseMoveTarget)"
            >移入问题</Button
          >
        </div>
        </div>
      </div>
      <div
        v-if="detail.problem.commentCount > 20"
        class="mt-3 flex items-center gap-2 text-xs text-ink-400"
      >
        第 {{ detailPage }} / {{ Math.ceil(detail.problem.commentCount / 20) }} 页
        <Button size="sm" :disabled="detailPage <= 1" @click="detailPage--">上一页</Button>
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
        {{ event.actorId ? memberName(members, event.actorId) : '历史操作' }} · {{ event.detail }}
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
        <label v-if="canHandle" class="mb-1 flex items-center gap-2 text-xs text-ink-400"
          ><input v-model="selectedComments" type="checkbox" :value="comment.id" />选择评论</label
        >
        <div :class="expandedComments.has(comment.id) ? '' : 'line-clamp-2'">
          {{ comment.content }}
        </div>
        <Button
          v-if="comment.content.length > 60"
          type="button"
          size="sm"
          class="mt-2"
          @click="toggleComment(comment.id)"
        >
          {{ expandedComments.has(comment.id) ? '收起' : '展开' }}
        </Button>
        <Button
          v-if="canHandle"
          size="sm"
          variant="ghost"
          :disabled="interactionBusy || !selectedId"
          @click="$emit('assign', comment.id)"
          ><ArrowRight :size="12" />归入当前问题</Button
        >
      </div>
      <div class="mt-3 flex items-center gap-2 text-xs text-ink-400">
        第 {{ unassignedPage }} / {{ Math.max(1, Math.ceil(unassignedTotal / 20)) }} 页
        <Button size="sm" :disabled="unassignedPage <= 1" @click="unassignedPage--">上一页</Button>
        <Button size="sm" :disabled="!hasUnassignedNext" @click="unassignedPage++">下一页</Button>
      </div>
    </template>
  </div>
</template>
