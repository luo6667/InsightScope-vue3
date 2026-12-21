<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'

import { get, post } from '@/api/client'
import type { DatasetPermission } from '@/api/types'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import { Button, Card } from '@/components/ui'
import { useDatasets } from '@/composables/useData'
import { useWorkflow } from '@/composables/useWorkflow'
import { errMsg } from '@/lib/errors'
import { analysisRunSchema, firstError } from '@/lib/validation'
import { useSettingsStore } from '@/stores/settings'

const props = defineProps<{ datasetId: string; externalStart?: boolean }>()
const settings = useSettingsStore()
const modelValidation = computed(() => analysisRunSchema.safeParse(settings.$state))
const modelConfigError = computed(() => modelValidation.value.success ? '' : firstError(modelValidation.value.error))
const client = useQueryClient()
const { data: datasets } = useDatasets()
const { data: job, active, refetch, error: queryError, isPending } = useWorkflow(() => props.datasetId)
const permissions = computed(() => datasets.value?.find((row) => row.id === props.datasetId)?.permissions ?? [])
const canAnalyze = computed(() => permissions.value.includes('run_analysis'))
const required: DatasetPermission[] = ['view', 'run_analysis', 'manage_problems', 'generate_reports']
const canRun = computed(() => required.every((permission) => permissions.value.includes(permission)))
const busy = ref(false)
const canStart = computed(() => canRun.value && !busy.value && !active.value && !isPending.value && !queryError.value && !modelConfigError.value)
function start() {
  if (canStart.value) void action('start')
}
function startFull() {
  if (canStart.value) void action('start-full')
}
const error = ref('')
const showItems = ref(false)
const page = ref(1)
const confirmations = {
  start: {
    title: '启动一键 AI 自动分析',
    message: '将分析本次未归类评论，自动写入问题与好评并保存报告。\n运行期间相关修改将锁定；本次任务开始后新增的评论留到下次处理。',
    label: '确认启动',
  },
  'start-full': {
    title: '全量重新分析',
    message: '将重新分析当前数据集内的全部评论，包括已经分析和归类的评论，并生成新报告。\n成功的新分析会覆盖旧的情感、主题和关键词。已有的一键自动归类可能调整，人工确认等其他归类会保留。归类失败或无法判断时，保留原关联。\n运行期间相关修改将锁定；任务开始后新增的评论留到下次处理。',
    label: '确认全量重新分析',
  },
  stop: {
    title: '停止自动分析',
    message: '停止后保留已完成结果，不再生成本次最终报告。确认停止当前自动流程吗？',
    label: '确认停止',
  },
}
const pendingAction = ref<{ name: keyof typeof confirmations; datasetId: string; jobId?: string | number } | null>(null)
type Result = { commentId: string; content: string; status: string; kind: string; reason: string; error: string }
const { data: results } = useQuery({
  queryKey: computed(() => ['workflow-items', job.value?.id, page.value, job.value?.processed]),
  queryFn: () => get<{ items: Result[]; total: number }>(`/datasets/${props.datasetId}/workflows/${job.value?.id}/items`, { page: page.value }),
  enabled: computed(() => showItems.value && !!job.value),
})
const stages: Record<string, string> = { analysis: '情感、主题与关键词', classification: '问题与好评归类', report: '生成并保存 AI 报告', done: '报告已保存' }
const states: Record<string, string> = { pending: '等待执行', running: '运行中', paused: '已暂停', stopped: '已停止', failed: '任务失败', partial: '部分完成', completed: '已完成' }
const resultStates: Record<string, string> = { pending: '待处理', done: '已归类', failed: '处理失败', unassigned: '保留未归类', skipped: '已跳过' }
const pct = computed(() => {
  const row = job.value
  if (!row) return 0
  return Math.min(100, Math.round((row.analysisDone + row.processed + (row.stage === 'done' ? 1 : 0)) / (row.total * 2 + 1) * 100))
})
const summary = computed(() => job.value
  ? `${states[job.value.status]}${active.value ? ` · ${pct.value}%` : ''}`
  : '')
defineExpose({ start, startFull, canStart, canRun, summary })
watch(() => props.datasetId, () => { error.value = ''; showItems.value = false; page.value = 1; pendingAction.value = null })
watch(canRun, allowed => { if (!allowed) pendingAction.value = null })
watch(modelValidation, () => { error.value = '' })
watch(() => job.value?.id, () => { page.value = 1 })
watch(() => job.value?.status, (status, previous) => {
  if (previous && status !== previous) {
    void client.invalidateQueries({ queryKey: ['datasets'] })
    if (status && !['pending', 'running', 'paused'].includes(status)) window.dispatchEvent(new CustomEvent('insight:workflow-finished', { detail: props.datasetId }))
  }
})
async function action(name: string, confirmed = false) {
  if (busy.value || !props.datasetId) return
  const starting = name === 'start' || name === 'start-full'
  const config = modelValidation.value
  if ((starting || name === 'retry') && !config.success) { error.value = firstError(config.error); return }
  if (!confirmed && (name === 'start' || name === 'start-full' || name === 'stop')) { pendingAction.value = { name, datasetId: props.datasetId, jobId: job.value?.id }; return }
  const id = props.datasetId
  busy.value = true
  error.value = ''
  try {
    const body = (starting || name === 'retry') && config.success ? config.data : {}
    const path = starting
      ? `/datasets/${id}/workflows${name === 'start-full' ? '?scope=all' : ''}`
      : `/datasets/${id}/workflows/${job.value?.id}/${name}`
    await post(path, body)
    if (id === props.datasetId) await refetch()
  } catch (cause) { if (id === props.datasetId) error.value = errMsg(cause) } finally { busy.value = false }
}
function confirmAction() {
  const pending = pendingAction.value
  pendingAction.value = null
  if (!pending || !canRun.value || pending.datasetId !== props.datasetId) return
  if (pending.name === 'stop' ? pending.jobId !== job.value?.id : !canStart.value) return
  void action(pending.name, true)
}
</script>

<template>
  <Card v-if="datasetId" class="my-4 p-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div><h2 class="text-sm font-medium text-ink-100">一键 AI 自动分析</h2><p class="mt-1 text-xs text-ink-400">分析未归类评论 → 自动归类问题与好评 → 生成报告。当前任务范围固定，之后新增评论留到下次。</p></div>
      <div v-if="canRun && !externalStart" class="flex flex-wrap gap-2">
        <Button size="sm" variant="primary" :disabled="!canStart" @click="start">一键自动分析</Button>
        <Button size="sm" :disabled="!canStart" @click="startFull">全量重新分析</Button>
      </div>
    </div>
    <p v-if="canAnalyze && modelConfigError && !externalStart" role="status" class="mt-3 text-sm text-amber-600 dark:text-amber-400">{{ modelConfigError }}。模型设置按账号保存在当前浏览器，历史任务和报告仍可查看。<Button size="sm" to="/settings" class="ml-1">前往模型设置</Button></p>
    <p v-if="error" role="alert" class="mt-3 text-sm text-red-400">{{ error }}</p>
    <p v-if="queryError" role="alert" class="mt-3 text-sm text-red-400">任务状态暂时无法获取，正在重试；请检查服务和数据库迁移。</p>
    <template v-if="job">
      <p class="mt-3 text-sm text-ink-200">任务 #{{ job.id }} · {{ states[job.status] }} · {{ stages[job.stage] }} · {{ pct }}%</p>
      <div class="mt-2 h-2 overflow-hidden rounded-full bg-ink-800" role="progressbar" aria-label="自动流程进度" :aria-valuenow="pct" aria-valuemin="0" aria-valuemax="100"><div class="h-full bg-accent-500 transition-all" :style="{ width: `${pct}%` }"></div></div>
      <p class="mt-2 text-xs text-ink-400">范围 {{ job.total }} 条 · 分析 {{ job.analysisDone }} 条 · 归类阶段处理 {{ job.processed }} 条 · 已归类 {{ job.assigned }} 条 · 失败 {{ job.failed }} 条 · 未归类或跳过 {{ job.unassigned }} 条</p>
      <p v-if="active" class="mt-2 text-xs text-amber-500">正在自动处理中；归类和类型修改已锁定。暂停后仍保持锁定，当前批次结束后暂停。</p>
      <p v-if="job.error" class="mt-2 text-sm text-red-400">{{ job.error }}</p>
      <div class="mt-3 flex flex-wrap gap-2">
        <Button v-if="canRun && ['pending', 'running'].includes(job.status)" size="sm" :disabled="busy" @click="action('pause')">暂停整个流程</Button>
        <Button v-if="canRun && job.status === 'paused'" size="sm" :disabled="busy" @click="action('resume')">继续自动流程</Button>
        <Button v-if="canRun && active" size="sm" variant="danger" :disabled="busy" @click="action('stop')">停止自动流程</Button>
        <Button v-if="canRun && ['failed', 'stopped', 'partial'].includes(job.status)" size="sm" :disabled="busy || !!modelConfigError" @click="action('retry')">重试失败或未完成部分</Button>
        <RouterLink
          v-if="job.status === 'completed' || job.status === 'partial'"
          :to="{ name: 'problems', query: { dataset: datasetId, tab: 'quality' } }"
          class="inline-flex h-8 items-center justify-center rounded-lg border border-ink-700 px-3 text-xs font-medium text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-500"
          >查看归类评估</RouterLink
        >
        <RouterLink v-if="job.reportId" :to="{ name: 'reports', query: { tab: 'weekly', dataset: datasetId, report: String(job.reportId) } }" class="inline-flex h-8 items-center justify-center rounded-lg border border-ink-700 px-3 text-xs font-medium text-ink-300 transition-colors hover:bg-ink-850 hover:text-ink-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-500">查看自动报告</RouterLink>
        <Button size="sm" variant="outline" @click="showItems = !showItems">{{ showItems ? '收起结果' : '查看逐条结果' }}</Button>
      </div>
      <div v-if="showItems" class="mt-3 max-h-80 overflow-y-auto text-xs">
        <div v-for="item in results?.items ?? []" :key="item.commentId" class="break-words border-t border-ink-800 py-2"><p>{{ item.content }}</p><p class="mt-1 text-ink-400">{{ resultStates[item.status] ?? '待处理' }} · {{ item.kind === 'praise' ? '好评' : item.kind === 'problem' ? '问题' : '待处理' }} · {{ item.reason }} {{ item.error }}</p></div>
        <div class="mt-2 flex items-center gap-2"><Button size="sm" :disabled="page <= 1" @click="page--">上一页</Button><span>第 {{ page }} 页</span><Button size="sm" :disabled="page * 20 >= (results?.total ?? 0)" @click="page++">下一页</Button></div>
      </div>
    </template>
  </Card>
  <ConfirmationDialog
    v-if="pendingAction"
    :title="confirmations[pendingAction.name].title"
    :message="confirmations[pendingAction.name].message"
    :confirm-label="confirmations[pendingAction.name].label"
    :danger="pendingAction.name !== 'start'"
    :on-confirm="confirmAction"
    :on-cancel="() => pendingAction = null"
  />
</template>
