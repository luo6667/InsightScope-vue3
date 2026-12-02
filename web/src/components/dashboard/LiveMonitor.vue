<script setup lang="ts">
import { Activity, Bell, Pause, Play, RotateCcw, X } from 'lucide-vue-next'
import { AnimatePresence, motion } from 'motion-v'
import { computed, ref, watch } from 'vue'

import type { ReplayComment, ReplaySnapshot } from '@/api/replay'
import { Badge, Button, Card, CardHeader, Select } from '@/components/ui'

import { SENTIMENT } from './options'

const props = defineProps<{
  canControl: boolean
  state: ReplaySnapshot
  busy: boolean
  error: string
  onAction: (action: 'start' | 'pause' | 'resume') => void
  onReplay: () => void
  onSpeedChange: (speed: number) => void
  onDismissAlert: (id: string) => void
  onRefresh: () => void
}>()
const arrivals = ref(0)
watch(
  () => props.state,
  (next, previous) => {
    arrivals.value =
      next.generation === previous.generation
        ? Math.min(Math.max(0, next.inflow - previous.inflow), next.liveComments.length)
        : 0
  },
  { flush: 'sync' },
)
const speedModel = computed<string | number | undefined>({
  get: () => props.state.speed,
  set: (value) => props.onSpeedChange(Number(value)),
})
const primaryLabel = computed(() =>
  props.state.status === 'playing' ? '暂停' : props.state.status === 'paused' ? '继续' : '播放',
)
const action = () =>
  props.onAction(
    props.state.status === 'playing'
      ? 'pause'
      : props.state.status === 'paused'
        ? 'resume'
        : 'start',
  )
const statusText = computed(() =>
  props.state.status === 'completed'
    ? `播放完成 · ${props.state.inflow} / ${props.state.total} 条`
    : props.state.status === 'paused'
      ? `已暂停 · ${props.state.inflow} / ${props.state.total} 条`
      : props.state.status === 'playing'
        ? `播放中 · ${props.state.inflow} / ${props.state.total} 条`
        : '待机，点击播放开始',
)
function sentiment(comment: ReplayComment): 'pos' | 'neu' | 'neg' | null {
  return comment.analyzed &&
    (comment.sentiment === 'pos' || comment.sentiment === 'neu' || comment.sentiment === 'neg')
    ? comment.sentiment
    : null
}
</script>

<template>
  <Card role="region" aria-label="评论重放" class="mt-4">
    <CardHeader title="实时监控 · 评论重放"
      ><template #icon><Activity :size="15" /></template
    ></CardHeader>
    <div class="p-4">
      <p class="mb-3 text-xs leading-5 text-ink-400">
        回放现有评论，不调用 AI。模拟告警仅计入本轮，不影响正式告警；每个账号独立播放。
      </p>
      <div class="flex flex-wrap items-center gap-2">
        <Select
          v-model="speedModel"
          :disabled="!canControl || busy"
          aria-label="评论重放速度"
          class="h-8 w-28 text-xs"
        >
          <option value="1">1x 慢速</option>
          <option value="5">5x 正常</option>
          <option value="10">10x 加速</option>
          <option value="20">20x 极速</option>
        </Select>
        <Button
          v-if="state.status !== 'completed'"
          variant="primary"
          :disabled="!canControl || busy"
          size="sm"
          @click="action"
        >
          <Pause v-if="state.status === 'playing'" :size="13" /><Play v-else :size="13" />{{
            primaryLabel
          }}
        </Button>
        <Button
          v-if="state.status !== 'idle'"
          :variant="state.status === 'completed' ? 'primary' : 'outline'"
          :disabled="!canControl || busy"
          size="sm"
          @click="onReplay"
          ><RotateCcw :size="13" />重播</Button
        >
        <span role="status" aria-live="polite" class="text-[13px] text-ink-400">{{
          busy ? '正在同步播放状态…' : statusText
        }}</span>
      </div>
      <p v-if="!canControl" role="status" class="mt-2 text-xs text-ink-400">
        需要此评论集的查看权限才能控制评论重放。
      </p>
      <p v-if="state.status === 'paused'" class="mt-2 text-xs text-ink-400">
        继续将从暂停位置播放；重播会清零本轮统计并从头开始。
      </p>
      <div class="mt-3 grid grid-cols-3 gap-2">
        <div class="min-w-0 rounded-lg border border-ink-800 bg-ink-950 px-3 py-2">
          <div class="min-h-8 text-xs text-ink-400">已流入</div>
          <div class="mt-0.5 text-lg font-semibold tabular-nums text-ink-100">
            {{ state.inflow }}
          </div>
        </div>
        <div class="min-w-0 rounded-lg border border-ink-800 bg-ink-950 px-3 py-2">
          <div class="min-h-8 text-xs text-ink-400">窗口负面率</div>
          <div
            class="mt-0.5 h-7 text-lg font-semibold leading-7 tabular-nums"
            :class="
              state.windowNegRate === null
                ? 'text-ink-400'
                : state.windowNegRate > 40
                  ? 'text-red-600 dark:text-red-400'
                  : state.windowNegRate > 20
                    ? 'text-amber-600 dark:text-amber-400'
                    : 'text-emerald-600 dark:text-emerald-400'
            "
          >
            <span v-if="state.windowNegRate === null" class="whitespace-nowrap text-xs"
              >暂无数据</span
            >
            <span v-else>{{ state.windowNegRate }}%</span>
          </div>
        </div>
        <div class="min-w-0 rounded-lg border border-ink-800 bg-ink-950 px-3 py-2">
          <div class="min-h-8 text-xs text-ink-400">本轮模拟告警</div>
          <div
            class="mt-0.5 text-lg font-semibold tabular-nums"
            :class="state.alertCount ? 'text-red-600 dark:text-red-400' : 'text-ink-100'"
          >
            {{ state.alertCount }}
          </div>
        </div>
      </div>
      <p class="mt-2 text-xs text-ink-400">
        最近 {{ state.windowCount }} 条已播放评论 ·
        <span>有效分析 {{ state.windowAnalyzed }} / {{ state.windowCount }} 条</span
        >；未分析评论不计入负面率。
      </p>
      <div
        v-if="error"
        role="alert"
        class="mt-3 flex flex-wrap items-center gap-2 text-xs text-red-600 dark:text-red-400"
      >
        {{ error }}<Button size="sm" :disabled="busy" @click="onRefresh">重试加载</Button>
      </div>
      <div class="mt-3 space-y-2">
        <div
          v-for="alert in state.alerts"
          :key="alert.id"
          class="flex items-start gap-2 rounded-lg border border-amber-300 bg-amber-50 px-3 py-2 text-sm text-amber-800 dark:border-amber-800/50 dark:bg-amber-950/30 dark:text-amber-200"
        >
          <Bell :size="15" class="mt-0.5 shrink-0" /><span class="min-w-0 flex-1 break-words">{{
            alert.message
          }}</span>
          <button
            type="button"
            :disabled="!canControl || busy"
            aria-label="关闭模拟告警"
            class="shrink-0 rounded p-1 focus-visible:outline-2 focus-visible:outline-accent-500 disabled:opacity-40"
            @click="onDismissAlert(alert.id)"
          >
            <X :size="14" />
          </button>
        </div>
      </div>
      <div class="mt-3 h-64 overflow-hidden" aria-label="本轮已播放评论">
        <div
          v-if="!state.liveComments.length"
          class="flex h-full items-center justify-center text-[13px] text-ink-400"
        >
          {{
            state.status === 'playing'
              ? '正在等待第一条评论…'
              : '点击「播放」后，评论将按时间顺序流入'
          }}
        </div>
        <AnimatePresence :initial="false">
          <motion.div
            v-for="(comment, index) in state.liveComments"
            :key="`${state.generation}:${comment.id}`"
            :layout="true"
            :initial="{ opacity: 0, y: -10, height: 0 }"
            :animate="{ opacity: 1, y: 0, height: 'auto' }"
            :exit="{ opacity: 0, height: 0, marginTop: 0 }"
            :transition="{
              duration: 0.2,
              delay: index < arrivals ? (arrivals - index - 1) * Math.min(0.1, 1 / state.speed) : 0,
            }"
            class="mb-1.5 flex items-start gap-2.5 overflow-hidden rounded-lg border border-ink-800 bg-ink-950 px-3 py-2"
          >
            <span
              class="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full"
              :class="sentiment(comment) ? SENTIMENT[sentiment(comment)!].dot : 'bg-ink-500'"
            />
            <div class="min-w-0 flex-1">
              <p class="whitespace-pre-wrap break-words text-[13px] text-ink-100">
                {{ comment.content }}
              </p>
              <p class="mt-0.5 text-xs text-ink-400">
                {{ comment.author || '匿名用户' }} · {{ comment.platform || '导入来源' }}
              </p>
            </div>
            <Badge :tone="sentiment(comment) ?? 'neutral'" class="shrink-0">{{
              sentiment(comment) ? SENTIMENT[sentiment(comment)!].label : '未分析'
            }}</Badge>
          </motion.div>
        </AnimatePresence>
      </div>
    </div>
  </Card>
</template>
