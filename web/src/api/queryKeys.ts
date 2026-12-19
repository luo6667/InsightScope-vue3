/**
 * 📘 api/queryKeys.ts —— vue-query 的 queryKey 单一来源
 *
 * 之前各视图手写 `['stats', datasetId.value]` 之类的字面量（13 处 invalidate + useData 里的定义），
 * 拼错不会报错、只会静默失效。这里集中定义：
 * - `xxxAll(id)` 是**前缀键**，用于 invalidateQueries（vue-query 按前缀匹配，能一次失效该数据集的所有分页/筛选组合）；
 * - `stats/comments` 是**具体键**，用于 useQuery（带 params 的 JSON）。
 * 键结构与 React 版逐一对应，缓存语义不变。
 */
const wikiListPrefix = ['wiki-list'] as const

export const queryKeys = {
  /** 数据集列表 */
  datasets: () => ['datasets'] as const,
  importBatches: (datasetId: string) => ['import-batches', datasetId] as const,

  /** 某数据集统计的缓存键前缀（失效用） */
  statsAll: (datasetId: string) => ['stats', datasetId] as const,
  /** 某数据集统计的具体缓存键（查询用；params 参与 key） */
  stats: (datasetId: string, params?: Record<string, unknown>) =>
    ['stats', datasetId, JSON.stringify(params ?? {})] as const,

  /** 某数据集评论列表的缓存键前缀（失效用） */
  commentsAll: (datasetId: string) => ['comments', datasetId] as const,
  /** 某数据集评论列表的具体缓存键（查询用；params 参与 key） */
  comments: (datasetId: string, params?: Record<string, unknown>) =>
    ['comments', datasetId, JSON.stringify(params ?? {})] as const,
  /**
   * 无限滚动评论列表的缓存键（与 comments 同前缀，所以 commentsAll 的失效能一并覆盖它）。
   * 只把**筛选条件**放进 key，不含 page：页码是 infiniteQuery 的 pageParam，
   * 全部页共享同一个 key，才能让「切换筛选 → 重新从第一页累积」自然发生。
   */
  commentsInfinite: (datasetId: string, filters?: Record<string, unknown>) =>
    ['comments', datasetId, 'infinite', JSON.stringify(filters ?? {})] as const,

  /** 最新分析任务 */
  job: (datasetId: string) => ['job', datasetId] as const,
  /** 告警规则列表 */
  rules: (datasetId: string) => ['rules', datasetId] as const,
  /** 告警记录列表 */
  alerts: (datasetId: string) => ['alerts', datasetId] as const,

  wikiListAll: () => wikiListPrefix,
  wikiList: (filters: Record<string, unknown>) => [...wikiListPrefix, filters] as const,
  wikiDetail: (slug: string) => ['wiki-detail', slug] as const,
  wikiReview: (id: string) => ['wiki-review', id] as const,
  wikiCard: (id: string) => ['wiki-card', id] as const,
  wikiSuggestions: (id: string) => ['wiki-suggestions', id] as const,
  wikiEmbeddingProvider: () => ['wiki-embedding-provider'] as const,
}
