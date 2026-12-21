<script setup lang="ts">
import { useTimeoutFn } from '@vueuse/core'
import { MessageSquare, Search, SlidersHorizontal } from 'lucide-vue-next'
import { computed, nextTick, ref, watch } from 'vue'

import type { ProblemCard, ProblemStatus } from '@/api/types'
import { Badge, Button, Card, Input, Select } from '@/components/ui'
import type { SessionUser } from '@/lib/auth'
import { SEARCH_DEBOUNCE_MS } from '@/lib/constants'

import { memberName, problemPriorityLabels, problemStatusLabels } from './types'

const props = defineProps<{
  cards: ProblemCard[]
  selectedId: string
  members: SessionUser[]
}>()
defineEmits<{ selectCard: [id: string] }>()

const showSearch = ref(false)
const showFilter = ref(false)
const search = ref('')
const keyword = ref('')
const status = ref<ProblemStatus | ''>('')
const searchField = ref<HTMLElement | null>(null)
const { start: scheduleSearch, stop: cancelSearch } = useTimeoutFn((value: string) => {
  keyword.value = value
}, SEARCH_DEBOUNCE_MS, { immediate: false })
watch(() => search.value.trim().toLocaleLowerCase(), (value) => {
  if (value === keyword.value) cancelSearch()
  else scheduleSearch(value)
})
const visibleCards = computed(() => props.cards.filter(card =>
  (!status.value || card.status === status.value) && card.title.toLocaleLowerCase().includes(keyword.value),
))

async function toggleSearch() {
  showSearch.value = !showSearch.value
  if (showSearch.value) {
    await nextTick()
    searchField.value?.querySelector('input')?.focus()
  } else search.value = ''
}
</script>

<template>
  <Card class="min-w-0 p-3">
    <div class="flex items-center gap-2">
      <slot />
      <Button size="sm" class="size-9! shrink-0 p-0!" aria-label="搜索问题" aria-controls="problem-search" :aria-expanded="showSearch" @click="toggleSearch"><Search :size="16" /></Button>
      <Button size="sm" class="size-9! shrink-0 p-0!" aria-label="筛选问题" aria-controls="problem-filter" :aria-expanded="showFilter" @click="showFilter = !showFilter"><SlidersHorizontal :size="16" /></Button>
    </div>
    <div v-show="showSearch" id="problem-search" ref="searchField" class="mt-2">
      <Input v-model="search" aria-label="按名称搜索问题" placeholder="按名称搜索问题" />
    </div>
    <div v-show="showFilter" id="problem-filter" class="mt-2">
      <Select v-model="status" aria-label="按状态筛选问题">
        <option value="">全部状态</option>
        <option v-for="(label, value) in problemStatusLabels" :key="value" :value="value">{{ label }}</option>
      </Select>
    </div>
    <div
      class="mt-4 max-h-[min(40vh,320px)] space-y-2 overflow-y-auto pr-1.5 [overflow-anchor:none] [scrollbar-gutter:stable] lg:h-[min(68vh,640px)] lg:max-h-none"
      role="region"
      aria-label="问题卡片列表"
      tabindex="0"
    >
      <Card
        v-for="card in visibleCards"
        :key="card.id"
        class="relative space-y-2 p-3 transition-colors hover:border-accent-500/60"
        :class="selectedId === card.id ? 'border-accent-500! bg-accent-500/8! ring-1 ring-inset ring-accent-500/30' : ''"
      >
        <button
          type="button"
          class="absolute inset-0 w-full rounded-xl focus-visible:outline-2 focus-visible:outline-accent-500"
          :aria-label="card.title"
          :aria-pressed="selectedId === card.id"
          @click="$emit('selectCard', card.id)"
        />
        <div class="break-words text-base font-semibold text-ink-100">{{ card.title }}</div>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-ink-400">
          <Badge>{{ problemStatusLabels[card.status] }}</Badge>
          <span :aria-label="`优先级 ${problemPriorityLabels[card.priority]}`">{{ problemPriorityLabels[card.priority] }}</span>
          <span class="inline-flex items-center gap-1" :aria-label="`${card.commentCount} 条关联反馈`"><MessageSquare :size="14" />{{ card.commentCount }}</span>
          <span v-if="card.recurrenceAt" class="text-amber-600 dark:text-amber-400">疑似复发</span>
        </div>
        <div class="flex min-h-6 flex-wrap items-center gap-1.5 break-words text-xs text-ink-500">
          <span>负责人：{{ memberName(members, card.assigneeId) }}</span>
          <span v-if="card.overdue" class="text-red-500">已逾期</span>
        </div>
      </Card>
      <p v-if="!visibleCards.length" class="p-3 text-sm text-ink-400">
        {{ cards.length ? '没有符合条件的问题。' : '暂无问题卡片。' }}
      </p>
    </div>
  </Card>
</template>
