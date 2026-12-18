<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { BookOpen } from 'lucide-vue-next'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { listWiki, wikiStatusLabels } from '@/api/wiki'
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

const route = useRoute()
const router = useRouter()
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
watch(
  filters,
  (value) => {
    keyword.value = value.keyword || ''
    tag.value = value.tag || ''
    module.value = value.module || ''
  },
  { immediate: true },
)
const { data, isPending, error } = useQuery({
  queryKey: computed(() => ['wiki-list', filters.value]),
  queryFn: () => listWiki(filters.value),
})

function search() {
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
        <RouterLink
          :to="{ name: 'wiki', query: { status: 'draft' } }"
          class="rounded-lg border border-ink-700 px-3 py-2 text-sm text-accent-500 hover:underline"
        >
          待审核{{ data ? ` (${data.draftCount})` : '' }}
        </RouterLink>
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
        <Button type="submit">搜索</Button>
      </form>
    </Card>
    <Skeleton v-if="isPending" class="h-36 w-full rounded-xl" />
    <p v-else-if="error" role="alert" class="text-sm text-red-400">{{ error.message }}</p>
    <EmptyState
      v-else-if="!data?.pages.length"
      title="没有符合条件的知识页"
      desc="可调整筛选，或到问题处理关闭一张卡片并生成草稿。"
    >
      <template #icon><BookOpen :size="24" /></template>
      <template #action
        ><RouterLink to="/problems" class="text-sm text-accent-500 underline"
          >前往问题处理</RouterLink
        ></template
      >
    </EmptyState>
    <template v-else>
      <div class="grid gap-3 xl:grid-cols-2">
        <Card v-for="page in data.pages" :key="page.id" class="min-w-0 space-y-3 p-4">
          <div class="flex items-start justify-between gap-3">
            <RouterLink
              :to="
                page.status === 'draft'
                  ? { name: 'wiki-review', params: { id: page.id } }
                  : { name: 'wiki-detail', params: { slug: page.slug } }
              "
              class="min-w-0 break-words font-medium text-accent-500 hover:underline"
              >{{ page.title || '未命名草稿' }}</RouterLink
            >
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
        </Card>
      </div>
      <nav
        v-if="data.total > data.pageSize"
        aria-label="Wiki 分页"
        class="flex items-center justify-end gap-4 text-sm"
      >
        <RouterLink
          v-if="data.page > 1"
          class="text-accent-500 underline"
          :to="{ query: { ...filters, page: data.page - 1 } }"
          >上一页</RouterLink
        >
        <span>第 {{ data.page }} 页 · 共 {{ data.total }} 条</span>
        <RouterLink
          v-if="data.page * data.pageSize < data.total"
          class="text-accent-500 underline"
          :to="{ query: { ...filters, page: data.page + 1 } }"
          >下一页</RouterLink
        >
      </nav>
    </template>
  </main>
</template>
