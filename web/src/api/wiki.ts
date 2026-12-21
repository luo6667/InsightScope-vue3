import { del, get, http, post } from '@/api/client'
import type { AiConfig } from '@/stores/settings'

export type WikiStatus = 'draft' | 'published' | 'archived'

export interface WikiFields {
  title: string
  symptoms: string
  impact: string
  root_cause: string
  workaround: string
  resolution: string
  standard_reply: string
  tags: string[]
  module: string
  introduced_version: string
  fixed_version: string
}

export interface WikiPage extends WikiFields {
  id: string
  problem_card_id: string
  dataset_id: string
  slug: string
  status: WikiStatus
  content_md: string
  generation_status: '' | 'generating' | 'failed' | 'ready'
  generation_error: string
  feedback_count: number
  negative_rate_peak: number | null
  first_seen_at: string | null
  resolved_at: string | null
  published_at: string | null
  recurrence_count: number
  updated_at: string
}

export interface WikiLink {
  id: string
  to_page_id: string
  slug: string
  title: string
  link_type: 'same_version' | 'same_module' | 'recurrence_of' | 'manual'
}

interface WikiTimelineEvent {
  id: string
  event_type: string
  note: string
  created_at: string
}

export interface WikiDetail {
  page: WikiPage
  reviewProgress?: { total: number; reviewed: number; distinct: number }
  links: WikiLink[]
  timeline: WikiTimelineEvent[]
  canManage: boolean
}

interface WikiSemanticMatch {
  id: string
  title: string
  slug: string
  symptoms: string
  score: number
}

interface WikiSemanticResult {
  matches: WikiSemanticMatch[]
  limited: boolean
}

type WikiEmbeddingConfig = Pick<AiConfig, 'baseUrl' | 'apiKey' | 'model'>

interface WikiList {
  pages: WikiPage[]
  total: number
  page: number
  pageSize: number
  draftCount: number
}

export const wikiStatusLabels: Record<WikiStatus, string> = {
  draft: '待审核',
  published: '已发布',
  archived: '已归档',
}

export const wikiLinkLabels: Record<WikiLink['link_type'], string> = {
  same_version: '同修复版本',
  same_module: '同模块',
  recurrence_of: '复发关联',
  manual: '手动关联',
}

export const wikiRecurrenceThreshold = 10

export function isWikiGenerating(page: WikiPage | null | undefined) {
  return page?.generation_status === 'generating'
}

export function wikiGenerationInterval(page: WikiPage | null | undefined) {
  return isWikiGenerating(page) ? 2000 : false
}

export function wikiSource(page: WikiPage) {
  return { name: 'problems', query: { dataset: page.dataset_id, problem: page.problem_card_id } }
}

export const listWiki = (filters: Record<string, unknown>) => get<WikiList>('/wiki/pages', filters)
export const getWikiEmbeddingProvider = () =>
  get<{ localModel: string }>('/wiki/embedding-provider')
export const searchWikiSemantically = (
  query: string,
  tag: string,
  module: string,
  config?: WikiEmbeddingConfig,
  dataset?: string,
) => post<WikiSemanticResult>(dataset ? `/wiki/search?dataset=${encodeURIComponent(dataset)}` : '/wiki/search', {
  query, tag, module, config,
})
export const matchWikiRecurrence = (id: string, config?: WikiEmbeddingConfig) =>
  post<WikiSemanticResult>('/wiki/pages/' + encodeURIComponent(id) + '/match-recurrence', {
    config,
  })
export const getWikiBySlug = (slug: string) =>
  get<WikiDetail>('/wiki/pages/' + encodeURIComponent(slug))
export const getWikiById = (id: string) =>
  get<WikiDetail>('/wiki/pages/id/' + encodeURIComponent(id))
export const getWikiForCard = (id: string) =>
  get<{ page: WikiPage | null }>('/wiki/pages/by-card/' + encodeURIComponent(id))
export const generateWiki = (id: string, config: AiConfig) =>
  post<{ id: string; status: WikiStatus | 'generating'; slug: string }>('/wiki/generate', {
    problem_card_id: id,
    config,
  })
export const saveWiki = async (id: string, fields: WikiFields) =>
  (await http.put<{ page: WikiPage }>('/wiki/pages/' + encodeURIComponent(id), fields)).data
export const previewWiki = async (id: string, fields: WikiFields, signal: AbortSignal) =>
  (
    await http.post<{ content_md: string }>(
      '/wiki/pages/' + encodeURIComponent(id) + '/preview',
      fields,
      { signal },
    )
  ).data
export const publishWiki = (id: string) =>
  post<{ page: WikiPage }>('/wiki/pages/' + encodeURIComponent(id) + '/publish')
export const archiveWiki = (id: string) =>
  post<{ page: WikiPage }>('/wiki/pages/' + encodeURIComponent(id) + '/archive')
export const deleteWiki = (id: string) => del<void>('/wiki/pages/' + encodeURIComponent(id))
export const suggestWikiLinks = (id: string) =>
  get<{ links: WikiLink[]; pages: { id: string; title: string }[] }>('/wiki/pages/' + encodeURIComponent(id) + '/suggest-links')
export const addWikiLink = (id: string, link: Pick<WikiLink, 'to_page_id' | 'link_type'>) =>
  post('/wiki/pages/' + encodeURIComponent(id) + '/links', link)
export const removeWikiLink = (id: string) => del('/wiki/links/' + encodeURIComponent(id))
