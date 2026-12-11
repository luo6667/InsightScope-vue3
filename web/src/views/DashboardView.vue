<script setup lang="ts">
import { Radar } from 'lucide-vue-next'
import { computed, defineAsyncComponent, ref, watch } from 'vue'

import type { CommentRow } from '@/api/types'
import CommentModal from '@/components/CommentModal.vue'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import LiveMonitor from '@/components/dashboard/LiveMonitor.vue'
import {
  CHART_PALETTES,
  donutOption,
  topicOption,
  trendOption,
  wordcloudOption,
} from '@/components/dashboard/options'
import OverviewStats from '@/components/dashboard/OverviewStats.vue'
import { periodParams, validPeriod } from '@/components/dashboard/periods'
import RecentComments from '@/components/dashboard/RecentComments.vue'
import type { RangeValue } from '@/components/dashboard/types'
import DatasetPicker from '@/components/DatasetPicker.vue'
import { EmptyState, PageHeader } from '@/components/ui'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useComments, useDatasets, useDatasetStats } from '@/composables/useData'
import { useInvalidateDataset } from '@/composables/useInvalidateDataset'
import { useReplay } from '@/composables/useReplay'
import { useTheme } from '@/composables/useTheme'

const ChartGrid = defineAsyncComponent({
  loader: () => import('@/components/dashboard/ChartGrid.vue'),
  suspensible: false,
})

function daysAgo(n: number): string {
  const d = new Date()
  d.setDate(d.getDate() - n)
  return d.toISOString().slice(0, 10)
}

/**
 * 时间范围口径（E2）：把「本地日历日」的边界转成带时区的 ISO 时刻再发给后端。
 * 原先发 `${date}T00:00:00`（无时区）会被后端按**服务器时区**解析，浏览器与服务器时区不一致时，
 * 「最近 7 天」会整体偏移；这里统一按浏览器本地日边界取绝对时刻（同 TZ 下结果完全一致）。
 */
const invalidate = useInvalidateDataset()
// 当前主题（模块级单例）：图表的调色板依赖它，切换深浅色时自动重算
const { theme } = useTheme()
const { datasetId, setDatasetId } = useCurrentDataset()

const { data: datasets } = useDatasets()
const { data: stats } = useDatasetStats(datasetId)
// 主题钻取：点击主题图后按主题筛选评论
const topicFilter = ref<string | null>(null)
const commentParams = computed<Record<string, unknown>>(() => ({
  limit: 8,
  topic: topicFilter.value ?? undefined,
}))
const { data: commentsRes } = useComments(datasetId, commentParams)

// 时段对比：最近 7 天 vs 前 7 天
const rangeA = ref<RangeValue>({ from: daysAgo(7), to: daysAgo(0) })
const rangeB = ref<RangeValue>({ from: daysAgo(14), to: daysAgo(8) })
const rangeAParams = computed(() =>
  validPeriod(rangeA.value) ? periodParams(rangeA.value) : undefined,
)
const rangeBParams = computed(() =>
  validPeriod(rangeB.value) ? periodParams(rangeB.value) : undefined,
)
const { data: statsA } = useDatasetStats(datasetId, rangeAParams)
const { data: statsB } = useDatasetStats(datasetId, rangeBParams)

// 评论详情弹窗
const selectedComment = ref<CommentRow | null>(null)

const canControlSimulation = computed(
  () =>
    datasets.value
      ?.find((dataset) => dataset.id === datasetId.value)
      ?.permissions?.includes('view') ?? false,
)
const replay = useReplay(datasetId, canControlSimulation)
const {
  state: replayState,
  busy: replayBusy,
  error: replayError,
  loading: replayLoading,
  pendingReplay,
} = replay
watch(datasetId, () => {
  topicFilter.value = null
  selectedComment.value = null
})

const current = computed(() => datasets.value?.find((d) => d.id === datasetId.value))

// 图表 option（computed 承担 React Compiler 的记忆化：stats 不变时引用稳定，避免实时流入触发全图重绘）
// 额外依赖 theme：ECharts 画在 canvas 上读不到 CSS 变量，切换深浅色时必须用新调色板重算 option
const chartOptions = computed(() => {
  const s = stats.value
  if (!s) return null
  const palette = CHART_PALETTES[theme.value]
  return {
    donut: donutOption(s, palette),
    trend: trendOption(s, palette),
    topic: topicOption(s, palette),
    wordcloud: wordcloudOption(s, palette),
  }
})

// 子组件回调仍是 props（与 React 契约同名），这里统一包一层，避免在模板里写行内箭头函数
const handleTopicFilterChange = (t: string | null) => {
  topicFilter.value = t
}
const handleSelectComment = (c: CommentRow) => {
  selectedComment.value = c
}
const handleRangeAChange = (r: RangeValue) => {
  rangeA.value = r
}
const handleRangeBChange = (r: RangeValue) => {
  rangeB.value = r
}
const handleCloseModal = () => {
  selectedComment.value = null
}
const handleSaved = () => {
  invalidate.comments(datasetId.value)
  invalidate.stats(datasetId.value)
}
</script>

<template>
  <div class="mx-auto max-w-6xl px-6 py-8">
    <PageHeader title="舆情监控台" desc="情感、主题与实时舆情走势一览">
      <template #extra>
        <DatasetPicker :datasets="datasets" :dataset-id="datasetId" :on-change="setDatasetId" />
      </template>
    </PageHeader>

    <div v-if="!datasetId" class="mt-8">
      <EmptyState
        title="选择数据集开始监控"
        desc="从右上角选择一个数据集，或先到「导入数据」创建内置场景"
      >
        <template #icon><Radar :size="28" :stroke-width="1.6" /></template>
      </EmptyState>
    </div>

    <template v-if="datasetId && current">
      <OverviewStats :stats="stats" :current="current" />
      <LiveMonitor
        :can-control="canControlSimulation"
        :state="replayState"
        :busy="replayBusy || replayLoading"
        :error="replayError"
        :on-action="(name) => replay.action(name)"
        :on-replay="replay.replay"
        :on-speed-change="(speed) => replay.action('speed', { speed })"
        :on-dismiss-alert="(alertId) => replay.action('dismiss', { alertId })"
        :on-refresh="() => replay.refresh()"
      />
      <ConfirmationDialog
        v-if="pendingReplay"
        title="重新播放评论"
        message="将清零本轮已流入、负面率窗口和模拟告警，使用当前评论和分析结果从第一条重新播放。确定重播吗？"
        confirm-label="确认重播"
        :on-confirm="replay.confirmReplay"
        :on-cancel="() => (pendingReplay = null)"
      />
      <ChartGrid
        :dataset-id="datasetId"
        :stats="stats"
        :chart-options="chartOptions"
        :topic-filter="topicFilter"
        :on-topic-filter-change="handleTopicFilterChange"
        :range-a="rangeA"
        :range-b="rangeB"
        :on-range-a-change="handleRangeAChange"
        :on-range-b-change="handleRangeBChange"
        :stats-a="statsA"
        :stats-b="statsB"
      />
      <RecentComments
        :comments="commentsRes?.comments"
        :topic-filter="topicFilter"
        :on-topic-filter-change="handleTopicFilterChange"
        :on-select="handleSelectComment"
      />
    </template>

    <!-- 这里刻意不写 :key="selectedComment?.id"：父级换 key 会让 Vue 直接重建整个组件，
         内部的 AnimatePresence 永远拿不到「移除」这一帧，关闭时的淡出动画就会失效。
         表单重置已由 CommentModal 内部 watch(props.comment?.id) 负责（与带 key 的行为一致）。 -->
    <CommentModal
      :dataset-id="datasetId"
      :comment="selectedComment"
      :on-close="handleCloseModal"
      :on-saved="handleSaved"
    />
  </div>
</template>
