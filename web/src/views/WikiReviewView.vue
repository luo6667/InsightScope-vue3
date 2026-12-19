<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { queryKeys } from '@/api/queryKeys'
import {
  generateWiki,
  getWikiById,
  isWikiGenerating,
  previewWiki,
  publishWiki,
  saveWiki,
  type WikiFields,
  wikiGenerationInterval,
  type WikiPage,
  wikiSource,
} from '@/api/wiki'
import { Button, Card, Input, PageHeader, Skeleton, Textarea } from '@/components/ui'
import WikiBody from '@/components/wiki/WikiBody.vue'
import WikiDeleteButton from '@/components/wiki/WikiDeleteButton.vue'
import WikiLinksPanel from '@/components/wiki/WikiLinksPanel.vue'
import { errMsg } from '@/lib/errors'
import { useSettingsStore } from '@/stores/settings'

const route = useRoute()
const router = useRouter()
const client = useQueryClient()
const settings = useSettingsStore()
const pageId = computed(() => String(route.params.id))
const { data, error, isPending, refetch } = useQuery({
  queryKey: computed(() => queryKeys.wikiReview(pageId.value)),
  queryFn: () => getWikiById(pageId.value),
  refetchInterval: (query) => wikiGenerationInterval(query.state.data?.page),
})
const page = computed(() => data.value?.page)
const form = ref<WikiFields | null>(null)
const tags = ref('')
const original = ref('')
const preview = ref('')
const previewError = ref('')
const actionError = ref('')
const savedNotice = ref('')
const busy = ref(false)
const textFields = [
  { key: 'symptoms', label: '症状' },
  { key: 'impact', label: '影响' },
  { key: 'root_cause', label: '根因' },
  { key: 'workaround', label: '临时方案' },
  { key: 'resolution', label: '修复' },
  { key: 'standard_reply', label: '标准回复' },
] as const
const input = computed(() =>
  form.value
    ? {
        ...form.value,
        tags: tags.value
          .split(/[,，]/)
          .map((tag) => tag.trim())
          .filter(Boolean),
      }
    : null,
)
const dirty = computed(() => !!input.value && JSON.stringify(input.value) !== original.value)
const generating = computed(() => isWikiGenerating(page.value))
const canEdit = computed(
  () => data.value?.canManage && page.value?.status !== 'archived' && !generating.value,
)

function hydrate(value: WikiPage) {
  const {
    title,
    symptoms,
    impact,
    root_cause,
    workaround,
    resolution,
    standard_reply,
    module,
    introduced_version,
    fixed_version,
  } = value
  form.value = {
    title,
    symptoms,
    impact,
    root_cause,
    workaround,
    resolution,
    standard_reply,
    tags: [],
    module,
    introduced_version,
    fixed_version,
  }
  tags.value = (value.tags ?? []).join('，')
  original.value = JSON.stringify(input.value)
  preview.value = value.content_md
}
watch(
  page,
  (value, previous) => {
    if (value && (!dirty.value || value.id !== previous?.id)) hydrate(value)
  },
  { immediate: true },
)

watch([input, pageId, canEdit], ([fields, id, editable], _, onCleanup) => {
  previewError.value = ''
  if (!editable || !fields || !dirty.value) {
    preview.value = page.value?.content_md ?? ''
    return
  }
  const controller = new AbortController()
  const timer = window.setTimeout(async () => {
    try {
      const result = await previewWiki(id, fields, controller.signal)
      if (!controller.signal.aborted) preview.value = result.content_md
    } catch (cause) {
      if (!controller.signal.aborted) previewError.value = errMsg(cause)
    }
  }, 300)
  onCleanup(() => {
    window.clearTimeout(timer)
    controller.abort()
  })
})

async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  actionError.value = ''
  savedNotice.value = ''
  try {
    await action()
  } catch (cause) {
    actionError.value = errMsg(cause)
  } finally {
    busy.value = false
  }
}

function save() {
  const value = input.value
  if (!canEdit.value || !value) return
  void run(async () => {
    const id = pageId.value
    const saved = await saveWiki(id, value)
    if (id !== pageId.value) return
    hydrate(saved.page)
    savedNotice.value = '已保存'
    await client.invalidateQueries({ queryKey: queryKeys.wikiListAll() })
    await refetch()
  })
}

function publish() {
  if (!canEdit.value || dirty.value || !input.value?.title.trim()) return
  void run(async () => {
    const id = pageId.value
    const { page: published } = await publishWiki(id)
    await client.invalidateQueries({ queryKey: queryKeys.wikiListAll() })
    if (id === pageId.value)
      await router.push({ name: 'wiki-detail', params: { slug: published.slug } })
  })
}

function retry() {
  const value = page.value
  if (!canEdit.value || !value || dirty.value) return
  void run(async () => {
    await generateWiki(value.problem_card_id, settings.$state)
    await refetch()
  })
}
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-5 px-4 py-8 sm:px-6">
    <Button size="sm"
      :to="{ name: 'wiki', query: { status: 'draft' } }"
      >返回待审核列表</Button>
    <PageHeader
      :title="page?.status === 'published' ? '编辑知识页' : '审核 Wiki 草稿'"
      desc="核对原始反馈和处理记录，保存修改后发布"
    />
    <Skeleton v-if="isPending" class="h-56 w-full" />
    <p v-else-if="error" role="alert" class="text-sm text-red-400">{{ error.message }}</p>
    <template v-else-if="page && form">
      <div class="flex flex-wrap items-center gap-3">
        <Button size="sm" :to="wikiSource(page)">查看来源问题卡片</Button>
        <WikiDeleteButton :key="page.id" :page="page" />
      </div>
      <div
        v-if="generating"
        role="status"
        class="rounded-lg border border-accent-500/40 p-3 text-sm text-ink-200"
      >
        正在生成草稿，完成后将自动刷新。
      </div>
      <div
        v-else-if="page.generation_status === 'failed'"
        class="flex flex-wrap items-center gap-3 rounded-lg border border-amber-700/60 p-3"
      >
        <p role="status" class="text-sm text-amber-400">
          {{ page.generation_error || '生成失败，可手动填写或重试' }}
        </p>
        <Button v-if="canEdit" size="sm" variant="outline" :disabled="busy || dirty" @click="retry"
          >重试生成</Button
        >
        <Button size="sm" to="/settings">模型设置</Button>
      </div>
      <div class="grid gap-4 lg:grid-cols-2">
        <Card class="min-w-0 p-4 sm:p-5">
          <fieldset :disabled="!canEdit || busy" class="min-w-0 space-y-4">
            <label class="block text-sm text-ink-300"
              >标题<Input v-model="form.title" maxlength="200" class="mt-1 w-full"
            /></label>
            <label v-for="field in textFields" :key="field.key" class="block text-sm text-ink-300">
              {{ field.label }}
              <Textarea v-model="form[field.key]" maxlength="4000" :rows="3" class="mt-1 w-full" />
              <span v-if="field.key === 'root_cause'" class="mt-1 block text-xs text-ink-400"
                >只能填处理备注中的真实根因，不要猜测；没有就留空。</span
              >
            </label>
            <label class="block text-sm text-ink-300"
              >标签<Input v-model="tags" class="mt-1 w-full" placeholder="用逗号分隔"
            /></label>
            <label class="block text-sm text-ink-300"
              >模块<Input v-model="form.module" maxlength="120" class="mt-1 w-full"
            /></label>
            <div class="grid gap-4 sm:grid-cols-2">
              <label class="min-w-0 text-sm text-ink-300"
                >引入版本<Input
                  v-model="form.introduced_version"
                  maxlength="120"
                  class="mt-1 w-full"
              /></label>
              <label class="min-w-0 text-sm text-ink-300"
                >修复版本<Input v-model="form.fixed_version" maxlength="120" class="mt-1 w-full"
              /></label>
            </div>
          </fieldset>
          <div v-if="canEdit" class="mt-4 flex flex-wrap items-center gap-3">
            <Button variant="outline" :disabled="busy || !dirty" @click="save">保存修改</Button>
            <Button
              v-if="page.status === 'draft'"
              :disabled="busy || dirty || !form.title.trim()"
              @click="publish"
              >发布知识页</Button
            >
            <span v-if="dirty" class="text-xs text-ink-400">有未保存修改</span>
            <span v-if="savedNotice" role="status" class="text-sm text-ink-300">{{
              savedNotice
            }}</span>
          </div>
          <p v-if="actionError" role="alert" class="mt-3 text-sm text-red-400">{{ actionError }}</p>
        </Card>
        <div class="min-w-0 space-y-4">
          <Card class="space-y-4 p-4 sm:p-5" aria-label="Wiki 实时预览">
            <p class="text-xs text-ink-400">实时预览</p>
            <p v-if="previewError" role="alert" class="text-sm text-red-400">{{ previewError }}</p>
            <WikiBody :content="preview" />
          </Card>
          <WikiLinksPanel
            :key="page.id"
            :page-id="page.id"
            :links="data?.links ?? []"
            :editable="!!canEdit"
            @changed="refetch"
          />
        </div>
      </div>
    </template>
  </div>
</template>
