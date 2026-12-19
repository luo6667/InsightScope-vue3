import type {
  ProblemCard,
  ProblemComment,
  ProblemEvent,
  ProblemPriority,
  ProblemStatus,
} from '@/api/types'
import type { SessionUser } from '@/lib/auth'

export type ProblemCategory = 'problem' | 'praise'
export type ProblemTab = 'unassigned' | 'linked' | 'history'
export type ReviewFilter = 'all' | 'ai' | 'automation' | 'rule' | 'legacy'

export const problemStatusLabels: Record<ProblemStatus, string> = {
  pending: '待研判', in_progress: '处理中', resolved: '已解决', ignored: '忽略',
}
export const problemPriorityLabels: Record<ProblemPriority, string> = { low: '低', medium: '中', high: '高' }

export interface ProblemDetailData {
  problem: ProblemCard
  comments: ProblemComment[]
  events: ProblemEvent[]
  page: number
}

export interface ProblemUpdatePayload {
  title: string
  status: ProblemStatus
  priority: ProblemPriority
  note: string
  assigneeId?: string | null
  dueAt: string
  effectiveAt: string
}

export function memberName(members: SessionUser[], id: number | null): string {
  return members.find((user) => Number(user.id) === id)?.displayName ?? (id ? '历史成员' : '未分配')
}
