<script setup lang="ts">
import { Clock, FileDown, FileText, Loader2, SquareStop, Trash2, Wand2 } from 'lucide-vue-next'
import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import type { LocationQueryRaw } from 'vue-router'
import { useRoute, useRouter } from 'vue-router'
import { toast } from 'vue-sonner'

import {
  createProblemReport,
  deleteDatasetReport,
  deleteProblemReport,
  listDatasetReports,
  listProblemReports,
  saveDatasetReport,
} from '@/api/api'
import type { DatasetReport, ProblemReport } from '@/api/types'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import DatasetPicker from '@/components/DatasetPicker.vue'
import ReportMarkdown from '@/components/ReportMarkdown.vue'
import { Button, Card, CardHeader, EmptyState, PageHeader } from '@/components/ui'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets, useDatasetStats } from '@/composables/useData'
import { useWorkflow } from '@/composables/useWorkflow'
import { streamChat } from '@/lib/ai'
import { getCurrentUser } from '@/lib/auth'
import { REPORT_HISTORY_KEY } from '@/lib/constants'
import { downloadText } from '@/lib/download'
import { errMsg } from '@/lib/errors'
import { formatTime } from '@/lib/format'
import { readJson, writeJson } from '@/lib/storage'
import { buildStatsText, REPORT_SYSTEM } from '@/lib/weeklyReportPrompt'
import { useSettingsStore } from '@/stores/settings'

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

const { datasetId, setDatasetId } = useCurrentDataset()
const route = useRoute()
const router = useRouter()
const isAdmin = getCurrentUser()?.role === 'admin'
const { active: workflowActive } = useWorkflow(datasetId)
const settings = useSettingsStore()

const tabs = [
  { id: 'processing', label: '处理报告' },
  { id: 'weekly', label: 'AI 周报' },
] as const
type ReportTab = (typeof tabs)[number]['id']

const linkedReportId = computed(() =>
  typeof route.query.report === 'string' ? route.query.report : '',
)
const activeTab = computed(() =>
  tabs.find((tab) => tab.id === route.query.tab)?.id ??
  (linkedReportId.value ? 'weekly' : 'processing'),
)

function tabLink(tab: ReportTab) {
  const query: LocationQueryRaw = { ...route.query, tab }
  if (query.dataset === undefined && datasetId.value) query.dataset = datasetId.value
  return { name: 'reports', query, hash: route.hash }
}

const { data: datasets } = useDatasets()
const canGenerate = computed(() => datasets.value?.find((row) => row.id === datasetId.value)?.permissions?.includes('generate_reports') ?? false)
const { data: stats } = useDatasetStats(datasetId)

const report = ref('')
const generating = ref(false)
const weeklyError = ref<string | null>(null)
// 历史记录按数据集各自隔离
const history = ref<DatasetReport[]>([])
const selectedHistoryId = ref('')
const activeHistory = computed(() => history.value.find((row) => row.id === selectedHistoryId.value))
const reportReferences = computed(() => {
  const content = activeHistory.value?.content ?? report.value
  const ids = new Set<string>()
  for (const match of content.matchAll(/\[评论 #(\d+)\]\(\/comments\?dataset=(\d+)&comment=(\d+)\)/g)) {
    if (match[2] === datasetId.value && match[1] === match[3]) ids.add(match[1]!)
  }
  return [...ids]
})
watch(
  [datasetId, linkedReportId],
  ([, id]) => { selectedHistoryId.value = id },
  { immediate: true },
)
const problemReports = ref<ProblemReport[]>([])
const activeProblemReport = ref<ProblemReport | null>(null)
const pendingDelete = ref<{ tab: ReportTab; id: string; datasetId: string } | null>(null)
const deletingReport = ref(false)
const creatingProblemReport = ref(false)
const problemError = ref<string | null>(null)
const abortRef = shallowRef<AbortController | null>(null)
// 生成代数：切换数据集/重复点击时使旧流失效，防止增量错写进新数据集
const genIdRef = ref(0)
const reportLoads = new Map<string, Promise<void>>()
// 用户点了「停止生成」：本次生成不算完成，已生成的内容保留在页面上但不写入历史
watch(
  datasetId,
  (id) => {
    history.value = []
    report.value = ''
    weeklyError.value = null
    problemReports.value = []
    activeProblemReport.value = null
    pendingDelete.value = null
    problemError.value = null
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
    if (datasetId.value === id) weeklyError.value = errMsg(e)
  }
}

async function loadProblemReports(id: string) {
  try {
    const rows = await listProblemReports(id)
    if (datasetId.value === id) problemReports.value = rows
  } catch (e) {
    if (datasetId.value === id) problemError.value = errMsg(e)
  }
}

async function generateProblemReport() {
  if (!datasetId.value || creatingProblemReport.value) return
  const id = datasetId.value
  creatingProblemReport.value = true
  problemError.value = null
  try {
    const saved = await createProblemReport(id)
    if (datasetId.value !== id) return
    problemReports.value = [saved, ...problemReports.value]
    activeProblemReport.value = saved
    toast.success('问题处理报告已保存')
  } catch (e) {
    if (datasetId.value === id) problemError.value = errMsg(e)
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
  const curDataset = datasetId.value
  const statsSnapshot = stats.value
  const datasetName = datasets.value?.find((d) => d.id === curDataset)?.name ?? '数据集'
  generating.value = true
  weeklyError.value = null
  report.value = ''
  selectedHistoryId.value = ''
  const ac = new AbortController()
  abortRef.value = ac
  try {
    await streamChat(
      settings,
      curDataset,
      [
        { role: 'system', content: REPORT_SYSTEM },
        { role: 'user', content: buildStatsText(statsSnapshot) },
      ],
      (d) => {
        // 已切换到其他数据集或已被 abort：丢弃过期增量，避免污染新报告
        if (genIdRef.value !== genId || datasetId.value !== curDataset || ac.signal.aborted)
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
    if (!ac.signal.aborted && datasetId.value === curDataset && genIdRef.value === genId) {
      weeklyError.value = errMsg(e)
    }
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

const exportMd = (text: string, title = '舆情周报') => {
  downloadText(
    text,
    `${title}-${new Date().toLocaleDateString('zh-CN')}.md`,
    'text/markdown;charset=utf-8',
  )
}

function confirmReportDelete(tab: ReportTab, id: string) {
  if (!isAdmin || deletingReport.value || !datasetId.value) return
  pendingDelete.value = { tab, id, datasetId: datasetId.value }
}

async function removeReport() {
  const target = pendingDelete.value
  if (!isAdmin || !target || deletingReport.value || target.datasetId !== datasetId.value) return
  pendingDelete.value = null
  const { tab, id, datasetId: currentDataset } = target
  const error = tab === 'processing' ? problemError : weeklyError
  error.value = null
  deletingReport.value = true
  try {
    await (tab === 'processing' ? deleteProblemReport : deleteDatasetReport)(currentDataset, id)
    if (datasetId.value !== currentDataset) return
    if (tab === 'processing') {
      problemReports.value = problemReports.value.filter((row) => row.id !== id)
      if (activeProblemReport.value?.id === id) activeProblemReport.value = null
      await loadProblemReports(currentDataset)
    } else {
      if (!generating.value && history.value.find((row) => row.id === id)?.content === report.value) {
        report.value = ''
      }
      history.value = history.value.filter((row) => row.id !== id)
      if (selectedHistoryId.value === id) selectedHistoryId.value = ''
      if (linkedReportId.value === id) {
        await router.replace({ query: { ...route.query, tab: 'weekly', report: undefined }, hash: route.hash })
      }
      await loadReports(currentDataset)
    }
  } catch (e) {
    if (datasetId.value === currentDataset) error.value = errMsg(e)
  } finally {
    deletingReport.value = false
  }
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
  <div class="mx-auto max-w-4xl px-2 py-6 sm:px-6 sm:py-8">
    <PageHeader title="舆情报告" desc="处理报告保存问题处置的证据快照，AI 周报基于评论统计生成周期综述。">
      <template #extra>
        <DatasetPicker
          :datasets="datasets"
          :dataset-id="datasetId"
          :on-change="setDatasetId"
          :show-count="false"
        />
      </template>
    </PageHeader>

    <nav aria-label="报告标签" class="mt-4 flex gap-2 border-b border-ink-800">
      <RouterLink
        v-for="tab in tabs"
        :key="tab.id"
        v-slot="{ href, navigate }"
        :to="tabLink(tab.id)"
        custom
      >
        <a
          :href="href"
          :aria-current="activeTab === tab.id ? 'page' : undefined"
          class="border-b-2 px-4 py-2 text-sm font-medium"
          :class="
            activeTab === tab.id
              ? 'border-accent-500 text-accent-600 dark:text-accent-400'
              : 'border-transparent text-ink-400 hover:text-ink-100'
          "
          @click="navigate"
          >{{ tab.label }}</a
        >
      </RouterLink>
    </nav>

    <EmptyState v-if="!datasetId" title="选择数据集查看报告" class="mt-6">
      <template #icon>
        <FileText :size="26" :stroke-width="1.6" />
      </template>
    </EmptyState>
    <p v-if="datasetId && workflowActive" class="mt-4 text-xs text-amber-500">
      自动流程尚未结束，单独生成的报告仅反映当前已保存的数据。
      <Button size="sm"
        :to="{ name: 'problems', query: { dataset: datasetId }, hash: '#workflow-task' }"
        >查看任务</Button>
    </p>

    <Card
      v-if="datasetId"
      v-show="activeTab === 'processing'"
      role="region"
      aria-label="处理报告"
      class="mt-6 p-5"
    >
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="text-sm font-medium text-ink-100">历史处理报告</h2>
        <Button v-if="canGenerate" size="sm" :disabled="creatingProblemReport" @click="generateProblemReport">
          <FileText :size="14" />{{ creatingProblemReport ? '生成中…' : '生成处理报告' }}
        </Button>
      </div>
      <p v-if="problemError" role="alert" class="mt-3 text-xs text-red-600 dark:text-red-400">{{ problemError }}</p>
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
      <p v-else class="mt-3 text-xs text-ink-400">暂无处理报告</p>
      <div v-if="activeProblemReport" class="mt-4 border-t border-ink-800 pt-4">
        <div class="mb-3 flex justify-end">
          <Button size="sm" variant="outline" @click="exportMd(activeProblemReport.content, '处理报告')">
            <FileDown :size="14" />导出 Markdown
          </Button>
          <Button
            v-if="isAdmin"
            size="sm"
            variant="danger"
            :disabled="deletingReport"
            @click="confirmReportDelete('processing', activeProblemReport.id)"
          >删除处理报告</Button>
        </div>
        <ReportMarkdown :content="activeProblemReport.content" />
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
          <Button size="sm"
            :to="{ path: '/problems', query: { dataset: datasetId, problem: reference.problemId } }"
            >问题卡片</Button>
          <Button size="sm"
            :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: reference.commentId } }"
            >评论 #{{ reference.commentId }}</Button>
          <Button size="sm"
            v-if="reference.sourceUrl"
            :href="reference.sourceUrl"
            target="_blank"
            rel="noopener noreferrer"
            >外部原文</Button>
          <span class="text-ink-400">{{ reference.content }}</span>
        </div>
      </div>
    </Card>

    <section
      v-if="datasetId"
      v-show="activeTab === 'weekly'"
      aria-label="AI 周报"
      class="mt-6 grid gap-4 lg:grid-cols-[minmax(0,1fr)_260px]"
    >
      <!-- 生成区 -->
      <div class="min-w-0">
        <div class="flex flex-wrap items-center gap-2">
          <Button v-if="canGenerate" variant="primary" :disabled="!stats || generating" @click="generate">
            <Loader2 v-if="generating" :size="15" class="animate-spin" />
            <Wand2 v-else :size="15" />
            {{ generating ? '生成中…' : '生成 AI 周报' }}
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
          v-if="canGenerate && !settings.apiKey"
          class="mt-3 rounded-lg border border-amber-600/50 bg-amber-100 px-3.5 py-2.5 text-xs text-amber-800 dark:border-amber-800/50 dark:bg-amber-950/25 dark:text-amber-300"
        >
          尚未配置 API key。<Button size="sm" to="/settings">前往模型设置</Button>
        </div>
        <div v-if="weeklyError" role="alert" class="mt-3 text-xs text-red-600 dark:text-red-400">{{ weeklyError }}</div>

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
                canGenerate
                  ? '选择历史报告，或点击「生成 AI 周报」'
                  : '选择一份历史报告查看'
              }}
            </div>
            <div
              v-if="generating && !report"
              class="flex h-40 items-center justify-center gap-2 text-xs text-ink-400"
            >
              <Loader2 :size="14" class="animate-spin text-accent-600 dark:text-accent-400" />
              AI 正在撰写报告…
            </div>
            <ReportMarkdown
              v-if="report || activeHistory"
              :content="activeHistory ? activeHistory.content : report"
            />
            <nav v-if="reportReferences.length" aria-label="报告原文依据" class="mt-4 flex flex-wrap gap-3 border-t border-ink-800 pt-3 text-xs">
              <Button size="sm" v-for="id in reportReferences" :key="id" :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: id } }">查看评论 #{{ id }}</Button>
            </nav>
          </div>
        </Card>
      </div>

      <!-- 历史列表（当前数据集） -->
      <div class="min-w-0">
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
            <button class="w-full rounded text-left focus-visible:outline-2 focus-visible:outline-accent-500" :aria-pressed="activeHistory?.id === h.id" @click="selectedHistoryId = h.id">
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
                v-if="isAdmin"
                aria-label="删除历史报告"
                :disabled="deletingReport"
                class="rounded px-2 py-0.5 text-[11px] text-ink-400 hover:text-red-600 dark:hover:text-red-400"
                @click="confirmReportDelete('weekly', h.id)"
              >
                <Trash2 :size="11" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </section>
    <ConfirmationDialog
      v-if="pendingDelete"
      :title="pendingDelete.tab === 'processing' ? '删除处理报告' : '删除周报'"
      message="此操作会永久删除这份报告。"
      confirm-label="确认删除"
      danger
      :on-confirm="removeReport"
      :on-cancel="() => { pendingDelete = null }"
    />
  </div>
</template>
