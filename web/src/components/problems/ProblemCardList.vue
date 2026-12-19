<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'

import type { ProblemCard, ProblemStatus } from '@/api/types'
import { Badge, Button, Card } from '@/components/ui'
import type { SessionUser } from '@/lib/auth'

import { memberName, type ProblemCategory } from './types'

defineProps<{
  category: ProblemCategory
  cards: ProblemCard[]
  praise: ProblemCard | null
  selectedId: string
  members: SessionUser[]
}>()

defineEmits<{
  switchCategory: [value: ProblemCategory]
  selectCard: [id: string]
}>()

const listPanel = ref<HTMLElement | null>(null)
const listPanelHeight = ref(560)

const statusLabel: Record<ProblemStatus, string> = {
  pending: '待研判',
  in_progress: '处理中',
  resolved: '已解决',
  ignored: '忽略',
}

function updateListPanelHeight() {
  if (!listPanel.value) return
  listPanelHeight.value = Math.max(
    80,
    Math.floor(window.innerHeight - listPanel.value.getBoundingClientRect().top - 16),
  )
}

onMounted(() => {
  updateListPanelHeight()
  window.addEventListener('resize', updateListPanelHeight)
})
onUnmounted(() => window.removeEventListener('resize', updateListPanelHeight))

defineExpose({ updateListPanelHeight })
</script>

<template>
  <div
    ref="listPanel"
    class="relative min-h-0 lg:min-h-[470px]"
    :style="{ '--problem-list-max-height': `${listPanelHeight}px` }"
  >
    <!-- @deprecated 好评维度由后续正面情感维度承接，旧切换和列表暂留。 -->
    <div v-if="false" class="mb-2 flex gap-2" role="tablist" aria-label="反馈类型">
      <Button
        size="sm"
        :variant="category === 'problem' ? 'primary' : 'outline'"
        @click="$emit('switchCategory', 'problem')"
        >问题</Button
      >
      <Button
        size="sm"
        :variant="category === 'praise' ? 'primary' : 'outline'"
        @click="$emit('switchCategory', 'praise')"
        >好评</Button
      >
    </div>
    <div
      class="max-h-[min(65vh,560px)] space-y-2 overflow-y-auto pr-2 lg:h-[470px] lg:max-h-[var(--problem-list-max-height)]"
      role="region"
      aria-label="问题卡片列表"
      tabindex="0"
    >
      <Card v-if="category === 'praise' && !praise" class="p-4 text-sm text-ink-400">
        暂无好评，确认 AI 好评建议后会显示在这里。
      </Card>
      <button
        v-if="category === 'praise' && praise"
        class="w-full rounded-xl text-left focus-visible:outline-2 focus-visible:outline-accent-500"
        :aria-pressed="selectedId === praise.id"
        @click="$emit('selectCard', praise.id)"
      >
        <Card class="border-accent-500 p-3 ring-1 ring-inset ring-accent-500/60">
          <div class="flex items-center justify-between gap-2">
            <span class="text-sm font-medium">好评</span>
            <span
              class="shrink-0 rounded bg-accent-500/15 px-1.5 py-0.5 text-[11px] text-accent-500"
              >当前查看</span
            >
          </div>
          <div class="mt-2 text-xs text-ink-400">{{ praise.commentCount }} 条反馈</div>
        </Card>
      </button>
      <Card v-if="category === 'problem' && !cards.length" class="p-4 text-sm text-ink-400">
        暂无问题卡片，可手动创建或使用 AI 辅助归类。
      </Card>
      <button
        v-for="card in category === 'problem' ? cards : []"
        :key="card.id"
        class="w-full rounded-xl text-left focus-visible:outline-2 focus-visible:outline-accent-500"
        :aria-pressed="selectedId === card.id"
        @click="$emit('selectCard', card.id)"
      >
        <Card
          class="p-3 transition-colors hover:border-accent-600"
          :class="
            selectedId === card.id
              ? 'border-accent-500 bg-accent-500/10 ring-1 ring-inset ring-accent-500/60'
              : ''
          "
        >
          <div class="flex items-start justify-between gap-2">
            <span class="min-w-0 break-words text-sm font-medium text-ink-100">{{
              card.title
            }}</span>
            <span
              v-if="selectedId === card.id"
              class="shrink-0 rounded bg-accent-500/15 px-1.5 py-0.5 text-[11px] text-accent-500"
              >当前查看</span
            >
          </div>
          <div class="mt-2 flex items-center gap-2 text-xs text-ink-400">
            <Badge>{{ statusLabel[card.status] }}</Badge>
            <span>{{ card.commentCount }} 条反馈</span>
            <span>近 7 天 {{ card.recentCount }}</span>
          </div>
          <div class="mt-2 text-xs text-ink-500">
            负责人：{{ memberName(members, card.assigneeId)
            }}<span v-if="card.overdue" class="ml-2 text-red-400">已逾期</span
            ><span v-if="card.recurrenceAt" class="ml-2 text-amber-400">疑似复发</span>
          </div>
        </Card>
      </button>
    </div>
  </div>
</template>
