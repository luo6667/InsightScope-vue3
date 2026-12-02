<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { toast } from 'vue-sonner'

import { listProblems } from '@/api/api'
import { get, patch, post } from '@/api/client'
import type { ProblemCard } from '@/api/types'
import DatasetPicker from '@/components/DatasetPicker.vue'
import { Button, Card, PageHeader, Select } from '@/components/ui'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets } from '@/composables/useData'

type Label = { id: string; commentId: string; content: string; predictedProblemId: number | null; goldProblemId: number | null; reviewedAt: string | null }
type Quality = { labeled: number; correct: number; wrong: number; positive: number; missed: number; accuracy: number | null; missRate: number | null; examples: Label[]; confusion: Record<string, Record<string, number>>; strata: { assigned: { labeled: number; correct: number; wrong: number; missed: number }; unassigned: { labeled: number; correct: number; wrong: number; missed: number } } }
const categories = [{ id: 'problem', label: '问题' }, { id: 'praise', label: '好评' }, { id: 'unassigned', label: '未归类' }, { id: 'unknown', label: '历史类型不可用' }]
const { datasetId, setDatasetId } = useCurrentDataset()
const { data: datasets } = useDatasets()
const canLabel = computed(() => {
  const permissions = datasets.value?.find(dataset => dataset.id === datasetId.value)?.permissions ?? []
  return permissions.includes('view') && permissions.includes('manage_problems')
})
const cards = ref<ProblemCard[]>([])
const labels = ref<Label[]>([])
const quality = ref<Quality | null>(null)
const total = ref(0)
const page = ref(1)
const pageSize = 10
const loading = ref(false)
let loadRound = 0
const choices = ref<Record<string, string>>({})
const busy = ref(false)
const pages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)))
const nameOf = (id: number | null) => cards.value.find((card) => Number(card.id) === id)?.title ?? (id ? `问题 #${id}` : '暂不归类')

async function reload() {
  if (!datasetId.value) return
  const id = datasetId.value
  const currentPage = page.value
  const round = ++loadRound
  loading.value = true
  try {
    const [cardRows, list, metrics] = await Promise.all([
      listProblems(id),
      get<{ items: Label[]; total: number }>(`/datasets/${id}/classification-labels`, { page: currentPage, limit: pageSize }),
      get<Quality>(`/datasets/${id}/classification-quality`),
    ])
    if (round !== loadRound || id !== datasetId.value || currentPage !== page.value) return
    cards.value = cardRows; labels.value = list.items; total.value = list.total; quality.value = metrics
    choices.value = Object.fromEntries(labels.value.map((row) => [row.id, row.reviewedAt ? String(row.goldProblemId ?? '') : String(row.predictedProblemId ?? '')]))
  } catch (error) {
    if (round === loadRound) toast.error(error instanceof Error ? error.message : '加载核对样本失败')
  } finally {
    if (round === loadRound) loading.value = false
  }
}
watch(datasetId, () => { page.value = 1; void reload() }, { immediate: true })
watch(page, () => { void reload() })

async function sample() {
  if (!canLabel.value || busy.value) return
  busy.value = true
  try {
    const result = await post<{ sampled: number }>(`/datasets/${datasetId.value}/classification-labels/sample`, {})
    toast.success(`新增 ${result.sampled} 条待标注样本`)
    await reload()
  } catch (error) { toast.error(error instanceof Error ? error.message : '抽样失败') }
  finally { busy.value = false }
}
async function save(row: Label) {
  if (!canLabel.value || busy.value) return
  busy.value = true
  try {
    const id = datasetId.value
    let gold = choices.value[row.id] || null
    if (gold === '__praise') {
      const result = await post<{ problem: ProblemCard }>(`/datasets/${id}/problems/praise`, {})
      gold = result.problem.id
    }
    await patch(`/datasets/${id}/classification-labels/${row.id}`, { goldProblemId: gold })
    await reload()
    toast.success('标注已保存')
  } catch (error) { toast.error(error instanceof Error ? error.message : '保存失败') }
  finally { busy.value = false }
}
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-5 px-6 py-8">
    <PageHeader title="归类质量评估" desc="抽取反馈并人工确认正确的问题归属；只用已标注样本计算指标。">
      <template #extra><DatasetPicker :datasets="datasets" :dataset-id="datasetId" :on-change="setDatasetId" :show-count="false" /></template>
    </PageHeader>
    <template v-if="datasetId">
      <div class="flex flex-wrap items-center justify-between gap-3"><p class="text-xs text-ink-400">已归类与未归类各抽最多 75 条；预测结果在抽样时固定。分层样本未加权，不能代表总体比例。</p><Button v-if="canLabel" :disabled="busy" @click="sample">分层抽取最多 150 条样本</Button></div>
      <p v-if="!canLabel" class="text-sm text-ink-400">当前评论集仅可查看质检结果，抽样和标注需要“处理问题”权限。</p>
      <div class="grid gap-3 sm:grid-cols-3">
        <Card class="p-4"><div class="text-xs text-ink-400">已标注</div><div class="mt-2 text-2xl font-semibold text-ink-100">{{ quality?.labeled ?? 0 }}</div></Card>
        <Card class="p-4"><div class="text-xs text-ink-400">样本错误数 / 已标注</div><div class="mt-2 text-2xl font-semibold text-ink-100">{{ quality?.wrong ?? 0 }} / {{ quality?.labeled ?? 0 }}</div></Card>
        <Card class="p-4"><div class="text-xs text-ink-400">漏归类数 / 应归类样本</div><div class="mt-2 text-2xl font-semibold text-ink-100">{{ quality?.missed ?? 0 }} / {{ quality?.positive ?? 0 }}</div></Card>
      </div>
      <p v-if="quality" class="text-xs text-ink-400">已归类层：已标注 {{ quality.strata.assigned.labeled }}，错误 {{ quality.strata.assigned.wrong }}；未归类层：已标注 {{ quality.strata.unassigned.labeled }}，漏归类 {{ quality.strata.unassigned.missed }}。结果仅代表已标注样本。</p>
      <Card v-if="quality" class="overflow-x-auto p-4"><h2 class="mb-2 text-sm font-medium">人工结果与系统预测</h2><table class="w-full text-left text-xs"><thead><tr><th class="p-2">人工标注 / 系统预测</th><th v-for="column in categories" :key="column.id" class="p-2">{{ column.label }}</th></tr></thead><tbody><tr v-for="row in categories" :key="row.id"><th class="p-2">{{ row.label }}</th><td v-for="column in categories" :key="column.id" class="p-2">{{ quality.confusion?.[row.id]?.[column.id] ?? 0 }}</td></tr></tbody></table><p class="mt-2 text-xs text-ink-400">仅统计已标注样本；问题类型之间的差异仍计入样本错误数。</p></Card>
      <Card class="p-5"><h2 class="mb-2 text-sm font-medium text-ink-100">待核对反馈 · {{ total }} 条样本</h2>
        <p class="text-xs text-ink-400">每页 {{ pageSize }} 条评论</p>
        <p v-if="loading" role="status" class="mt-2 text-xs text-ink-400">正在加载核对样本…</p>
        <div v-for="row in labels" :key="row.id" class="border-b border-ink-800 py-4 last:border-0">
          <p class="text-sm text-ink-200">{{ row.content }}</p><div class="mt-2 text-xs text-ink-500">系统预测：{{ nameOf(row.predictedProblemId) }} · {{ row.reviewedAt ? '已标注' : '待标注' }}</div>
          <div class="mt-3 flex flex-wrap items-center gap-2"><Select v-model="choices[row.id]" aria-label="人工标注归属" :disabled="!canLabel || busy || loading" class="max-w-xs"><option value="">暂不归类</option><option v-if="!cards.some((card) => card.kind === 'praise')" value="__praise">好评</option><option v-for="card in cards" :key="card.id" :value="card.id">{{ card.title }}</option></Select><Button v-if="canLabel" size="sm" :disabled="busy || loading" @click="save(row)">确认正确归属</Button></div>
        </div>
        <div class="mt-4 flex flex-wrap items-center gap-3 text-xs text-ink-400">第 {{ page }} / {{ pages }} 页<Button size="sm" :disabled="busy || loading || page <= 1" @click="page--">上一页</Button><Button size="sm" :disabled="busy || loading || page >= pages" @click="page++">下一页</Button></div>
      </Card>
      <Card v-if="quality?.examples.length" class="p-5"><h2 class="text-sm font-medium text-ink-100">误判样例（{{ quality.wrong }}）</h2><div v-for="item in quality.examples" :key="item.commentId" class="mt-3 border-t border-ink-800 pt-3 text-xs text-ink-300">{{ item.content }}<div class="mt-1 text-ink-500">预测：{{ nameOf(item.predictedProblemId) }} → 人工：{{ nameOf(item.goldProblemId) }}</div></div></Card>
    </template>
  </div>
</template>
