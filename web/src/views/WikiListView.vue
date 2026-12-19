<script setup lang="ts">
import { useMutation, useQuery } from '@tanstack/vue-query'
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
import { useWikiEmbedding } from '@/composables/useWikiEmbedding'

const route = useRoute()
const router = useRouter()
const {
  ready: embeddingReady,
  isPending: embeddingPending,
  config: embeddingConfig,
} = useWikiEmbedding()
const queryText = (key: string) => (typeof route.query[key] === 'string' ? route.query[key] : '')
const filters = computed(() => ({
  status: queryText('status') || 'published',
  keyword: queryText('keyword'),
  tag: queryText('tag'),
  module: queryText('module'),
  page: queryText('page') || '1',
}))
const keyword = ref('')
const tag = ref('')
const module = ref('')
const semantic = useMutation({
  mutationFn: () =>
    searchWikiSemantically(
      keyword.value.trim(),
      tag.value.trim(),
      module.value.trim(),
      embeddingConfig(),
    ),
})
const { data: semanticResults, isPending: semanticPending, error: semanticError } = semantic
watch([keyword, tag, module], () => semantic.reset())
watch(
  filters,
  (value) => {
    semantic.reset()
    keyword.value = value.keyword || ''
    tag.value = value.tag || ''
    module.value = value.module || ''
  },
  { immediate: true },
)
const { data, isPending, error } = useQuery({
  queryKey: computed(() => queryKeys.wikiList(filters.value)),
  queryFn: () => listWiki(filters.value),
})

function search() {
  semantic.reset()
  void router.push({
    query: {
      status: filters.value.status,
      keyword: keyword.value.trim() || undefined,
      tag: tag.value.trim() || undefined,
      module: module.value.trim() || undefined,
    },
  })
}
function changeStatus(event: Event) {
  const status = (event.target as HTMLSelectElement).value
  void router.push({ query: { ...filters.value, status, page: undefined } })
}
</script>

<template>
  <main class="mx-auto max-w-6xl space-y-5 px-4 py-8 sm:px-6">
    <PageHeader title="知识 Wiki" desc="查找已处置问题的症状、修复记录和标准回复">
      <template #extra>
        <Button
          :to="{ name: 'wiki', query: { status: 'draft' } }"
        >
          待审核{{ data ? ` (${data.draftCount})` : '' }}
        </Button>
      </template>
    </PageHeader>
    <Card class="p-4">
      <form
        class="grid items-end gap-3 sm:grid-cols-2 xl:grid-cols-[2fr_1fr_1fr_1fr_auto]"
        @submit.prevent="search"
      >
        <label class="min-w-0 text-xs text-ink-400"
          >搜索 Wiki<Input
            v-model="keyword"
            class="mt-1 w-full"
            placeholder="标题、症状、根因、临时方案"
        /></label>
        <label class="min-w-0 text-xs text-ink-400"
          >标签<Input v-model="tag" class="mt-1 w-full" placeholder="输入标签"
        /></label>
        <label class="min-w-0 text-xs text-ink-400"
          >模块<Input v-model="module" class="mt-1 w-full" placeholder="输入模块"
        /></label>
        <label class="min-w-0 text-xs text-ink-400"
          >状态<Select :model-value="filters.status" class="mt-1 w-full" @change="changeStatus">
            <option v-for="(label, value) in wikiStatusLabels" :key="value" :value="value">
              {{ label }}
            </option>
          </Select></label
        >
        <div class="flex flex-wrap gap-2">
          <Button type="submit">搜索</Button>
          <Button
            v-if="filters.status === 'published' && !embeddingPending && embeddingReady"
            type="button"
            variant="outline"
            :disabled="!keyword.trim() || semanticPending"
            @click="semantic.mutate()"
            >语义搜索</Button
          >
        </div>
      </form>
      <Button size="sm"
        v-if="filters.status === 'published' && !embeddingPending && !embeddingReady"
        to="/settings"
        class="mt-2"
        >配置语义搜索的向量模型</Button>
    </Card>
    <Skeleton v-if="semanticPending" class="h-36 w-full rounded-xl" />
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
        ><Button size="sm" to="/problems"
          >前往问题处理</Button></template
      >
    </EmptyState>
    <template v-else>
      <div class="grid gap-3 xl:grid-cols-2">
        <Card v-for="page in data.pages" :key="page.id" class="flex min-w-0 flex-col gap-3 p-4">
          <div class="flex items-start justify-between gap-3">
            <h2 class="min-w-0 break-words font-medium text-ink-100">{{ page.title || '未命名草稿' }}</h2>
            <Badge class="shrink-0">{{ wikiStatusLabels[page.status] }}</Badge>
          </div>
          <p class="break-words text-xs text-ink-400">
            {{ page.module || '模块待补充' }} ·
            {{ page.fixed_version ? `修复版本 ${page.fixed_version}` : '修复版本待补充' }}
          </p>
          <p class="text-xs text-ink-300">
            反馈 {{ page.feedback_count }} 条 · 疑似复发 {{ page.recurrence_count }} 条 ·
            {{ new Date(page.updated_at).toLocaleDateString() }} 更新
          </p>
          <div class="mt-auto flex justify-end pt-1">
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
