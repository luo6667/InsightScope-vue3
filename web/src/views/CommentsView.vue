<script setup lang="ts">
/**
 * 📘 CommentsView.vue —— 评论浏览（服务端分页 + 虚拟滚动）
 *
 * 监控台的「最近评论」只按 8 条预览，看不到数据集里上千条评论的全貌，
 * 也没有搜索与筛选入口。这一页补齐「评论检索」这条链路，重点是**大数据量下的渲染与请求策略**：
 *
 * 搜索和筛选下推服务端；页码与每页条数进入查询键，切换条件时回到第一页。
 * 每次只请求当前页，页内继续用虚拟列表渲染。
 */
import { ChevronLeft, ChevronRight, Loader2, MessageSquare, Search, X } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'

import { getComment } from '@/api/api'
import type { CommentRow, Sentiment } from '@/api/types'
import CommentModal from '@/components/CommentModal.vue'
import { SENTIMENT } from '@/components/dashboard/options'
import DatasetPicker from '@/components/DatasetPicker.vue'
import {
  Badge,
  Button,
  Card,
  EmptyState,
  Input,
  PageHeader,
  Select,
  Skeleton,
} from '@/components/ui'
import VirtualList from '@/components/VirtualList.vue'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useComments, useDatasets } from '@/composables/useData'
import { useInvalidateDataset } from '@/composables/useInvalidateDataset'
import { COMMENTS_SEARCH_DEBOUNCE_MS } from '@/lib/constants'
import { formatTime } from '@/lib/format'

/** 单条评论行的固定高度（虚拟滚动需要预先知道高度才能算总高与滚动位置） */
const ROW_HEIGHT = 104
/** 视口高度：随窗口自适应，最少 320px、最多 720px（移动端也留出页面滚动空间） */
const VIEWPORT_HEIGHT = 640

const { datasetId, setDatasetId } = useCurrentDataset()
const route = useRoute()
const invalidate = useInvalidateDataset()
const { data: datasets } = useDatasets()

const searchInput = ref('')
const keyword = ref('')
const sentiment = ref<'' | Sentiment>('')
const page = ref(1)
const pageSize = ref(20)

// 搜索防抖：输入停顿 COMMENTS_SEARCH_DEBOUNCE_MS 后才更新 keyword（keyword 决定 queryKey）
let debounceTimer: ReturnType<typeof setTimeout> | null = null
watch(searchInput, (v) => {
  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => {
    keyword.value = v.trim()
  }, COMMENTS_SEARCH_DEBOUNCE_MS)
})
onBeforeUnmount(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
})

// 筛选条件：作为「下推到服务端的参数」传给后端（q / sentiment）
const filters = computed<Record<string, unknown>>(() => {
  const f: Record<string, unknown> = {}
  if (keyword.value) f.q = keyword.value
  if (sentiment.value) f.sentiment = sentiment.value
  return f
})

const params = computed(() => ({ ...filters.value, page: page.value, limit: pageSize.value }))
const { data, isLoading, isFetching, error } = useComments(datasetId, params)
const comments = computed<CommentRow[]>(() => data.value?.comments ?? [])
const total = computed(() => data.value?.total ?? 0)
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
const firstItem = computed(() => (total.value === 0 ? 0 : (page.value - 1) * pageSize.value + 1))
const lastItem = computed(() => Math.min(page.value * pageSize.value, total.value))

const listRef = ref<{ scrollToTop: () => void } | null>(null)
watch([keyword, sentiment, datasetId, pageSize], () => {
  page.value = 1
  listRef.value?.scrollToTop()
})
watch(page, () => {
  listRef.value?.scrollToTop()
})
watch(totalPages, (count) => {
  if (data.value && page.value > count) page.value = count
})

const selected = ref<CommentRow | null>(null)
watch(
  [datasetId, () => route.query.comment],
  async ([id, commentId]) => {
    selected.value = null
    if (!id || typeof commentId !== 'string') return
    try {
      selected.value = await getComment(id, commentId)
    } catch {
      selected.value = null
    }
  },
  { immediate: true },
)
const handleSelect = (c: CommentRow) => {
  selected.value = c
}

/** 手动修正情感/主题后：失效该数据集所有评论页与统计缓存。 */
const handleSaved = () => {
  invalidate.comments(datasetId.value)
  invalidate.stats(datasetId.value)
}

const clearFilters = () => {
  searchInput.value = ''
  keyword.value = ''
  sentiment.value = ''
}
const hasFilter = computed(() => !!keyword.value || !!sentiment.value)
</script>

<template>
  <div class="mx-auto max-w-5xl px-6 py-8">
    <PageHeader title="评论浏览" desc="按页检索评论，可选择每页展示条数">
      <template #extra>
        <DatasetPicker
          :datasets="datasets"
          :dataset-id="datasetId"
          :on-change="setDatasetId"
          :show-count="false"
        />
      </template>
    </PageHeader>

    <div v-if="!datasetId" class="mt-8">
      <EmptyState
        title="选择数据集浏览评论"
        desc="从右上角选择数据集，或先到「导入数据」创建内置场景"
      >
        <template #icon><MessageSquare :size="26" :stroke-width="1.6" /></template>
      </EmptyState>
    </div>

    <template v-else>
      <!-- 检索条件：关键词下推服务端（LIKE 搜索），情感走后端 sentiment 过滤 -->
      <div class="mt-5 flex flex-wrap items-center gap-2">
        <div class="relative min-w-[220px] flex-1">
          <Search
            :size="15"
            class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-ink-500"
          />
          <Input
            v-model="searchInput"
            placeholder="搜索评论内容，如 闪退、客服…"
            class="pl-9 pr-9"
          />
          <button
            v-if="searchInput"
            class="absolute right-2.5 top-1/2 -translate-y-1/2 text-ink-500 transition-colors hover:text-ink-200"
            @click="searchInput = ''"
          >
            <X :size="14" />
          </button>
        </div>
        <div class="w-36 shrink-0">
          <Select v-model="sentiment">
            <option value="">全部情感</option>
            <option v-for="(v, k) in SENTIMENT" :key="k" :value="k">{{ v.label }}</option>
          </Select>
        </div>
        <Button v-if="hasFilter" variant="ghost" size="sm" @click="clearFilters">
          <X :size="13" />
          清除筛选
        </Button>
      </div>

      <div class="mt-3 flex flex-wrap items-center justify-between gap-3 text-xs text-ink-400">
        <div v-if="!isLoading" class="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span>
            显示
            <span class="tabular-nums text-ink-100">{{ firstItem }}–{{ lastItem }}</span> 条，共
            <span class="tabular-nums text-ink-100">{{ total }}</span> 条
          </span>
          <span class="tabular-nums text-ink-400">第 {{ page }} / {{ totalPages }} 页</span>
        </div>
        <span v-else>正在加载第 {{ page }} 页…</span>
        <div class="flex items-center gap-2">
          <Loader2 v-if="isFetching && !isLoading" :size="13" class="animate-spin" />
          <label for="comments-page-size" class="shrink-0 whitespace-nowrap">每页</label>
          <Select id="comments-page-size" v-model="pageSize" class="w-20" aria-label="每页显示条数">
            <option :value="10">10 条</option>
            <option :value="20">20 条</option>
            <option :value="50">50 条</option>
          </Select>
        </div>
      </div>

      <Card class="mt-3 overflow-hidden">
        <!-- 首屏骨架：条数与可视区能容纳的行数相当，避免加载完成时高度突跳 -->
        <div v-if="isLoading" class="divide-y divide-ink-800">
          <div v-for="i in 6" :key="i" class="flex items-start gap-3 px-4 py-4">
            <Skeleton class="mt-1.5 h-1.5 w-1.5 rounded-full" />
            <div class="min-w-0 flex-1 space-y-2">
              <Skeleton class="h-4 w-3/4" />
              <Skeleton class="h-3 w-1/3" />
            </div>
          </div>
        </div>

        <div
          v-else-if="error"
          class="px-4 py-10 text-center text-sm text-red-600 dark:text-red-400"
        >
          评论加载失败：{{ (error as Error).message }}
        </div>

        <EmptyState
          v-else-if="comments.length === 0"
          title="没有匹配的评论"
          desc="换个关键词或清空筛选条件试试"
        />

        <!-- 当前页仍使用虚拟滚动，避免 50 条较长评论同时渲染。 -->
        <VirtualList
          v-else
          ref="listRef"
          :items="comments"
          :item-height="ROW_HEIGHT"
          :height="VIEWPORT_HEIGHT"
          @select="handleSelect"
        >
          <template #default="{ item }">
            <!-- 点击由 VirtualList 的 @select 统一派发，所以这里不再挂 click（避免触发两次） -->
            <button
              class="flex h-full w-full items-start gap-3 overflow-hidden border-b border-ink-800 px-4 py-3.5 text-left transition-colors hover:bg-ink-850"
            >
              <span
                class="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full"
                :class="SENTIMENT[(item as CommentRow).sentiment].dot"
              />
              <div class="min-w-0 flex-1">
                <div class="line-clamp-2 text-[13px] leading-snug text-ink-100">
                  {{ (item as CommentRow).content }}
                </div>
                <div class="mt-1 flex items-center gap-2 text-xs text-ink-400">
                  <span class="truncate">{{ (item as CommentRow).author }}</span>
                  <span>·</span>
                  <span class="truncate">{{ (item as CommentRow).platform }}</span>
                  <span class="ml-auto shrink-0 tabular-nums">
                    {{ formatTime((item as CommentRow).timestamp) }}
                  </span>
                </div>
                <div
                  v-if="(item as CommentRow).topics.length > 0"
                  class="mt-1 flex flex-wrap gap-1"
                >
                  <Badge v-for="t in (item as CommentRow).topics.slice(0, 4)" :key="t">
                    {{ t }}
                  </Badge>
                </div>
              </div>
            </button>
          </template>
        </VirtualList>
      </Card>
      <nav
        v-if="!isLoading && !error"
        class="mt-4 flex items-center justify-between gap-3"
        aria-label="评论分页"
      >
        <span class="text-xs tabular-nums text-ink-400">第 {{ page }} / {{ totalPages }} 页</span>
        <div class="flex items-center gap-2">
          <Button size="sm" :disabled="page <= 1" @click="page--">
            <ChevronLeft :size="14" />上一页
          </Button>
          <Button size="sm" :disabled="page >= totalPages" @click="page++">
            下一页<ChevronRight :size="14" />
          </Button>
        </div>
      </nav>
    </template>

    <CommentModal
      :dataset-id="datasetId"
      :comment="selected"
      :on-close="() => (selected = null)"
      :on-saved="handleSaved"
    />
  </div>
</template>
