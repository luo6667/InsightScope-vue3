<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { Scale } from 'lucide-vue-next'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'

import { getProblemComparison, listProblems } from '@/api/api'
import type { DatasetStats } from '@/api/types'
import EChart from '@/components/EChart.vue'
import { Button, Card, CardHeader, Select } from '@/components/ui'
import { useTheme } from '@/composables/useTheme'
import { formatTime } from '@/lib/format'

import { CHART_PALETTES, compareDonut } from './options'
import PeriodFeedbackDialog from './PeriodFeedbackDialog.vue'
import { periodDays, periodParams, validPeriod } from './periods'
import RangeField from './RangeField.vue'
import type { RangeValue } from './types'

const props = defineProps<{
  datasetId: string
  rangeA: RangeValue
  rangeB: RangeValue
  onRangeAChange: (r: RangeValue) => void
  onRangeBChange: (r: RangeValue) => void
  statsA?: DatasetStats
  statsB?: DatasetStats
}>()
const selectedId = ref('')
const feedback = ref<{ label: string; range: RangeValue } | null>(null)
const { theme } = useTheme()
const palette = computed(() => CHART_PALETTES[theme.value])
const {
  data: problems,
  error: problemsError,
  isFetching: problemsFetching,
  refetch: refetchProblems,
} = useQuery({
  queryKey: computed(() => ['comparison-problems', props.datasetId]),
  queryFn: () => listProblems(props.datasetId),
  enabled: computed(() => !!props.datasetId),
  staleTime: 0,
  gcTime: 0,
  refetchOnWindowFocus: true,
})
const choices = computed(
  () => problems.value?.filter((card) => card.kind === 'problem' && !card.mergedInto) ?? [],
)
const unavailable = computed(
  () =>
    !!selectedId.value &&
    !!problems.value &&
    !choices.value.some((card) => card.id === selectedId.value),
)
const datesValid = computed(() => validPeriod(props.rangeA) && validPeriod(props.rangeB))
const parameters = computed((): Record<string, string> => {
  if (!datesValid.value) return {}
  const a = periodParams(props.rangeA),
    b = periodParams(props.rangeB)
  return { fromA: a.from, toA: a.to, fromB: b.from, toB: b.to }
})
const {
  data: comparison,
  error: comparisonError,
  isFetching: comparisonFetching,
  refetch: refetchComparison,
} = useQuery({
  queryKey: computed(() => [
    'problem-comparison',
    props.datasetId,
    selectedId.value,
    parameters.value,
  ]),
  queryFn: () => getProblemComparison(props.datasetId, selectedId.value, parameters.value),
  enabled: computed(
    () =>
      !!props.datasetId &&
      !!selectedId.value &&
      datesValid.value &&
      !!problems.value &&
      !unavailable.value,
  ),
  staleTime: 0,
  gcTime: 0,
  refetchOnWindowFocus: true,
})
const periods = computed(() => [
  { label: '时段 A', range: props.rangeA, stats: props.statsA, counts: comparison.value?.a },
  { label: '时段 B', range: props.rangeB, stats: props.statsB, counts: comparison.value?.b },
])
const overlapping = computed(
  () =>
    datesValid.value &&
    props.rangeA.from <= props.rangeB.to &&
    props.rangeB.from <= props.rangeA.to,
)
const unequalDays = computed(
  () => datesValid.value && periodDays(props.rangeA) !== periodDays(props.rangeB),
)
async function refresh() {
  feedback.value = null
  await refetchProblems()
  if (selectedId.value && datesValid.value && !unavailable.value) await refetchComparison()
}
function workflowFinished(event: Event) {
  if ((event as CustomEvent<string>).detail === props.datasetId) void refresh()
}
onMounted(() => window.addEventListener('insight:workflow-finished', workflowFinished))
onUnmounted(() => window.removeEventListener('insight:workflow-finished', workflowFinished))
watch(
  () => props.datasetId,
  () => {
    selectedId.value = ''
    feedback.value = null
  },
)
watch(
  () => [selectedId.value, props.rangeA.from, props.rangeA.to, props.rangeB.from, props.rangeB.to],
  () => {
    feedback.value = null
  },
)
</script>

<template>
  <Card class="mt-4">
    <CardHeader title="时段对比">
      <template #icon><Scale :size="15" /></template>
      <template #extra><span class="text-xs text-ink-400">两个时间段的评论情况对比</span></template>
    </CardHeader>
    <div class="space-y-4 p-4">
      <div class="flex flex-wrap items-center gap-3">
        <label class="text-xs text-ink-300"
          >问题类型筛选
          <Select
            v-model="selectedId"
            aria-label="问题类型筛选"
            class="mt-1 min-w-44"
            :disabled="problemsFetching"
          >
            <option value="">整个评论集</option>
            <option v-if="unavailable" :value="selectedId" disabled>原问题类型已失效</option>
            <option v-for="card in choices" :key="card.id" :value="card.id">
              {{ card.title }}
            </option>
          </Select>
        </label>
        <Button
          v-if="selectedId || problemsError"
          size="sm"
          :disabled="problemsFetching || comparisonFetching"
          @click="refresh"
          >刷新对比</Button
        >
      </div>
      <div class="flex flex-wrap items-end gap-4">
        <RangeField label="时段 A" :range="rangeA" :on-change="onRangeAChange" />
        <RangeField label="时段 B" :range="rangeB" :on-change="onRangeBChange" />
      </div>
      <p v-if="!datesValid" role="alert" class="text-sm text-red-500">
        请填写合法的时段起止日期，结束日期不能早于开始日期。
      </p>
      <template v-else>
        <p v-if="overlapping" role="status" class="text-xs text-amber-700 dark:text-amber-300">
          时间范围有重叠，部分评论会在两侧重复统计。
        </p>
        <p v-if="unequalDays" class="text-xs text-ink-400">
          两个时段长度不同：时段 A {{ periodDays(rangeA) }} 天，时段 B
          {{ periodDays(rangeB) }} 天。不能仅凭反馈数量变化判断改善。
        </p>
        <template v-if="selectedId">
          <p class="text-xs text-ink-400">
            按当前归类结果统计，包含已关联的各类情感评论；占比为同类反馈数 ÷
            同期全部评论数。归类变更后刷新可更新，不据此自动判断修复有效。
          </p>
          <p
            v-if="problemsError || unavailable || comparisonError"
            role="alert"
            class="text-sm text-red-500"
          >
            {{
              problemsError?.message ||
              (unavailable ? '所选问题类型不存在或已合并，请重新选择。' : comparisonError?.message)
            }}
          </p>
          <p
            v-else-if="comparisonFetching || !comparison"
            role="status"
            class="text-sm text-ink-400"
          >
            正在加载问题对比…
          </p>
          <template v-else>
            <p class="text-xs text-ink-400">
              修复生效时间（仅供参考）：{{
                comparison.problem.effectiveAt
                  ? formatTime(comparison.problem.effectiveAt)
                  : '未记录'
              }}
            </p>
            <div class="grid gap-4 lg:grid-cols-2">
              <section
                v-for="period in periods"
                :key="period.label"
                :aria-label="`${period.label}问题反馈`"
                class="rounded-xl border border-ink-800 bg-ink-950 p-4"
              >
                <h3 class="text-sm font-medium">
                  {{ period.label }} · {{ comparison.problem.title }}
                </h3>
                <p class="mt-1 text-xs text-ink-400">
                  {{ period.range.from }} ~ {{ period.range.to }} ·
                  {{ periodDays(period.range) }} 天
                </p>
                <p
                  v-if="period.counts?.total === 0"
                  class="flex h-40 items-center justify-center text-center text-sm text-ink-400"
                >
                  该时段暂无评论，请调整时间范围
                </p>
                <template v-else-if="period.counts">
                  <dl class="mt-4 grid grid-cols-3 gap-2">
                    <div>
                      <dt class="text-xs text-ink-400">同类反馈数</dt>
                      <dd class="mt-1 text-xl font-semibold">
                        {{ period.counts.problemCount }} 条
                      </dd>
                    </div>
                    <div>
                      <dt class="text-xs text-ink-400">同期全部评论</dt>
                      <dd class="mt-1 text-xl font-semibold">{{ period.counts.total }} 条</dd>
                    </div>
                    <div>
                      <dt class="text-xs text-ink-400">同类反馈占比</dt>
                      <dd class="mt-1 text-xl font-semibold">
                        {{
                          (period.counts.share ?? 0).toLocaleString('zh-CN', {
                            style: 'percent',
                            maximumFractionDigits: 2,
                          })
                        }}
                      </dd>
                    </div>
                  </dl>
                  <p
                    v-if="period.counts.unassignedCount"
                    class="mt-4 text-xs text-amber-700 dark:text-amber-300"
                  >
                    还有 {{ period.counts.unassignedCount }} 条未归类，问题反馈可能未统计完整。
                  </p>
                  <p v-else class="mt-4 text-xs text-ink-400">同期评论均已归类。</p>
                  <Button
                    class="mt-4"
                    size="sm"
                    :disabled="period.counts.problemCount === 0"
                    @click="feedback = { label: period.label, range: { ...period.range } }"
                    >查看该时段反馈</Button
                  >
                </template>
              </section>
            </div>
          </template>
        </template>
        <div v-else-if="statsA && statsB" class="grid gap-4 lg:grid-cols-2">
          <div
            v-for="period in periods"
            :key="period.label"
            class="rounded-xl border border-ink-800 bg-ink-950 p-3"
          >
            <div class="mb-2 text-xs font-medium text-ink-300">
              {{ period.range.from }} ~ {{ period.range.to }}（{{ period.stats?.total }} 条）
            </div>
            <div
              v-if="period.stats?.total === 0"
              role="status"
              class="flex h-40 items-center justify-center px-3 text-center text-sm text-ink-400"
            >
              该时段暂无评论，请调整时间范围
            </div>
            <EChart
              v-else-if="period.stats"
              :option="compareDonut(period.stats, palette)"
              class="h-40"
            />
          </div>
        </div>
      </template>
      <p v-if="problemsError && !selectedId" role="alert" class="text-xs text-red-500">
        问题类型加载失败：{{ problemsError.message }}，可点击刷新重试。
      </p>
    </div>
    <PeriodFeedbackDialog
      v-if="feedback && comparison && selectedId"
      :dataset-id="datasetId"
      :problem-id="selectedId"
      :title="comparison.problem.title"
      :label="feedback.label"
      :range="feedback.range"
      :on-close="() => (feedback = null)"
    />
  </Card>
</template>
