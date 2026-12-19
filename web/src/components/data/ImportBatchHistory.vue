<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { FileSpreadsheet } from 'lucide-vue-next'
import { computed } from 'vue'

import { get } from '@/api/client'
import { queryKeys } from '@/api/queryKeys'
import { formatTime } from '@/lib/format'

const props = defineProps<{ datasetId: string; limit?: number }>()

interface ImportBatch {
  id: string
  fileName: string
  addedCount: number
  skippedCount: number
  failedCount: number
  createdAt: string
}

const { data, isPending, isError } = useQuery({
  queryKey: computed(() => queryKeys.importBatches(props.datasetId)),
  queryFn: ({ queryKey: [, datasetId] }) => get<{ batches: ImportBatch[] }>(`/datasets/${datasetId}/import-batches`),
})
const batches = computed(() => data.value?.batches?.slice(0, props.limit) ?? [])
</script>

<template>
  <p v-if="isPending" class="text-sm text-ink-400" role="status">正在加载导入记录…</p>
  <p v-else-if="isError" class="text-sm text-red-600 dark:text-red-400" role="status">暂时无法加载导入记录。</p>
  <ul v-else-if="batches.length" class="space-y-2">
    <li v-for="batch in batches" :key="batch.id" class="flex flex-wrap items-center gap-3 rounded-lg bg-ink-850 px-3 py-2.5">
      <FileSpreadsheet :size="16" aria-hidden="true" class="shrink-0 text-ink-500" />
      <div class="min-w-0 flex-1">
        <p class="break-words text-sm font-medium text-ink-100">{{ batch.fileName || '导入批次' }}</p>
        <time :datetime="batch.createdAt" class="text-xs text-ink-500">{{ formatTime(batch.createdAt) }}</time>
      </div>
      <span class="shrink-0 text-sm font-medium tabular-nums text-ink-300">新增 {{ batch.addedCount }} 条</span>
      <span v-if="batch.skippedCount" class="text-xs text-ink-500">跳过 {{ batch.skippedCount }} 条</span>
      <span v-if="batch.failedCount" class="text-xs text-red-600 dark:text-red-400">无效 {{ batch.failedCount }} 条</span>
    </li>
  </ul>
  <p v-else class="rounded-lg bg-ink-850 p-3 text-sm text-ink-400">暂无导入批次记录。</p>
</template>
