<script setup lang="ts">
import { BrainCircuit, Eraser, Pause, Play, RotateCcw, Square } from 'lucide-vue-next'
import { motion } from 'motion-v'
import { computed, ref, watch } from 'vue'

import {
  cancelAnalysis,
  pauseAnalysis,
  resetAnalysis,
  resumeAnalysis,
  startAnalysis,
} from '@/api/api'
import { Badge, Button, Card, CardHeader } from '@/components/ui'
import { useAnalysisJob } from '@/composables/useData'
import { useDatasetSocket } from '@/composables/useDatasetSocket'
import { useInvalidateDataset } from '@/composables/useInvalidateDataset'
import { errMsg } from '@/lib/errors'
import { analysisRunSchema, firstError } from '@/lib/validation'
import { useSettingsStore } from '@/stores/settings'

const jobTone: Record<string, 'neutral' | 'pos' | 'neg' | 'accent'> = {
  pending: 'neutral',
  running: 'accent',
  paused: 'neutral',
  done: 'pos',
  failed: 'neg',
}

const props = defineProps<{
  datasetId: string
  workflowActive: boolean
  canAnalyze: boolean
  modelConfigError: string
}>()
const datasetId = computed(() => props.datasetId)
const settings = useSettingsStore()
const invalidate = useInvalidateDataset()
const { data: job } = useAnalysisJob(datasetId)

const busy = ref(false)
const error = ref<string | null>(null)
watch([datasetId, () => props.modelConfigError], () => {
  error.value = null
})

// socket 进度实时推送（datasetId 变化由 useDatasetSocket 内部自动重订阅）
useDatasetSocket(datasetId, {
  'analysis:progress': () => invalidate.job(datasetId.value),
})

const run = async (fn: (id: string) => Promise<unknown>) => {
  const id = datasetId.value
  if (!id || !props.canAnalyze || props.workflowActive || busy.value) return
  busy.value = true
  error.value = null
  try {
    await fn(id)
    invalidate.job(id)
  } catch (e) {
    if (datasetId.value === id) error.value = errMsg(e)
  } finally {
    busy.value = false
  }
}

const pct = computed(() => {
  const j = job.value
  return j && j.total > 0 ? Math.min(100, Math.round((j.processed / j.total) * 100)) : 0
})
const active = computed(() => {
  const j = job.value
  return !!j && ['running', 'pending', 'paused'].includes(j.status)
})

const jobTitle = computed(() => {
  const j = job.value
  if (!j) return ''
  const label =
    j.status === 'done'
      ? '已完成'
      : j.status === 'failed'
        ? '失败'
        : j.status === 'paused'
          ? '已暂停'
          : '进行中'
  return `分析任务 · ${label}`
})

// 运行前必填校验（与后端 createAnalysisBodySchema 对齐）:设置页允许留空,但分析必须填齐
const start = () => {
  void run((id) => {
    const parsed = analysisRunSchema.safeParse({
      apiKey: settings.apiKey,
      baseUrl: settings.baseUrl,
      model: settings.model,
      temperature: settings.temperature,
    })
    if (!parsed.success) throw new Error(firstError(parsed.error))
    return startAnalysis(id, { ...parsed.data, concurrency: 6 })
  })
}

const pause = () => {
  void run(pauseAnalysis)
}

const resume = () => {
  void run(resumeAnalysis)
}

const cancel = () => {
  void run(cancelAnalysis)
}

const clearResults = () => {
  if (confirm('确认清空该数据集的全部分析结果？评论将重置为未分析状态，可重新分析。')) {
    void run(async (id) => {
      await resetAnalysis(id)
      invalidate.stats(id)
    })
  }
}
</script>

<template>
  <section
    v-if="canAnalyze || (job && !workflowActive)"
    class="mt-4 border-t border-ink-800 pt-3"
    aria-label="单独分析评论"
  >
    <div v-if="canAnalyze" class="flex flex-wrap items-center gap-2">
      <Button
        variant="outline"
        size="sm"
        :disabled="busy || active || workflowActive || !!modelConfigError"
        @click="start"
      >
        <Play :size="15" />
        仅分析情感、主题与关键词
      </Button>
      <Button
        v-if="!workflowActive && job?.status === 'running'"
        variant="outline"
        size="sm"
        :disabled="busy"
        @click="pause"
      >
        <Pause :size="14" />
        暂停
      </Button>
      <Button
        v-if="!workflowActive && job?.status === 'paused'"
        variant="outline"
        size="sm"
        :disabled="busy"
        @click="resume"
      >
        <RotateCcw :size="14" />
        恢复
      </Button>
      <Button
        v-if="active && !workflowActive"
        variant="danger"
        size="sm"
        :disabled="busy"
        @click="cancel"
      >
        <Square :size="14" />
        取消
      </Button>
      <Button variant="ghost" size="sm" :disabled="busy || workflowActive" @click="clearResults">
        <Eraser :size="14" />
        清空分析结果
      </Button>
    </div>

    <div v-if="error" role="alert" class="mt-3 text-xs text-red-600 dark:text-red-400">
      {{ error }}
    </div>

    <Card v-if="job && !workflowActive" class="mt-5">
      <CardHeader :title="jobTitle">
        <template #icon>
          <BrainCircuit :size="15" />
        </template>
        <template #extra>
          <Badge :tone="jobTone[job.status]">{{ job.status }}</Badge>
        </template>
      </CardHeader>
      <div class="p-5">
        <div class="flex items-center justify-between text-[13px] text-ink-300">
          <span class="tabular-nums">{{ job.processed }} / {{ job.total }} 条</span>
          <span class="tabular-nums">{{ pct }}%</span>
        </div>
        <div
          class="mt-2 h-1.5 overflow-hidden rounded-full bg-ink-800"
          role="progressbar"
          aria-label="评论分析进度"
          :aria-valuenow="pct"
          :aria-valuemin="0"
          :aria-valuemax="100"
        >
          <motion.div
            class="h-full rounded-full bg-accent-500"
            :initial="false"
            :animate="{ width: `${pct}%` }"
            :transition="{ duration: 0.4, ease: 'easeOut' }"
          />
        </div>
        <div class="mt-3 flex gap-4 text-xs text-ink-400">
          <span
            >失败
            <span class="tabular-nums text-red-600 dark:text-red-400">{{ job.failed }}</span></span
          >
          <span
            >并发 <span class="tabular-nums">{{ job.concurrency }}</span></span
          >
        </div>
      </div>
    </Card>

    <div
      v-if="job?.status === 'done' && !workflowActive"
      class="mt-4 rounded-lg border border-emerald-600/50 bg-emerald-100 px-4 py-3 text-sm text-emerald-800 dark:border-emerald-800/50 dark:bg-emerald-950/20 dark:text-emerald-300"
    >
      分析完成，<RouterLink
        :to="{ name: 'dashboard', query: { dataset: datasetId } }"
        class="underline"
        >前往监控台</RouterLink
      >查看情感分布、主题和趋势。
    </div>
  </section>
</template>
