import type { SentimentDimensionCounts, SentimentDimensions } from '../lib/sentimentDimensions'
import type { Sentiment } from '../lib/validation'
import { RULE_TYPES } from '../lib/validation'

/** 情感枚举：以 lib/validation.ts 的 SENTIMENTS 为单一来源,避免三处重复字面量 */
export type { Sentiment }

export interface DatasetInfo {
  id: string
  permissions: DatasetPermission[]
  name: string
  platform: string
  type: 'builtin' | 'imported' | 'feed' | 'github' | 'synthetic'
  scenarioId: string
  feedUrl: string
  feedIntervalMin: number
  feedRunning: boolean
  feedLastAt: string | null
  feedLastCount: number
  feedLastError: string
  commentCount: number
  analyzedCount: number
  createdAt: string
}

export type DatasetPermission = 'view' | 'edit_comments' | 'manage_problems' | 'append_import' | 'run_analysis' | 'manage_alerts' | 'generate_reports'

export interface CommentRow {
  id: string
  content: string
  author: string
  platform: string
  sourceUrl?: string
  timestamp: string
  sentiment: Sentiment
  sentimentScore: number
  sentimentDimensions?: SentimentDimensions | null
  topics: string[]
  keywords: string[]
  analyzed: boolean
}

export interface DatasetStats {
  total: number
  analyzed: number
  sentiment: Record<Sentiment, number>
  sentimentDimensions?: SentimentDimensionCounts
  sentimentDimensionComments?: number
  topics: { name: string; count: number }[]
  keywords: { word: string; count: number }[]
  trend: { date: string; pos: number; neu: number; neg: number; total: number }[]
}

export interface ScenarioInfo {
  id: string
  name: string
  description: string
  count: number
  days: number
}

/**
 * 导入评论的载荷：前端解析 CSV / 粘贴文本后提交的字段，
 * 与 Go 后端评论导入校验保持一致。
 */
export interface ImportComment {
  content: string
  author?: string
  platform?: string
  sentiment?: Sentiment
  analyzed?: boolean
  sourceId?: string
  sourceUrl?: string
  timestamp?: string
}

export interface ImportBatch {
  id: string
  datasetId: string
  fileName: string
  totalCount: number
  addedCount: number
  skippedCount: number
  failedCount: number
  errors: string[]
  createdAt: string
}

export type ProblemStatus = 'pending' | 'in_progress' | 'resolved' | 'ignored'
export type ProblemPriority = 'low' | 'medium' | 'high'
export interface ProblemPeriodCounts {
  total: number
  problemCount: number
  unassignedCount: number
  share: number | null
}
export interface ProblemComparison {
  problem: { id: string; title: string; effectiveAt: string | null }
  a: ProblemPeriodCounts
  b: ProblemPeriodCounts
}
export interface ProblemCard {
  id: string
  kind: 'problem' | 'praise'
  mergedInto?: string | null
  datasetId: string
  title: string
  status: ProblemStatus
  priority: ProblemPriority
  note: string
  commentCount: number
  recentCount: number
  createdAt: string
  updatedAt: string
  assigneeId: number | null
  dueAt: string | null
  overdue: boolean
  resolvedAt: string | null
  effectiveAt: string | null
  recurrenceAt: string | null
  recurrenceCommentId: number | null
}
export interface ProblemComment {
  id: string
  content: string
  author: string
  platform?: string
  sourceUrl?: string
  assignmentSource?: 'legacy' | 'manual' | 'rule' | 'ai' | 'automation' | 'semantic_cluster'
  assignmentEvidence?: string
  sentiment: Sentiment
  timestamp: string
}
export interface ProblemEvent {
  id: number
  kind: string
  detail: string
  createdAt: string
  actorId: number | null
}
export interface ProblemReport {
  id: string
  datasetId: string
  content: string
  metrics: Record<string, number>
  references: { problemId: string; commentId: string; content: string; sourceUrl: string }[]
  createdAt: string
}
export interface AlertContext {
  alertId: string
  datasetId: string
  message: string
  sampled: boolean
  comments: {
    id: string
    content: string
    timestamp: string
    sentiment: Sentiment
    problemId: string
  }[]
}

export interface AnalysisJob {
  id: string
  datasetId: string
  status: 'pending' | 'running' | 'paused' | 'done' | 'failed'
  total: number
  processed: number
  failed: number
  concurrency: number
  createdAt: string
}

export interface AlertRule {
  id: string
  datasetId: string
  type: (typeof RULE_TYPES)[number]
  threshold: number
  keyword: string
  /** 评论量规则的时间窗口（分钟）：语义为「最近 N 分钟新增条数 ≥ threshold」 */
  windowMin: number
  enabled: boolean
}

export interface Alert {
  id: string
  datasetId: string
  type: (typeof RULE_TYPES)[number]
  severity: 'critical' | 'warning' | 'info'
  message: string
  value: number
  triggeredAt: string
  acknowledged: boolean
}

export interface DatasetReport {
  id: string
  datasetId: string
  datasetName: string
  content: string
  metrics: DatasetStats | null
  createdAt: string
}
