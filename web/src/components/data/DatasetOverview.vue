<script setup lang="ts">
/**
 * 数据集概览与操作：定时抓取、导出 CSV、跳转监控台或分析、删除。
 */
import { useMutation } from '@tanstack/vue-query'
import {
  AlertTriangle,
  Activity,
  ArrowRight,
  CircleCheck,
  Clock3,
  Database,
  Download,
  FileUp,
  History,
  MessagesSquare,
  Pause,
  Play,
  RefreshCw,
  Trash2,
} from 'lucide-vue-next'
import { computed, ref } from 'vue'
import { toast } from 'vue-sonner'

import { deleteDataset, exportComments, pullFeedNow, startFeedPull, stopFeedPull } from '@/api/api'
import type { DatasetInfo } from '@/api/types'
import ImportBatchHistory from '@/components/data/ImportBatchHistory.vue'
import { Badge, Button, Card, CardSkeleton, EmptyState, StatCard } from '@/components/ui'
import { useDatasets } from '@/composables/useData'
import { useDemoMode } from '@/composables/useDemoMode'
import { useInvalidateDataset } from '@/composables/useInvalidateDataset'
import { getCurrentUser } from '@/lib/auth'
import { errMsg } from '@/lib/errors'
import { formatTime } from '@/lib/format'

const typeLabel: Record<string, string> = {
  builtin: '演示数据',
  imported: '导入数据',
  feed: '定时抓取',
  github: 'GitHub',
  synthetic: '合成演示数据',
}

const props = defineProps<{ datasetId: string }>()
const invalidate = useInvalidateDataset()
const { data: datasets, isLoading, error } = useDatasets(8000)
const isAdmin = getCurrentUser()?.role === 'admin'
const demoMode = useDemoMode()
const actionError = ref<string | null>(null)

const queryError = computed(() => (error.value ? errMsg(error.value) : ''))
const visibleDatasets = computed(() =>
  props.datasetId ? datasets.value?.filter((row) => row.id === props.datasetId) : datasets.value,
)
const selectedDataset = computed(() => visibleDatasets.value?.length === 1 ? visibleDatasets.value[0] : undefined)
const showsImportHistory = computed(() => selectedDataset.value?.type === 'imported' || selectedDataset.value?.type === 'synthetic')
const canReadHistory = computed(() => isAdmin || selectedDataset.value?.permissions?.includes('append_import'))

const del = useMutation({
  mutationFn: deleteDataset,
  onSuccess: () => {
    invalidate.datasets()
    toast.success('数据集已删除')
  },
  onError: (e) => {
    actionError.value = `删除失败：${errMsg(e)}`
  },
})
const feedStart = useMutation({
  mutationFn: startFeedPull,
  onSuccess: () => invalidate.datasets(),
  onError: (e) => {
    actionError.value = `启动抓取失败：${errMsg(e)}`
  },
})
const feedStop = useMutation({
  mutationFn: stopFeedPull,
  onSuccess: () => invalidate.datasets(),
  onError: (e) => {
    actionError.value = `停止抓取失败：${errMsg(e)}`
  },
})
const feedPull = useMutation({
  mutationFn: pullFeedNow,
  onSuccess: (r) => {
    invalidate.datasets()
    // 后端带锁：定时抓取正在跑时手动点击会被跳过（skipped），此时弹「新增 0 条」的成功提示是误导
    if (r.skipped) toast.info('已有抓取任务正在进行，本次未重复抓取')
    else if (r.count === 0) toast.info('抓取完成，没有新增评论')
    else toast.success(`抓取完成，新增 ${r.count} 条评论`)
  },
  onError: (e) => {
    actionError.value = `抓取失败：${errMsg(e)}`
  },
})

/** React 版里是内联的 onClick 闭包；Vue 模板取不到全局 confirm，抽成函数（文案不变） */
const confirmDelete = (d: DatasetInfo) => {
  if (confirm(`确认删除「${d.name}」及其评论？`)) del.mutate(d.id)
}
const exportDataset = async (id: string) => {
  try { await exportComments(id, 'csv') }
  catch (error) { toast.error(errMsg(error)) }
}
</script>

<template>
  <div class="space-y-4">
    <CardSkeleton v-if="isLoading" :rows="3" />
    <div
      v-if="error"
      class="rounded-lg border border-red-600/40 bg-red-100 px-4 py-3 text-sm text-red-800 dark:border-red-800/60 dark:bg-red-950/30 dark:text-red-300"
    >
      {{ queryError }}
    </div>
    <div
      v-if="actionError"
      class="rounded-lg border border-red-600/40 bg-red-100 px-4 py-3 text-sm text-red-800 dark:border-red-800/60 dark:bg-red-950/30 dark:text-red-300"
    >
      {{ actionError }}
      <Button size="sm" type="button" class="ml-2" @click="actionError = null">关闭</Button>
    </div>

    <EmptyState
      v-if="datasets && datasets.length === 0"
      title="还没有数据集"
      :desc="isAdmin ? (demoMode ? '可粘贴评论、上传 CSV、定时抓取或导入内置场景' : '可粘贴评论、上传 CSV 或通过 URL 定时抓取反馈') : '请联系管理员分配数据集权限'"
    >
      <template #icon>
        <Database :size="26" :stroke-width="1.6" />
      </template>
      <template #action>
        <slot name="import-action" />
      </template>
    </EmptyState>

    <Card v-for="d in visibleDatasets || []" :key="d.id" :hover="!selectedDataset" class="flex flex-wrap items-center gap-3 px-4 py-4 sm:px-5">
      <span
        class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-ink-800 text-accent-600 dark:text-accent-400"
      >
        <Database :size="16" :stroke-width="2" />
      </span>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-2">
          <span class="truncate font-semibold text-ink-100">{{ d.name }}</span>
          <Badge :tone="d.type === 'builtin' ? 'accent' : d.type === 'feed' ? 'pos' : 'neutral'">
            {{ typeLabel[d.type] }}
          </Badge>
          <span
            v-if="d.type === 'feed' && d.feedRunning"
            class="flex items-center gap-1.5 text-xs text-emerald-600 dark:text-emerald-400"
          >
            <span class="relative flex h-2 w-2">
              <span
                class="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-500 opacity-60"
              />
              <span class="relative inline-flex h-2 w-2 rounded-full bg-emerald-500" />
            </span>
            运行中
          </span>
        </div>
        <div v-if="!selectedDataset" class="mt-0.5 text-[13px] text-ink-400">
          <span class="tabular-nums">{{ d.commentCount }}</span> 条评论 · 已分析
          <span class="tabular-nums">{{ d.analyzedCount }}</span>
          <template v-if="d.type === 'feed' && d.feedLastAt">
            · 最近抓取
            <span class="tabular-nums text-ink-200">{{ d.feedLastCount }}</span> 条（{{
              new Date(d.feedLastAt).toLocaleTimeString('zh-CN')
            }}）
          </template>
          <div
            v-if="d.type === 'feed' && d.feedLastError"
            class="mt-1 flex items-center gap-1 text-xs text-red-600 dark:text-red-400"
          >
            <AlertTriangle :size="11" />
            抓取失败：{{ d.feedLastError }}
          </div>
        </div>
      </div>
      <div class="flex w-full flex-wrap items-center gap-1.5 md:w-auto">
        <template v-if="d.type === 'feed'">
          <Button v-if="d.feedRunning && d.permissions?.includes('append_import')" size="sm" variant="ghost" @click="feedStop.mutate(d.id)">
            <Pause :size="12" />
            停止
          </Button>
          <Button v-else-if="d.permissions?.includes('append_import')" size="sm" variant="ghost" @click="feedStart.mutate(d.id)">
            <Play :size="12" />
            启动
          </Button>
          <el-tooltip v-if="d.permissions?.includes('append_import')" content="立即抓取一次" placement="top">
            <Button size="sm" variant="ghost" @click="feedPull.mutate(d.id)">
              <RefreshCw :size="12" />
            </Button>
          </el-tooltip>
        </template>
        <Button size="sm" @click="exportDataset(d.id)"><Download :size="14" aria-hidden="true" />导出 CSV</Button>
        <Button size="sm" :to="{ name: 'dashboard', query: { dataset: d.id } }">
          监控台 <ArrowRight :size="13" aria-hidden="true" />
        </Button>
        <Button v-if="!selectedDataset" size="sm" :to="{ name: 'problems', query: { dataset: d.id }, hash: '#workflow-task' }">分析</Button>
        <Button v-if="isAdmin" size="sm" variant="ghost" aria-label="删除数据集" @click="confirmDelete(d)">
          <Trash2 :size="13" class="text-ink-400 hover:text-red-600 dark:hover:text-red-400" />
        </Button>
      </div>
    </Card>

    <template v-if="selectedDataset">
      <section aria-label="评论分析统计" class="grid grid-cols-3 gap-2 sm:gap-4">
        <StatCard class="min-w-0 sm:px-5 sm:py-5" label="评论总量">
          <template #icon><MessagesSquare :size="16" aria-hidden="true" class="shrink-0 text-accent-600 dark:text-accent-400" /></template>
          <span class="text-2xl sm:text-4xl">{{ selectedDataset.commentCount }}</span>
        </StatCard>
        <StatCard class="min-w-0 sm:px-5 sm:py-5" label="已分析">
          <template #icon><CircleCheck :size="16" aria-hidden="true" class="shrink-0 text-emerald-600 dark:text-emerald-400" /></template>
          <span class="text-2xl sm:text-4xl">{{ selectedDataset.analyzedCount }}</span>
        </StatCard>
        <StatCard class="min-w-0 sm:px-5 sm:py-5" label="未分析">
          <template #icon><Clock3 :size="16" aria-hidden="true" class="shrink-0 text-ink-500" /></template>
          <span class="text-2xl sm:text-4xl">{{ Math.max(0, selectedDataset.commentCount - selectedDataset.analyzedCount) }}</span>
        </StatCard>
      </section>

      <div class="grid gap-4 lg:grid-cols-[minmax(0,1.7fr)_minmax(0,1fr)]">
        <Card class="flex min-w-0 flex-col gap-4 p-4 sm:p-5">
          <h2 class="flex items-center gap-2 text-base font-semibold text-ink-100">
            <History :size="17" aria-hidden="true" class="text-accent-600 dark:text-accent-400" />
            {{ showsImportHistory ? '最近导入' : selectedDataset.type === 'feed' ? '最近抓取' : '数据来源' }}
          </h2>
          <template v-if="showsImportHistory">
            <ImportBatchHistory v-if="canReadHistory" :dataset-id="selectedDataset.id" :limit="3" />
            <p v-else class="rounded-lg bg-ink-850 p-3 text-sm text-ink-400">当前账号没有查看导入记录的权限。</p>
            <div v-if="canReadHistory" class="mt-auto flex justify-end">
              <Button size="sm" :to="{ name: 'data', query: { tab: 'import', dataset: selectedDataset.id }, hash: '#import-history' }">
                查看导入记录 <ArrowRight :size="13" aria-hidden="true" />
              </Button>
            </div>
          </template>
          <template v-else-if="selectedDataset.type === 'feed'">
            <div class="space-y-2 rounded-lg bg-ink-850 p-3 text-sm text-ink-300">
              <p v-if="selectedDataset.feedLastError" role="status" class="flex items-start gap-2 text-red-600 dark:text-red-400">
                <AlertTriangle :size="15" aria-hidden="true" class="mt-0.5 shrink-0" />
                <span class="break-words">抓取失败：{{ selectedDataset.feedLastError }}</span>
              </p>
              <template v-if="selectedDataset.feedLastAt">
                <p>最近成功抓取：{{ formatTime(selectedDataset.feedLastAt) }}</p>
                <p>新增 {{ selectedDataset.feedLastCount }} 条评论</p>
              </template>
              <p v-else>暂无成功抓取记录。</p>
            </div>
          </template>
          <div v-else class="space-y-2 rounded-lg bg-ink-850 p-3 text-sm text-ink-300">
            <p>{{ typeLabel[selectedDataset.type] }}</p>
            <p v-if="selectedDataset.createdAt" class="text-ink-500">创建于 {{ formatTime(selectedDataset.createdAt) }}</p>
          </div>
        </Card>
        <Card class="space-y-4 p-4 sm:p-5">
          <h2 class="flex items-center gap-2 text-base font-semibold text-ink-100">
            <Activity :size="17" aria-hidden="true" class="text-accent-600 dark:text-accent-400" />常用操作
          </h2>
          <div class="grid gap-2.5">
            <Button variant="primary" :to="{ name: 'data', query: { tab: 'comments', dataset: selectedDataset.id } }">
              <MessagesSquare :size="15" aria-hidden="true" />查看评论
            </Button>
            <Button v-if="selectedDataset.type === 'imported' ? canReadHistory : isAdmin" :to="{ name: 'data', query: { tab: 'import', dataset: selectedDataset.id } }">
              <FileUp :size="15" aria-hidden="true" />{{ selectedDataset.type === 'imported' ? '继续导入' : '导入数据' }}
            </Button>
            <Button :to="{ name: 'problems', query: { dataset: selectedDataset.id }, hash: '#workflow-task' }">
              <Activity :size="15" aria-hidden="true" />分析
            </Button>
          </div>
        </Card>
      </div>
    </template>
  </div>
</template>
