<script setup lang="ts">
/**
 * 📘 ReportsView.vue —— 取代 src/views/ReportsPage.tsx
 *
 * 舆情报告页：AI 基于统计数据流式生成五段式周报，按数据集把历史存入 MySQL。
 * 首次打开时将此前保存在 localStorage 的报告迁入服务端；流式生成完整结束才写入历史。
 */
import { Clock, FileDown, FileText, Loader2, SquareStop, Trash2, Wand2 } from 'lucide-vue-next'
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import { toast } from 'vue-sonner'

import {
  createProblemReport,
  deleteDatasetReport,
  listDatasetReports,
  listProblemReports,
  saveDatasetReport,
} from '@/api/api'
import type { DatasetReport, DatasetStats, ProblemReport } from '@/api/types'
import DatasetPicker from '@/components/DatasetPicker.vue'
import { Button, Card, CardHeader, EmptyState, PageHeader } from '@/components/ui'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets, useDatasetStats } from '@/composables/useData'
import { useWorkflow } from '@/composables/useWorkflow'
import { streamChat } from '@/lib/ai'
import { REPORT_HISTORY_KEY } from '@/lib/constants'
import { downloadText } from '@/lib/download'
import { errMsg } from '@/lib/errors'
import { formatTime } from '@/lib/format'
import { readJson, writeJson } from '@/lib/storage'
import { useSettingsStore } from '@/stores/settings'

const REPORT_SYSTEM = `你是舆情分析专家。基于用户提供的评论统计数据，用中文 Markdown 输出一份「舆情周报」，结构：
# 舆情周报
## 一、总体态势（2-3 句话概述）
## 二、情感分析（正面/中性/负面占比 + 解读）
## 三、热点主题（top 主题及原因推测）
## 四、风险与负面问题（重点列负面主题/高发问题）
## 五、改进建议（3-5 条可执行建议）
要求：数据必须来自给定统计，禁止编造数字；语言简洁专业；用 Markdown 标题与列表。`

interface SavedReport {
  id: string
  datasetId: string
  datasetName: string
  createdAt: string
  content: string
}

function loadLegacyHistory(): SavedReport[] {
  return readJson<SavedReport[]>(REPORT_HISTORY_KEY, [])
}

function buildStatsText(stats: DatasetStats): string {
  const total = Math.max(1, stats.total)
  const pct = (n: number) => `${Math.round((n / total) * 100)}%`
  const topics = stats.topics
    .slice(0, 8)
    .map((t) => `${t.name}(${t.count})`)
    .join('、')
  const lastDays = stats.trend.slice(-7)
  const trendText = lastDays.length
    ? lastDays.map((d) => `${d.date}: 正${d.pos}/中${d.neu}/负${d.neg}`).join('；')
    : '无趋势数据'
  return [
    `评论总数：${stats.total}（已分析 ${stats.analyzed}）`,
    `情感分布：正面 ${stats.sentiment.pos}（${pct(stats.sentiment.pos)}）、中性 ${stats.sentiment.neu}（${pct(stats.sentiment.neu)}）、负面 ${stats.sentiment.neg}（${pct(stats.sentiment.neg)}）`,
    `热点主题：${topics || '无'}`,
    `近 7 天趋势：${trendText}`,
  ].join('\n')
}

const { datasetId, setDatasetId } = useCurrentDataset()
const route = useRoute()
const { active: workflowActive } = useWorkflow(datasetId)
const settings = useSettingsStore()

const { data: datasets } = useDatasets()
const canGenerate = computed(() => datasets.value?.find((row) => row.id === datasetId.value)?.permissions?.includes('generate_reports') ?? false)
const { data: stats } = useDatasetStats(datasetId)

const report = ref('')
const generating = ref(false)
const error = ref<string | null>(null)
// 历史记录按数据集各自隔离
const history = ref<DatasetReport[]>([])
const activeHistory = ref<DatasetReport | null>(null)
const reportReferences = computed(() => {
  const content = activeHistory.value?.content ?? report.value
  const ids = new Set<string>()
  for (const match of content.matchAll(/\[评论 #(\d+)\]\(\/comments\?dataset=(\d+)&comment=(\d+)\)/g)) {
    if (match[2] === datasetId.value && match[1] === match[3]) ids.add(match[1]!)
  }
  return [...ids]
})
watch([history, () => route.query.report], ([rows, id]) => {
  if (typeof id === 'string') activeHistory.value = rows.find((row) => row.id === id) ?? null
})
const problemReports = ref<ProblemReport[]>([])
const activeProblemReport = ref<ProblemReport | null>(null)
const creatingProblemReport = ref(false)
const abortRef = shallowRef<AbortController | null>(null)
// 生成代数：切换数据集/重复点击时使旧流失效，防止增量错写进新数据集
const genIdRef = ref(0)
const genDatasetRef = ref('')
const reportLoads = new Map<string, Promise<void>>()
// 用户点了「停止生成」：本次生成不算完成，已生成的内容保留在页面上但不写入历史
watch(
  datasetId,
  (id) => {
    history.value = []
    activeHistory.value = null
    problemReports.value = []
    activeProblemReport.value = null
    // 切换数据集时终止仍在跑的旧流
    abortRef.value?.abort()
    if (id) {
      void loadReports(id)
      void loadProblemReports(id)
    }
  },
  { immediate: true },
)

async function loadReports(id: string) {
  const previous = reportLoads.get(id)
  if (previous) await previous
  const task = loadReportsOnce(id)
  reportLoads.set(id, task)
  try {
    await task
  } finally {
    if (reportLoads.get(id) === task) reportLoads.delete(id)
  }
}

watch(canGenerate, (allowed) => {
  if (allowed && datasetId.value) void loadReports(datasetId.value)
})

async function loadReportsOnce(id: string) {
  try {
    const allowed = datasets.value?.find((row) => row.id === id)?.permissions?.includes('generate_reports')
    const legacy = allowed ? loadLegacyHistory().filter((h) => h.datasetId === id) : []
    for (const old of legacy) {
      const timestamp = new Date(old.createdAt)
      await saveDatasetReport(id, {
        sourceKey: `legacy:${old.id}`,
        datasetName: old.datasetName,
        content: old.content,
        createdAt: Number.isNaN(timestamp.getTime()) ? undefined : timestamp.toISOString(),
      })
    }
    if (legacy.length)
      writeJson(
        REPORT_HISTORY_KEY,
        loadLegacyHistory().filter((h) => !legacy.some((migrated) => migrated.id === h.id && migrated.datasetId === h.datasetId)),
      )
    const rows = await listDatasetReports(id)
    if (datasetId.value === id) history.value = rows
  } catch (e) {
    if (datasetId.value === id) error.value = errMsg(e)
  }
}

async function loadProblemReports(id: string) {
  try {
    const rows = await listProblemReports(id)
    if (datasetId.value === id) problemReports.value = rows
  } catch (e) {
    if (datasetId.value === id) error.value = errMsg(e)
  }
}

async function generateProblemReport() {
  if (!datasetId.value || creatingProblemReport.value) return
  const id = datasetId.value
  creatingProblemReport.value = true
  error.value = null
  try {
    const saved = await createProblemReport(id)
    if (datasetId.value !== id) return
    problemReports.value = [saved, ...problemReports.value]
    activeProblemReport.value = saved
    toast.success('问题处理报告已保存')
  } catch (e) {
    error.value = errMsg(e)
  } finally {
    creatingProblemReport.value = false
  }
}

// 卸载时终止流
onUnmounted(() => abortRef.value?.abort())

const generate = async () => {
  if (!datasetId.value || !stats.value || generating.value) return
  abortRef.value?.abort() // 终止旧流（若有）
  const genId = ++genIdRef.value
  genDatasetRef.value = datasetId.value
  const curDataset = datasetId.value
  const statsSnapshot = stats.value
  const datasetName = datasets.value?.find((d) => d.id === curDataset)?.name ?? '数据集'
  generating.value = true
  error.value = null
  report.value = ''
  activeHistory.value = null
  const ac = new AbortController()
  abortRef.value = ac
  try {
    await streamChat(
      settings,
      curDataset,
      [
        { role: 'system', content: REPORT_SYSTEM },
        { role: 'user', content: buildStatsText(stats.value) },
      ],
      (d) => {
        // 已切换到其他数据集或已被 abort：丢弃过期增量，避免污染新报告
        if (genIdRef.value !== genId || genDatasetRef.value !== curDataset || ac.signal.aborted)
          return
        report.value += d
      },
      ac.signal,
    )
    if (
      genIdRef.value === genId &&
      datasetId.value === curDataset &&
      !ac.signal.aborted &&
      report.value.trim()
    ) {
      const saved = await saveDatasetReport(curDataset, {
        sourceKey: `generated:${Date.now()}:${genId}`,
        datasetName,
        content: report.value,
        metrics: statsSnapshot,
      })
      if (datasetId.value !== curDataset || genIdRef.value !== genId || ac.signal.aborted) return
      history.value = [saved, ...history.value]
      toast.success('舆情周报已保存到 MySQL')
    }
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') return
    error.value = errMsg(e)
  } finally {
    // 只有最新一次生成才复位按钮状态
    if (genIdRef.value === genId) generating.value = false
  }
}

/** 手动停止流式生成：中止上游请求（后端同时会中断对模型服务的连接），已生成内容保留在页面上 */
const stop = () => {
  if (!generating.value) return
  abortRef.value?.abort()
  toast.info('已停止生成，当前内容保留在页面上（可手动导出）')
}

const exportMd = (text: string) => {
  downloadText(
    text,
    `舆情周报-${new Date().toLocaleDateString('zh-CN')}.md`,
    'text/markdown;charset=utf-8',
  )
}

const removeHistory = async (id: string) => {
  try {
    await deleteDatasetReport(datasetId.value, id)
    history.value = history.value.filter((h) => h.id !== id)
    if (activeHistory.value?.id === id) activeHistory.value = null
  } catch (e) {
    error.value = errMsg(e)
  }
}

const onDatasetChange = (id: string) => {
  setDatasetId(id)
  report.value = ''
}

// 侧栏标题：选中数据集且能在列表里找到时才显示「<名称> 的历史（n）」
const historyTitle = computed(() => {
  const found = datasetId.value ? datasets.value?.find((d) => d.id === datasetId.value) : undefined
  return datasetId.value && found
    ? `${found?.name} 的历史（${history.value.length}）`
    : `历史报告（${history.value.length}）`
})
</script>

<template>
  <div class="mx-auto max-w-4xl px-6 py-8">
    <PageHeader title="舆情报告" desc="AI 基于统计数据生成舆情周报，完整报告历史保存到 MySQL">
      <template #extra>
        <DatasetPicker
          :datasets="datasets"
          :dataset-id="datasetId"
          :on-change="onDatasetChange"
          :show-count="false"
        />
      </template>
    </PageHeader>

    <div v-if="!datasetId && history.length === 0" class="mt-8">
      <EmptyState
        title="选择数据集生成报告"
        desc="报告为五段式结构：总体态势 / 情感分析 / 热点主题 / 风险与负面 / 改进建议"
      >
        <template #icon>
          <FileText :size="26" :stroke-width="1.6" />
        </template>
      </EmptyState>
    </div>

    <Card v-if="datasetId" class="mt-6 p-5">
      <p v-if="workflowActive" class="mb-3 text-xs text-amber-500">自动流程尚未结束，单独生成的报告仅反映当前已保存的数据。<RouterLink :to="{ path: '/analysis', query: { dataset: datasetId }, hash: '#workflow-task' }" class="underline">查看任务</RouterLink></p>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div class="text-sm font-medium text-ink-100">问题处理报告</div>
          <p class="mt-1 text-xs text-ink-400">
            保存问题状态、处理记录和评论引用的快照，无需 AI Key
          </p>
        </div>
        <Button v-if="canGenerate" size="sm" :disabled="creatingProblemReport" @click="generateProblemReport">
          <FileText :size="14" />{{ creatingProblemReport ? '生成中…' : '生成处理报告' }}
        </Button>
      </div>
      <div v-if="problemReports.length" class="mt-4 flex flex-wrap gap-2">
        <button
          v-for="item in problemReports"
          :key="item.id"
          class="rounded-lg border px-3 py-1.5 text-xs transition-colors hover:border-accent-600"
          :class="activeProblemReport?.id === item.id ? 'border-accent-500 bg-accent-500/10 text-accent-500' : 'border-ink-700 text-ink-300'"
          :aria-pressed="activeProblemReport?.id === item.id"
          @click="activeProblemReport = item"
        >
          {{ formatTime(item.createdAt) }} · {{ item.metrics.problems }} 个问题
        </button>
      </div>
      <div v-if="activeProblemReport" class="mt-4 border-t border-ink-800 pt-4">
        <div class="mb-3 flex justify-end">
          <Button size="sm" variant="outline" @click="exportMd(activeProblemReport.content)">
            <FileDown :size="14" />导出 Markdown
          </Button>
        </div>
        <div class="whitespace-pre-wrap text-sm leading-relaxed text-ink-200">
          {{ activeProblemReport.content }}
        </div>
        <div
          v-if="activeProblemReport.references.length"
          class="mt-4 border-t border-ink-800 pt-3 text-xs text-ink-400"
        >
          引用的原始评论
        </div>
        <div
          v-for="reference in activeProblemReport.references"
          :key="`${reference.problemId}:${reference.commentId}`"
          class="mt-2 flex flex-wrap gap-2 text-xs"
        >
          <RouterLink
            :to="{ path: '/problems', query: { dataset: datasetId, problem: reference.problemId } }"
            class="text-accent-400 underline"
            >问题卡片</RouterLink
          >
          <RouterLink
            :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: reference.commentId } }"
            class="text-accent-400 underline"
            >评论 #{{ reference.commentId }}</RouterLink
          >
          <a
            v-if="reference.sourceUrl"
            :href="reference.sourceUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="text-accent-400 underline"
            >外部原文</a
          >
          <span class="text-ink-400">{{ reference.content }}</span>
        </div>
      </div>
    </Card>

    <div class="mt-6 grid gap-4 lg:grid-cols-[1fr_260px]">
      <!-- 生成区 -->
      <div>
        <div v-if="datasetId" class="flex flex-wrap items-center gap-2">
          <Button v-if="canGenerate && !generating" variant="primary" :disabled="!stats" @click="generate">
            <Wand2 :size="15" />
            单独生成 AI 报告
          </Button>
          <Button v-else variant="primary" disabled>
            <Loader2 :size="15" class="animate-spin" />
            生成中…
          </Button>
          <Button v-if="generating" variant="outline" @click="stop">
            <SquareStop :size="15" />
            停止生成
          </Button>
          <Button v-if="report" variant="outline" @click="exportMd(report)">
            <FileDown :size="15" />
            导出 Markdown
          </Button>
        </div>

        <div
          v-if="datasetId && !settings.apiKey"
          class="mt-3 rounded-lg border border-amber-600/50 bg-amber-100 px-3.5 py-2.5 text-xs text-amber-800 dark:border-amber-800/50 dark:bg-amber-950/25 dark:text-amber-300"
        >
          尚未配置 API key，先到「设置」填入
        </div>
        <div v-if="error" class="mt-3 text-xs text-red-600 dark:text-red-400">{{ error }}</div>

        <Card class="mt-4">
          <CardHeader
            :title="activeHistory ? `历史报告 · ${activeHistory.datasetName}` : '舆情周报'"
          >
            <template #icon>
              <FileText :size="15" />
            </template>
          </CardHeader>
          <div class="min-h-40 p-5">
            <div
              v-if="!report && !generating && !activeHistory"
              class="flex h-40 items-center justify-center text-xs text-ink-400"
            >
              {{
                datasetId
                  ? '点击上方「生成舆情周报」开始生成'
                  : '从右侧历史记录查看，或选择数据集生成'
              }}
            </div>
            <div
              v-if="generating && !report"
              class="flex h-40 items-center justify-center gap-2 text-xs text-ink-400"
            >
              <Loader2 :size="14" class="animate-spin text-accent-600 dark:text-accent-400" />
              AI 正在撰写报告…
            </div>
            <div
              v-if="report || activeHistory"
              class="whitespace-pre-wrap text-[13px] leading-relaxed text-ink-100"
            >
              {{ activeHistory ? activeHistory.content : report }}
            </div>
            <nav v-if="reportReferences.length" aria-label="报告原文依据" class="mt-4 flex flex-wrap gap-3 border-t border-ink-800 pt-3 text-xs">
              <RouterLink v-for="id in reportReferences" :key="id" :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: id } }" class="text-accent-500 underline">查看评论 #{{ id }}</RouterLink>
            </nav>
          </div>
        </Card>
      </div>

      <!-- 历史列表（当前数据集） -->
      <div>
        <div class="mb-2 flex items-center gap-2 text-xs font-medium text-ink-300">
          <Clock :size="13" class="text-ink-400" />
          {{ historyTitle }}
        </div>
        <div class="space-y-2">
          <div
            v-if="history.length === 0"
            class="rounded-lg border border-dashed border-ink-700 p-4 text-center text-xs text-ink-400"
          >
            暂无历史报告
          </div>
          <div
            v-for="h in history"
            :key="h.id"
            class="rounded-lg border p-3 transition-colors"
            :class="activeHistory?.id === h.id ? 'border-accent-500 bg-accent-500/10 ring-1 ring-accent-500/40' : 'border-ink-800 bg-ink-900 hover:border-ink-600'"
          >
            <button class="w-full rounded text-left focus-visible:outline-2 focus-visible:outline-accent-500" :aria-pressed="activeHistory?.id === h.id" @click="activeHistory = h">
              <div class="flex items-center justify-between gap-2">
                <span class="truncate text-[13px] font-medium text-ink-100">{{ h.datasetName }}</span>
                <span v-if="activeHistory?.id === h.id" class="shrink-0 rounded bg-accent-500/15 px-1.5 py-0.5 text-[11px] text-accent-500">当前查看</span>
              </div>
              <div class="mt-0.5 text-[11px] text-ink-400">{{ formatTime(h.createdAt) }}</div>
            </button>
            <div class="mt-2 flex gap-1">
              <button
                class="rounded bg-ink-800 px-2 py-0.5 text-[11px] text-ink-300 hover:bg-ink-700"
                @click="exportMd(h.content)"
              >
                导出
              </button>
              <button
v-if="canGenerate"
                class="rounded px-2 py-0.5 text-[11px] text-ink-400 hover:text-red-600 dark:hover:text-red-400"
                @click="removeHistory(h.id)"
              >
                <Trash2 :size="11" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
