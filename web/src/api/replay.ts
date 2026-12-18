import { get, post } from './client'

export type ReplayComment = {
  id: string
  content: string
  author: string
  platform: string
  timestamp: string
  analyzed: boolean
  sentiment: string
}
export type ReplayAlert = {
  id: string
  type: string
  severity: string
  message: string
  triggeredAt: string
}
export type ReplaySnapshot = {
  generation: string
  revision: number
  status: 'idle' | 'playing' | 'paused' | 'completed'
  speed: number
  total: number
  inflow: number
  windowCount: number
  windowAnalyzed: number
  windowNegRate: number | null
  alertCount: number
  alerts: ReplayAlert[]
  liveComments: ReplayComment[]
}
export const emptyReplay = (): ReplaySnapshot => ({
  generation: '',
  revision: 0,
  status: 'idle',
  speed: 5,
  total: 0,
  inflow: 0,
  windowCount: 0,
  windowAnalyzed: 0,
  windowNegRate: null,
  alertCount: 0,
  alerts: [],
  liveComments: [],
})
export const getReplay = (dataset: string) => get<ReplaySnapshot>(`/datasets/${dataset}/simulate`)
export const controlReplay = (dataset: string, action: string, body: Record<string, unknown>) =>
  post<ReplaySnapshot>(`/datasets/${dataset}/simulate/${action}`, body)
