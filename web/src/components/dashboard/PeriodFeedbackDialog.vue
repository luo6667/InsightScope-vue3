<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef } from 'vue'

import { listComments } from '@/api/api'
import { Button } from '@/components/ui'
import { formatTime } from '@/lib/format'

import { periodParams } from './periods'
import type { RangeValue } from './types'

const props = defineProps<{
  datasetId: string
  problemId: string
  title: string
  label: string
  range: RangeValue
  onClose: () => void
}>()
const page = ref(1)
const dialog = useTemplateRef<HTMLDialogElement>('dialog')
const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null
let savedOverflow = ''
const params = computed(() => ({
  ...periodParams(props.range),
  problemId: props.problemId,
  page: page.value,
  limit: 20,
}))
const { data, isFetching, error, refetch } = useQuery({
  queryKey: computed(() => ['problem-period-feedback', props.datasetId, params.value]),
  queryFn: () => listComments(props.datasetId, params.value),
  staleTime: 0,
  gcTime: 0,
  refetchOnWindowFocus: true,
})
onMounted(() => {
  savedOverflow = document.body.style.overflow
  document.body.style.overflow = 'hidden'
  dialog.value?.showModal()
})
onBeforeUnmount(() => {
  dialog.value?.close()
  document.body.style.overflow = savedOverflow
  if (opener?.isConnected) opener.focus()
})
function closeOnBackdrop(event: MouseEvent) {
  if (!dialog.value || event.target !== dialog.value) return
  const bounds = dialog.value.getBoundingClientRect()
  if (
    event.clientX < bounds.left ||
    event.clientX > bounds.right ||
    event.clientY < bounds.top ||
    event.clientY > bounds.bottom
  )
    props.onClose()
}

function trapFocus(event: KeyboardEvent) {
  const stops = Array.from(dialog.value?.querySelectorAll<HTMLElement>('a[href], button:not([disabled]), [tabindex="0"]') ?? [])
  if (!stops.length) return
  const index = stops.findIndex(element => element === document.activeElement)
  if (index < 0 || (event.shiftKey && index === 0) || (!event.shiftKey && index === stops.length - 1)) {
    event.preventDefault()
    stops[event.shiftKey ? stops.length - 1 : 0]?.focus()
  }
}
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      aria-labelledby="period-feedback-title"
      class="m-auto max-h-[85dvh] w-[90vw] max-w-3xl rounded-xl border border-ink-700 bg-ink-900 p-0 text-ink-100 backdrop:bg-black/60"
      @cancel.prevent="onClose"
      @click="closeOnBackdrop"
      @keydown.tab="trapFocus"
    >
      <div class="flex max-h-[85dvh] flex-col">
        <header class="shrink-0 border-b border-ink-800 p-4">
          <div class="flex items-center justify-between gap-3">
            <h2 id="period-feedback-title" class="font-medium">
              {{ label }} · {{ title }} · 反馈明细
            </h2>
            <Button size="sm" @click="onClose">关闭</Button>
          </div>
          <p class="mt-2 text-xs text-ink-400">
            {{ range.from }} ~ {{ range.to }} · 按当前归类结果查看，仅用于核查
          </p>
        </header>
        <div class="min-h-0 flex-1 overflow-y-auto p-4" aria-live="polite">
          <p v-if="isFetching" class="py-8 text-center text-sm text-ink-400">正在加载反馈…</p>
          <div v-else-if="error" class="text-sm text-red-500">
            <p>{{ error.message }}</p>
            <Button class="mt-3" size="sm" @click="refetch()">重试加载</Button>
          </div>
          <template v-else-if="data">
            <p v-if="!data.comments.length" class="py-8 text-sm text-ink-400">
              该时段暂无关联此问题的反馈。
            </p>
            <article
              v-for="comment in data.comments"
              :key="comment.id"
              class="border-b border-ink-800 py-4 first:pt-0 last:border-0"
            >
              <p class="whitespace-pre-wrap break-words text-sm">{{ comment.content }}</p>
              <p class="mt-2 text-xs text-ink-400">
                {{ comment.author }} · {{ formatTime(comment.timestamp) }} ·
                {{
                  !comment.analyzed
                    ? '未分析'
                    : comment.sentiment === 'pos'
                      ? '正面'
                      : comment.sentiment === 'neg'
                        ? '负面'
                        : '中性'
                }}
              </p>
              <div class="mt-2 flex flex-wrap gap-3 text-xs text-accent-600 dark:text-accent-400">
                <RouterLink
                  :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: comment.id } }"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="underline"
                  >查看原评论</RouterLink
                >
                <a
                  v-if="comment.sourceUrl"
                  :href="comment.sourceUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="underline"
                  >外部原文</a
                >
              </div>
            </article>
          </template>
        </div>
        <footer
          class="flex shrink-0 flex-wrap items-center justify-between gap-3 border-t border-ink-800 p-4 text-xs"
        >
          <RouterLink
            :to="{ path: '/problems', query: { dataset: datasetId, problem: problemId } }"
            target="_blank"
            rel="noopener noreferrer"
            class="text-accent-600 underline dark:text-accent-400"
            >前往问题处理</RouterLink
          >
          <div class="flex flex-wrap items-center gap-2">
            <span
              >共 {{ data?.total ?? 0 }} 条 · 第 {{ page }} /
              {{ Math.max(1, Math.ceil((data?.total ?? 0) / 20)) }} 页</span
            ><Button size="sm" :disabled="isFetching || page <= 1" @click="page--">上一页</Button
            ><Button
              size="sm"
              :disabled="isFetching || !data || page * 20 >= data.total"
              @click="page++"
              >下一页</Button
            >
          </div>
        </footer>
      </div>
    </dialog>
  </Teleport>
</template>
