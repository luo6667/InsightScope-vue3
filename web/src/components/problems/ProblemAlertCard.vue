<script setup lang="ts">
import { AlertTriangle } from 'lucide-vue-next'

import type { AlertContext } from '@/api/types'
import { Button, Card } from '@/components/ui'

defineProps<{
  alertContext: AlertContext
  datasetId: string
  selectedId: string
  canHandle: boolean
  interactionBusy: boolean
}>()

defineEmits<{
  assign: [commentId: string]
}>()
</script>

<template>
  <Card class="mt-5 border-amber-800/60 p-4">
    <div class="flex items-center gap-2 text-sm font-medium text-amber-300">
      <AlertTriangle :size="16" /> 告警依据
    </div>
    <p class="mt-1 text-xs text-ink-300">
      {{ alertContext.message
      }}{{ alertContext.sampled ? ' · 历史告警仅显示触发时间附近的评论样本' : '' }}
    </p>
    <div
      v-for="comment in alertContext.comments"
      :key="comment.id"
      class="mt-2 border-t border-ink-800 pt-2 text-xs text-ink-300"
    >
      <RouterLink
        v-if="comment.problemId !== '0'"
        :to="{ path: '/problems', query: { dataset: datasetId, problem: comment.problemId } }"
        class="text-accent-400 underline"
        >查看所属问题</RouterLink
      >
      <span class="ml-2">{{ comment.content }}</span>
      <Button
        v-if="comment.problemId === '0' && selectedId && canHandle"
        size="sm"
        variant="ghost"
        :disabled="interactionBusy"
        @click="$emit('assign', comment.id)"
        >归入当前问题</Button
      >
    </div>
  </Card>
</template>
