import type { DatasetStats } from '@/api/types'

export const REPORT_SYSTEM = `你是舆情分析专家。基于用户提供的评论统计数据，用中文 Markdown 输出一份「舆情周报」，结构：
# 舆情周报
## 一、总体态势（2-3 句话概述）
## 二、情感分析（正面/中性/负面占比 + 解读）
## 三、热点主题（top 主题及原因推测）
## 四、风险与负面问题（重点列负面主题/高发问题）
## 五、改进建议（3-5 条可执行建议）
要求：数据必须来自给定统计，禁止编造数字；语言简洁专业；用 Markdown 标题与列表。`

export function buildStatsText(stats: DatasetStats): string {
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
