<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { toast } from 'vue-sonner'

import { listProblems } from '@/api/api'
import { get, patch, post } from '@/api/client'
import DatasetPicker from '@/components/DatasetPicker.vue'
import { Button, Card, Input, PageHeader, Select } from '@/components/ui'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets } from '@/composables/useData'
import { formatTime } from '@/lib/format'

type Run = {
  id: string
  source: 'assist' | 'automation'
  model: string
  temperature: number
  status: string
  createdAt: string
}
type Prediction = {
  id: string
  commentId: string
  content: string
  kind: string
  problemId: number | null
  newTitle: string
  predictionTitle: string
  reason: string
  goldKind: string
  goldProblemId: number | null
  goldTitle: string
  correct: boolean | null
  reviewedAt: string | null
}
type Detail = {
  run: Run
  accuracy: number | null
  metrics: {
    total: number
    valid: number
    failed: number
    pending: number
    sampled: number
    reviewed: number
    correct: number
  }
  items: Prediction[]
  previous: Record<string, { kind: string; title: string }>
  page: number
  limit: number
}
const { datasetId, setDatasetId } = useCurrentDataset()
const { data: datasets } = useDatasets()
const canLabel = computed(() => {
  const permissions = datasets.value?.find((row) => row.id === datasetId.value)?.permissions ?? []
  return permissions.includes('view') && permissions.includes('manage_problems')
})
const runId = ref('')
const page = ref(1)
const busy = ref(false)
const choices = ref<Record<string, string>>({})
const titles = ref<Record<string, string>>({})
const states: Record<string, string> = {
  running: '进行中',
  completed: '已结束',
  partial: '部分完成',
  failed: '任务失败',
  stopped: '已停止',
}
const {
  data: listing,
  error: listError,
  isFetching: listingLoading,
  refetch: refreshRuns,
} = useQuery({
  queryKey: computed(() => ['evaluation-runs', datasetId.value]),
  queryFn: () => get<{ runs: Run[] }>(`/datasets/${datasetId.value}/classification-runs`),
  enabled: computed(() => !!datasetId.value),
  staleTime: 0,
  gcTime: 0,
  refetchOnWindowFocus: true,
  refetchInterval: (query) =>
    query.state.data?.runs.some((row) => row.status === 'running') ? 5000 : false,
})
const runs = computed(() => listing.value?.runs ?? [])
watch(
  datasetId,
  () => {
    runId.value = ''
    page.value = 1
  },
  { flush: 'sync' },
)
watch(runs, (rows) => {
  if (!rows.some((row) => row.id === runId.value)) runId.value = rows[0]?.id ?? ''
})
watch(runId, () => {
  page.value = 1
})
const path = computed(() => `/datasets/${datasetId.value}/classification-runs/${runId.value}`)
const {
  data: detail,
  error,
  isFetching,
  refetch: refreshDetail,
} = useQuery({
  queryKey: computed(() => ['evaluation-detail', datasetId.value, runId.value, page.value]),
  queryFn: () => get<Detail>(path.value, { page: page.value }),
  enabled: computed(() => !!datasetId.value && !!runId.value),
  staleTime: 0,
  gcTime: 0,
  refetchOnWindowFocus: true,
  refetchInterval: (query) => (query.state.data?.run.status === 'running' ? 5000 : false),
})
const { data: cards } = useQuery({
  queryKey: computed(() => ['evaluation-types', datasetId.value]),
  queryFn: () => listProblems(datasetId.value),
  enabled: computed(() => !!datasetId.value),
  staleTime: 0,
})
const problemTypes = computed(
  () => cards.value?.filter((row) => row.kind === 'problem' && !row.mergedInto) ?? [],
)
watch(
  [datasetId, runId, page],
  () => {
    choices.value = {}
    titles.value = {}
  },
  { flush: 'sync' },
)
watch(detail, (value, previous) => {
  for (const item of value?.items ?? []) {
    const old = previous?.items.find((row) => row.id === item.id)
    if (item.id in choices.value && old?.reviewedAt === item.reviewedAt) continue
    choices.value[item.id] = !item.reviewedAt
      ? '__prediction'
      : item.goldKind === 'problem'
        ? item.goldProblemId
          ? String(item.goldProblemId)
          : '__new'
        : item.goldKind
    titles.value[item.id] = item.goldTitle || item.newTitle
  }
})
const pages = computed(() => Math.max(1, Math.ceil((detail.value?.metrics.sampled ?? 0) / 10)))
async function sample() {
  if (!canLabel.value || busy.value || !runId.value) return
  const current = path.value
  busy.value = true
  try {
    await post(`${current}/sample`, {})
    if (current !== path.value) return
    page.value = 1
    await refreshDetail()
    toast.success('本轮核对样本已抽取，最多 150 条')
  } catch (cause) {
    toast.error(cause instanceof Error ? cause.message : '抽样失败')
  } finally {
    busy.value = false
  }
}
async function save(item: Prediction) {
  if (!canLabel.value || busy.value || isFetching.value) return
  const choice = choices.value[item.id],
    current = path.value
  let body: Record<string, unknown>
  if (choice === '__prediction') body = { acceptPrediction: true }
  else if (choice === 'praise' || choice === 'uncertain') body = { kind: choice }
  else if (choice === '__new') {
    const title = titles.value[item.id]?.trim()
    if (!title) {
      toast.error('请填写人工判定的类型名称')
      return
    }
    body = { kind: 'problem', newTitle: title }
  } else body = { kind: 'problem', problemId: choice }
  busy.value = true
  try {
    await patch(`${current}/predictions/${item.id}`, body)
    if (current === path.value) await refreshDetail()
    toast.success('人工核对已保存，仅更新评估，不修改评论归属')
  } catch (cause) {
    toast.error(cause instanceof Error ? cause.message : '保存失败')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-5 px-6 py-8">
    <PageHeader
      title="归类质量评估"
      desc="核对 AI 原始判断，计算本轮已核对样本准确率；不代表全部评论的总体准确率。"
    >
      <template #extra
        ><DatasetPicker
          :datasets="datasets"
          :dataset-id="datasetId"
          :on-change="setDatasetId"
          :show-count="false"
      /></template>
    </PageHeader>
    <template v-if="datasetId">
      <Card class="p-5">
        <div class="flex flex-wrap items-end gap-3">
          <label class="min-w-0 flex-1 text-sm"
            >AI 评估轮次<Select
              v-model="runId"
              aria-label="AI 评估轮次"
              class="mt-2"
              :disabled="busy || listingLoading"
              ><option v-if="!runs.length" value="">暂无可评估轮次</option>
              <option v-for="run in runs" :key="run.id" :value="run.id">
                #{{ run.id }} · {{ run.source === 'automation' ? '一键自动分析' : 'AI 整理' }} ·
                {{ run.model }} · {{ formatTime(run.createdAt) }} ·
                {{ states[run.status] ?? run.status }}
              </option></Select
            ></label
          >
          <Button :disabled="busy || listingLoading" @click="refreshRuns()">刷新轮次</Button>
        </div>
        <p v-if="listError" role="alert" class="mt-3 text-sm text-red-500">
          {{ listError.message }}
        </p>
        <p v-else-if="!listingLoading && !runs.length" class="mt-3 text-sm text-ink-400">
          暂无可评估的 AI 分类记录。请先运行一键自动分析或 AI
          整理；旧人工标注已清除，不倒算历史准确率。
        </p>
        <p v-if="!canLabel" class="mt-3 text-sm text-ink-400">
          当前评论集仅可查看质检结果，抽样和标注需要“处理问题”权限。
        </p>
      </Card>
      <p v-if="error" role="alert" class="text-sm text-red-500">
        {{ error.message }}<Button class="ml-2" size="sm" @click="refreshDetail()">重试加载</Button>
      </p>
      <p v-else-if="isFetching && !detail" role="status" class="text-sm text-ink-400">正在加载本轮评估…</p>
      <template v-else-if="detail">
        <div class="grid gap-3 sm:grid-cols-3">
          <Card class="p-4"
            ><div class="text-sm text-ink-400">本轮已核对样本准确率</div>
            <div class="mt-2 text-2xl font-semibold">
              {{
                detail.accuracy === null
                  ? '暂无评估'
                  : detail.accuracy.toLocaleString('zh-CN', {
                      style: 'percent',
                      maximumFractionDigits: 2,
                    })
              }}
            </div>
            <p class="mt-2 text-xs text-ink-400">仅代表已人工核对的有效 AI 判断</p></Card
          >
          <Card class="p-4"
            ><div class="text-sm text-ink-400">正确数 / 已核对数</div>
            <div class="mt-2 text-2xl font-semibold">
              {{ detail.metrics.correct }} / {{ detail.metrics.reviewed }}
            </div>
            <p class="mt-2 text-xs text-ink-400">
              错误 {{ detail.metrics.reviewed - detail.metrics.correct }} 条
            </p></Card
          >
          <Card class="p-4"
            ><div class="text-sm text-ink-400">待核对样本</div>
            <div class="mt-2 text-2xl font-semibold">
              {{ detail.metrics.sampled - detail.metrics.reviewed }} 条
            </div>
            <p class="mt-2 text-xs text-ink-400">
              本轮抽样 {{ detail.metrics.sampled }} 条，每页 10 条
            </p></Card
          >
        </div>
        <Card class="space-y-3 p-5 text-sm">
          <p>
            本轮共 {{ detail.metrics.total }} 条 · 有效判断 {{ detail.metrics.valid }} 条 ·
            请求失败或响应无效 {{ detail.metrics.failed }} 条 · 未产生判断
            {{ detail.metrics.pending }} 条
          </p>
          <p class="text-xs text-ink-400">
            只有有效预测才参与抽样与核对；失败项不算分类错误。原始预测固定，具体类型一致才算正确；人工和
            AI 都判断暂不归类也算正确。
          </p>
          <p class="text-xs text-ink-400">
            每轮独立确认，旧轮人工答案仅作参考。核对时按合并后的类型判断，已确认评分不会因后续类型维护自动变化。
          </p>
          <p v-if="detail.run.status === 'running'" class="text-amber-600 dark:text-amber-300">
            本轮仍在进行，请结束后抽样。
          </p>
          <Button
            v-if="canLabel"
            :disabled="busy || detail.run.status === 'running' || detail.metrics.valid === 0"
            @click="sample"
            >抽取本轮最多 150 条核对样本</Button
          >
          <p class="text-xs text-ink-400">
            不足 150 条时全部列入，超过时随机抽取；再次抽样保留已核对样本，补齐未核对部分。
          </p>
        </Card>
        <Card class="p-5">
          <h2 class="text-sm font-medium">待核对反馈 · {{ detail.metrics.sampled }} 条样本</h2>
          <p v-if="!detail.items.length" class="mt-3 text-sm text-ink-400">
            暂无核对样本，请先抽取本轮样本。
          </p>
          <article
            v-for="item in detail.items"
            :key="item.id"
            class="border-b border-ink-800 py-4 last:border-0"
          >
            <p class="whitespace-pre-wrap break-words text-sm">{{ item.content }}</p>
            <p class="mt-2 text-xs text-ink-400">
              AI 原判断：{{ item.predictionTitle
              }}<template v-if="item.reason"> · {{ item.reason }}</template>
            </p>
            <p v-if="item.reviewedAt" class="mt-2 text-xs text-ink-400">
              人工答案：{{ item.goldTitle }} · {{ item.correct ? '判断正确' : '判断错误' }} ·
              {{ formatTime(item.reviewedAt) }}
            </p>
            <p v-if="detail.previous[item.commentId]" class="mt-2 text-xs text-ink-400">
              上轮人工答案（仅供参考）：{{ detail.previous[item.commentId].title }}
            </p>
            <div class="mt-3 flex flex-wrap items-center gap-2">
              <Select
                v-model="choices[item.id]"
                aria-label="人工标注归属"
                :disabled="!canLabel || busy"
                class="max-w-sm"
              >
                <option value="__prediction">保持 AI 原判断：{{ item.predictionTitle }}</option>
                <option value="uncertain">暂不归类</option>
                <option value="praise">好评</option>
                <option
                  v-if="
                    item.goldProblemId &&
                    !problemTypes.some((card) => Number(card.id) === item.goldProblemId)
                  "
                  :value="String(item.goldProblemId)"
                >
                  历史人工答案：{{ item.goldTitle }}
                </option>
                <option v-for="card in problemTypes" :key="card.id" :value="card.id">
                  {{ card.title }}
                </option>
                <option value="__new">其他问题类型（仅评估，不创建业务类型）</option>
              </Select>
              <Input
                v-if="choices[item.id] === '__new'"
                v-model="titles[item.id]"
                aria-label="人工判定类型名称"
                placeholder="人工判定的类型名称"
                class="max-w-xs"
                :disabled="!canLabel || busy"
              />
              <Button
                v-if="canLabel"
                size="sm"
                :disabled="busy || detail.run.status === 'running'"
                @click="save(item)"
                >确认正确归属</Button
              >
              <RouterLink
                :to="{
                  path: '/problems',
                  query: {
                    dataset: datasetId,
                    ...(item.problemId ? { problem: String(item.problemId) } : {}),
                  },
                }"
                target="_blank"
                rel="noopener noreferrer"
                class="text-xs text-accent-600 underline dark:text-accent-400"
                >前往问题处理</RouterLink
              >
              <RouterLink
                :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: item.commentId } }"
                target="_blank"
                rel="noopener noreferrer"
                class="text-xs text-accent-600 underline dark:text-accent-400"
                >查看原评论</RouterLink
              >
            </div>
          </article>
          <div class="mt-4 flex flex-wrap items-center gap-3 text-xs text-ink-400">
            第 {{ page }} / {{ pages }} 页<Button
              size="sm"
              :disabled="busy || page <= 1"
              @click="page--"
              >上一页</Button
            ><Button size="sm" :disabled="busy || page >= pages" @click="page++">下一页</Button>
          </div>
        </Card>
      </template>
    </template>
  </div>
</template>
