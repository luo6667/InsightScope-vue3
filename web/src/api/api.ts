/**
 * 📘 api/api.ts —— 业务 API 函数（对后端每个 REST 接口，一接口一函数）
 *
 * 页面 / hooks 不直接碰 axios，只 import 这里具名导出的函数（如 listDatasets()）。
 * 好处：后端接口地址或参数变了只改这一处；返回类型从 api/types.ts 对齐。
 * 按业务分块：数据集 / 定时抓取 / 评论与统计 / 报告 / 场景 / 分析任务 / 模拟器 / 告警。
 */
import { downloadUrl } from '../lib/download'
import { del, get, http, patch, post } from './client'
import type {
  Alert,
  AlertContext,
  AlertRule,
  AnalysisJob,
  CommentRow,
  DatasetInfo,
  DatasetReport,
  DatasetStats,
  ImportBatch,
  ImportComment,
  ProblemCard,
  ProblemComment,
  ProblemComparison,
  ProblemEvent,
  ProblemPriority,
  ProblemReport,
  ProblemStatus,
  ScenarioInfo,
  Sentiment,
} from './types'

// 数据集
export const listDatasets = () =>
  get<{ datasets: DatasetInfo[] }>('/datasets').then((r) => r.datasets)
export const createScenarioDataset = (scenarioId: string, name?: string) =>
  post<{ id: string; count: number }>('/datasets', { scenarioId, name })
export const importComments = (comments: ImportComment[], name?: string, platform?: string) =>
  post<{ id: string; count: number }>('/datasets', { comments, name, platform })
export const createImportProject = (name: string, fileName: string, comments: ImportComment[]) =>
  post<{ datasetId: string; batch: ImportBatch }>(
    '/datasets/import-batches',
    {
      name,
      fileName,
      comments,
    },
  )
export const appendImportBatch = (datasetId: string, fileName: string, comments: ImportComment[]) =>
  post<{ datasetId: string; batch: ImportBatch }>(
    `/datasets/${datasetId}/import-batches`,
    { fileName, comments },
  )
export const listImportBatches = (datasetId: string) =>
  get<{ batches: ImportBatch[] }>(`/datasets/${datasetId}/import-batches`).then((r) => r.batches)
export const deleteDataset = (id: string) => del<{ ok: boolean }>(`/datasets/${id}`)

// URL 定时抓取
export const createFeedDataset = (name: string, feedUrl: string, feedIntervalMin: number) =>
  post<{ id: string; count: number }>('/datasets', { name, feedUrl, feedIntervalMin })
export const startFeedPull = (id: string) => post<{ ok: boolean }>(`/datasets/${id}/feed/start`)
export const stopFeedPull = (id: string) => post<{ ok: boolean }>(`/datasets/${id}/feed/stop`)
/** skipped=true 表示该数据集已有抓取在跑，后端未重复执行（此时 count 恒为 0） */
export const pullFeedNow = (id: string) =>
  post<{ ok: boolean; count: number; skipped?: boolean }>(`/datasets/${id}/feed/pull`)

// 评论与统计
/** 评论分页响应的载荷（供 useComments / useInfiniteComments 复用同一个类型） */
export interface CommentsPage {
  total: number
  page: number
  limit: number
  comments: CommentRow[]
}
export const listComments = (datasetId: string, params?: Record<string, unknown>) =>
  get<CommentsPage>(`/datasets/${datasetId}/comments`, params)
export const getComment = (datasetId: string, commentId: string) =>
  get<{ comment: CommentRow }>(`/datasets/${datasetId}/comments/${commentId}`).then(
    (r) => r.comment,
  )
export const listProblems = (datasetId: string) =>
  get<{ problems: ProblemCard[] }>(`/datasets/${datasetId}/problems`).then((r) => r.problems)
export const getProblemComparison = (datasetId: string, problemId: string, params: Record<string, string>) =>
  get<ProblemComparison>(`/datasets/${datasetId}/problems/${problemId}/comparison`, params)
export const createProblem = (datasetId: string, title: string) =>
  post<{ problem: ProblemCard }>(`/datasets/${datasetId}/problems`, { title }).then(
    (r) => r.problem,
  )
export const getProblem = (datasetId: string, id: string, page = 1) =>
  get<{ problem: ProblemCard; comments: ProblemComment[]; events: ProblemEvent[]; page: number }>(
    `/datasets/${datasetId}/problems/${id}`,
    { page },
  )
export const updateProblem = (
  datasetId: string,
  id: string,
  body: {
    title: string
    status: ProblemStatus
    priority: ProblemPriority
    note: string
    assigneeId?: string | null
    dueAt?: string | null
    effectiveAt?: string
  },
) =>
  patch<{ problem: ProblemCard }>(`/datasets/${datasetId}/problems/${id}`, body).then(
    (r) => r.problem,
  )
export const assignProblemComment = (datasetId: string, id: string, commentId: string) =>
  post<{ ok: boolean }>(`/datasets/${datasetId}/problems/${id}/comments`, { commentId })
export const unassignProblemComment = (datasetId: string, id: string, commentId: string) =>
  del<{ ok: boolean }>(`/datasets/${datasetId}/problems/${id}/comments/${commentId}`)
export const listUnassignedComments = (datasetId: string, page = 1) =>
  get<{ comments: ProblemComment[]; total: number; page: number }>(
    `/datasets/${datasetId}/problems/unassigned`,
    { page },
  )
export const listProblemReports = (datasetId: string) =>
  get<{ reports: ProblemReport[] }>(`/datasets/${datasetId}/problem-reports`).then((r) => r.reports)
export const createProblemReport = (datasetId: string) =>
  post<{ report: ProblemReport }>(`/datasets/${datasetId}/problem-reports`, {}).then(
    (r) => r.report,
  )
export const getStats = (datasetId: string, params?: Record<string, unknown>) =>
  get<DatasetStats>(`/datasets/${datasetId}/stats`, params)
export const listDatasetReports = (datasetId: string) =>
  get<{ reports: DatasetReport[] }>(`/datasets/${datasetId}/reports`).then((r) => r.reports)
export const saveDatasetReport = (
  datasetId: string,
  body: {
    sourceKey: string
    datasetName: string
    content: string
    metrics?: DatasetStats | null
    createdAt?: string
  },
) => post<{ report: DatasetReport }>(`/datasets/${datasetId}/reports`, body).then((r) => r.report)
export const deleteDatasetReport = (datasetId: string, reportId: string) =>
  del<{ ok: boolean }>(`/datasets/${datasetId}/reports/${reportId}`)

// 手动修正评论
export const updateComment = (
  datasetId: string,
  cid: string,
  body: { sentiment?: Sentiment; topics?: string[]; sentimentScore?: number },
) => patch<{ ok: boolean }>(`/datasets/${datasetId}/comments/${cid}`, body)

/**
 * 导出评论（浏览器原生下载）。
 * baseURL 取 lib/env.ts 的 API_BASE，与 axios 请求保持一致；
 * 注意 `<a download>` 不会带 Authorization 头 —— 后端启用 ACCESS_TOKEN 时这里会被 401 拒绝
 * （属已知待办「导出鉴权」，未包含在本次内部重构范围内）。
 */
export async function exportComments(datasetId: string, format: 'csv' | 'json'): Promise<void> {
  const response = await http.get<Blob>(`/datasets/${datasetId}/export`, {
    params: { format },
    responseType: 'blob',
  })
  const url = URL.createObjectURL(response.data)
  try {
    downloadUrl(url, `comments-${datasetId}.${format}`)
  } finally {
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
}

// 场景
export const listScenarios = () =>
  get<{ scenarios: ScenarioInfo[] }>('/scenarios').then((r) => r.scenarios)

// 分析任务
export const startAnalysis = (
  datasetId: string,
  cfg: {
    apiKey: string
    baseUrl: string
    model: string
    temperature: number
    concurrency?: number
  },
) => post<{ job: AnalysisJob }>(`/datasets/${datasetId}/analysis`, cfg).then((r) => r.job)
export const getJob = (datasetId: string) =>
  get<{ job: AnalysisJob | null }>(`/datasets/${datasetId}/analysis`).then((r) => r.job)
export const pauseAnalysis = (datasetId: string) => post(`/datasets/${datasetId}/analysis/pause`)
export const resumeAnalysis = (datasetId: string) => post(`/datasets/${datasetId}/analysis/resume`)
export const cancelAnalysis = (datasetId: string) => post(`/datasets/${datasetId}/analysis/cancel`)
export const resetAnalysis = (datasetId: string) =>
  post<{ ok: boolean; reset: number }>(`/datasets/${datasetId}/analysis/reset`)

// 实时模拟器
export const startSimulate = (datasetId: string, speed?: number) =>
  post<{ ok: boolean; total: number; speed: number }>(`/datasets/${datasetId}/simulate/start`, {
    speed,
  })
export const stopSimulate = (datasetId: string) =>
  post<{ ok: boolean }>(`/datasets/${datasetId}/simulate/stop`)
export const setSimSpeed = (datasetId: string, speed: number) =>
  post<{ ok: boolean; speed: number }>(`/datasets/${datasetId}/simulate/speed`, { speed })

// 告警
export const listRules = (datasetId?: string) =>
  get<{ rules: AlertRule[] }>('/alerts/rules', { datasetId }).then((r) => r.rules)
export const createRule = (body: {
  datasetId: string
  type: string
  threshold: number
  keyword?: string
  /** 评论量规则的时间窗口（分钟）：最近 N 分钟新增条数 ≥ threshold */
  windowMin?: number
}) => post<{ id: string }>('/alerts/rules', body)
export const updateRule = (id: string, body: Partial<AlertRule>) =>
  patch<{ ok: boolean }>(`/alerts/rules/${id}`, body)
export const deleteRule = (id: string) => del<{ ok: boolean }>(`/alerts/rules/${id}`)
export const listAlerts = (datasetId?: string) =>
  get<{ alerts: Alert[] }>('/alerts', { datasetId }).then((r) => r.alerts)
export const getAlertContext = (id: string) => get<AlertContext>(`/alerts/${id}/context`)
export const ackAlert = (id: string) => patch<{ ok: boolean }>(`/alerts/${id}/ack`)
