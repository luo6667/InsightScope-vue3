<script setup lang="ts">
import { useMutation, useQuery } from '@tanstack/vue-query'
import { useTimeoutFn } from '@vueuse/core'
import { BookOpen } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { queryKeys } from '@/api/queryKeys'
import { listWiki, searchWikiSemantically, wikiStatusLabels } from '@/api/wiki'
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
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets } from '@/composables/useData'
import { useWikiEmbedding } from '@/composables/useWikiEmbedding'
import { SEARCH_DEBOUNCE_MS } from '@/lib/constants'

const route = useRoute()
const router = useRouter()
const { datasetId, setDatasetId } = useCurrentDataset({ resetPage: true })
const { data: datasets } = useDatasets()
const {
  ready: embeddingReady,
  isPending: embeddingPending,
  config: embeddingConfig,
} = useWikiEmbedding()
const queryText = (key: string) => (typeof route.query[key] === 'string' ? route.query[key] : '')
const filters = computed(() => ({
  status: queryText('status') || 'all',
  dataset: datasetId.value,
  keyword: queryText('keyword'),
  tag: queryText('tag'),
  module: queryText('module'),
  page: queryText('page') || '1',
}))
const canSearchSemantically = computed(() => Boolean(datasetId.value) && ['all', 'published'].includes(filters.value.status))
const keyword = ref('')
const tag = ref('')
const module = ref('')
const searchText = computed(() => ({
  keyword: keyword.value.trim(),
  tag: tag.value.trim(),
  module: module.value.trim(),
}))
const { start: scheduleSearch, stop: cancelScheduledSearch } = useTimeoutFn(
  () => search(), SEARCH_DEBOUNCE_MS, { immediate: false },
)

const semantic = useMutation({
  mutationFn: () =>
    searchWikiSemantically(
      keyword.value.trim(),
      tag.value.trim(),
      module.value.trim(),
      embeddingConfig(),
      filters.value.dataset,
    ),
})
const { data: semanticResults, isPending: semanticPending, error: semanticError } = semantic
watch(
  filters,
  (value) => {
    cancelScheduledSearch()
    semantic.reset()
    keyword.value = value.keyword || ''
    tag.value = value.tag || ''
    module.value = value.module || ''
  },
  { immediate: true },
)
watch([keyword, tag, module], () => {
  cancelScheduledSearch()
  semantic.reset()
  const text = searchText.value
  if (text.keyword === filters.value.keyword && text.tag === filters.value.tag && text.module === filters.value.module) return
  scheduleSearch()
})
const { data, isPending, error } = useQuery({
  enabled: computed(() => Boolean(datasetId.value)),
  queryKey: computed(() => queryKeys.wikiList(filters.value)),
  queryFn: () => listWiki(filters.value),
})

function search(status = filters.value.status) {
  cancelScheduledSearch()
  semantic.reset()
  const text = searchText.value
  void router.push({
    query: {
      status: status === 'all' ? undefined : status,
      dataset: datasetId.value || undefined,
      keyword: text.keyword || undefined,
      tag: text.tag || undefined,
      module: text.module || undefined,
    },
  })
}
function changeStatus(event: Event) {
  search((event.target as HTMLSelectElement).value)
}
function changeDataset(event: Event) {
  void setDatasetId((event.target as HTMLSelectElement).value)
}
function runSemanticSearch() {
  cancelScheduledSearch()
  semantic.mutate()
}
</script>

<template>
  <main class="mx-auto max-w-6xl space-y-5 px-4 py-8 sm:px-6">
    <PageHeader title="知识 Wiki" desc="查找已处置问题的症状、修复记录和标准回复">
      <template #extra>
        <Button
          class="shrink-0"
          :to="datasetId ? { name: 'wiki', query: { status: 'draft', dataset: datasetId } } : undefined"
          :disabled="!datasetId"
        >
          待审核{{ data ? ` (${data.draftCount})` : '' }}
        </Button>
        <Select
          aria-label="数据集"
          :model-value="datasetId"
          class="h-9 w-36 sm:w-44"
          @change="changeDataset"
        >
          <option value="">全部数据集</option>
          <option v-for="dataset in datasets" :key="dataset.id" :value="dataset.id">
            {{ dataset.name }}
          </option>
        </Select>
      </template>
    </PageHeader>
    <Card class="p-4">
      <form
        class="grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-[2fr_1fr_1fr_1fr_auto]"
        @submit.prevent="search()"
      >
        <label class="min-w-0 text-xs text-ink-400"
          >搜索 Wiki<Input
            v-model="keyword"
            class="mt-1 w-full"
            placeholder="搜索标题、正文、版本等"
        /></label>
        <label class="min-w-0 text-xs text-ink-400"
          >标签<Input v-model="tag" class="mt-1 w-full" placeholder="输入标签"
        /></label>
        <label class="min-w-0 text-xs text-ink-400"
          >模块<Input v-model="module" class="mt-1 w-full" placeholder="输入模块"
        /></label>
        <label class="min-w-0 text-xs text-ink-400"
          >状态<Select aria-label="状态" :model-value="filters.status" class="mt-1 w-full" @change="changeStatus">
            <option value="all">全部</option>
            <option v-for="status in (['published', 'draft', 'archived'] as const)" :key="status" :value="status">
              {{ wikiStatusLabels[status] }}
            </option>
          </Select></label
        >
        <div class="flex flex-wrap gap-2">
          <Button type="submit">搜索</Button>
          <Button
            v-if="canSearchSemantically && !embeddingPending && embeddingReady"
            type="button"
            variant="outline"
            :disabled="!keyword.trim() || semanticPending"
            @click="runSemanticSearch"
            >语义搜索</Button
          >
        </div>
      </form>
      <Button size="sm"
        v-if="canSearchSemantically && !embeddingPending && !embeddingReady"
        to="/settings"
        class="mt-2"
        >配置语义搜索的向量模型</Button>
    </Card>
    <EmptyState v-if="!datasetId" title="选择数据集以查看知识页" />
    <Skeleton v-else-if="semanticPending" class="h-36 w-full rounded-xl" />
    <Card v-else-if="semanticResults" class="space-y-3 p-4">
      <h2 class="font-medium text-ink-100">语义搜索结果</h2>
      <p v-if="semanticResults.limited" class="text-xs text-ink-400">
        本次匹配最近更新的 100 个候选知识页，可按标签或模块缩小范围。
      </p>
      <p v-if="!semanticResults.matches.length" class="text-sm text-ink-400">没有相近的知识页</p>
      <ul v-else class="space-y-3">
        <li v-for="match in semanticResults.matches" :key="match.id" class="rounded-lg border border-ink-800 p-3">
          <h3 class="break-words font-medium text-ink-100">{{ match.title }}</h3>
          <p v-if="match.symptoms" class="break-words text-sm text-ink-400">{{ match.symptoms }}</p>
          <div class="mt-3 flex justify-end">
            <Button size="sm" :to="{ name: 'wiki-detail', params: { slug: match.slug } }" :aria-label="`查看 Wiki：${match.title}`">查看 Wiki</Button>
          </div>
        </li>
      </ul>
    </Card>
    <p v-else-if="semanticError" role="alert" class="text-sm text-red-400">
      {{ semanticError.message }}
    </p>
    <Skeleton v-else-if="isPending" class="h-36 w-full rounded-xl" />
    <p v-else-if="error" role="alert" class="text-sm text-red-400">{{ error.message }}</p>
    <EmptyState
      v-else-if="!data?.pages.length"
      title="没有符合条件的知识页"
      desc="可调整筛选，或到问题处理关闭一张卡片并生成草稿。"
    >
      <template #icon><BookOpen :size="24" /></template>
      <template #action
        ><Button size="sm" :to="{ name: 'problems', query: { dataset: datasetId } }"
          >前往问题处理</Button></template
      >
    </EmptyState>
    <template v-else>
      <div class="grid gap-3 xl:grid-cols-2">
        <Card v-for="page in data.pages" :key="page.id" class="@container flex min-w-0 flex-col gap-3 p-4">
          <div class="flex items-start justify-between gap-3">
            <div class="min-w-0">
              <h2 class="wrap-anywhere text-base font-semibold text-ink-100">{{ page.title || '未命名草稿' }}</h2>
              <p v-if="page.module" class="mt-1 wrap-anywhere text-xs text-ink-400">
                <span class="mr-1.5 font-semibold text-accent-600 dark:text-accent-400">模块</span>{{ page.module }}
              </p>
            </div>
            <Badge class="shrink-0">{{ wikiStatusLabels[page.status] }}</Badge>
          </div>
          <div class="grid items-start gap-3 @min-[360px]:grid-cols-[minmax(0,1fr)_minmax(8rem,34%)]">
            <div class="min-w-0 space-y-2.5">
              <div>
                <h3 class="text-xs font-semibold text-accent-600 dark:text-accent-400">问题现象</h3>
                <p class="mt-0.5 line-clamp-2 wrap-anywhere text-sm leading-relaxed text-ink-400">{{ page.symptoms?.trim() || '待补充' }}</p>
              </div>
              <div>
                <h3 class="text-xs font-semibold text-accent-600 dark:text-accent-400">影响范围</h3>
                <p class="mt-0.5 line-clamp-2 wrap-anywhere text-sm leading-relaxed text-ink-400">{{ page.impact?.trim() || '待补充' }}</p>
              </div>
              <ul v-if="page.tags?.length" aria-label="标签" class="flex flex-wrap gap-1.5">
                <li v-for="(label, index) in page.tags.slice(0, 4)" :key="index" class="min-w-0">
                  <Badge class="wrap-anywhere">{{ label }}</Badge>
                </li>
              </ul>
            </div>
            <dl aria-label="修复与复发情况" class="grid min-w-0 grid-cols-2 gap-x-3 gap-y-2 rounded-lg border border-ink-800 bg-ink-850 p-3 text-xs @min-[360px]:grid-cols-1">
              <div class="flex min-w-0 flex-wrap justify-between gap-x-2 gap-y-0.5">
                <dt class="font-semibold text-ink-100">修复版本</dt>
                <dd class="wrap-anywhere font-medium text-accent-600 dark:text-accent-400">{{ page.fixed_version?.trim() || '待补充' }}</dd>
              </div>
              <div class="flex min-w-0 flex-wrap justify-between gap-x-2 gap-y-0.5">
                <dt class="font-semibold text-ink-100">关联反馈</dt>
                <dd class="tabular-nums text-ink-100">{{ page.feedback_count }} 条</dd>
              </div>
              <div class="flex min-w-0 flex-wrap justify-between gap-x-2 gap-y-0.5">
                <dt class="font-semibold text-ink-100">疑似复发</dt>
                <dd class="tabular-nums text-ink-100">{{ page.recurrence_count }} 条</dd>
              </div>
              <div class="flex min-w-0 flex-wrap justify-between gap-x-2 gap-y-0.5">
                <dt class="font-semibold text-ink-100">最近更新</dt>
                <dd class="tabular-nums text-ink-100">
                  <time v-if="page.updated_at" :datetime="page.updated_at">{{ new Date(page.updated_at).toLocaleDateString() }}</time>
                  <template v-else>—</template>
                </dd>
              </div>
            </dl>
          </div>
          <div class="mt-auto flex justify-end border-t border-ink-800 pt-2.5">
            <Button
              v-if="page.status === 'draft'"
              size="sm"
              variant="primary"
              :to="{ name: 'wiki-review', params: { id: page.id } }"
              :aria-label="`审核 Wiki：${page.title || '未命名草稿'}`"
            >审核 Wiki</Button>
            <Button
              v-else
              size="sm"
              :to="{ name: 'wiki-detail', params: { slug: page.slug } }"
              :aria-label="`查看 Wiki：${page.title}`"
            >查看 Wiki</Button>
          </div>
        </Card>
      </div>
      <nav
        v-if="data.total > data.pageSize"
        aria-label="Wiki 分页"
        class="flex items-center justify-end gap-4 text-sm"
      >
        <Button size="sm"
          v-if="data.page > 1"
          :to="{ query: { ...filters, page: data.page - 1 } }"
          >上一页</Button>
        <span>第 {{ data.page }} 页 · 共 {{ data.total }} 条</span>
        <Button size="sm"
          v-if="data.page * data.pageSize < data.total"
          :to="{ query: { ...filters, page: data.page + 1 } }"
          >下一页</Button>
      </nav>
    </template>
  </main>
</template>
