<script setup lang="ts">
import { Badge } from '@/components/ui'

defineProps<{ count: number }>()
</script>

<template>
  <Badge
    v-if="count > 0"
    tone="accent"
    class="min-w-5 shrink-0 justify-center leading-4 tabular-nums"
    role="img"
    :aria-label="`当前数据集 ${count} 条未确认告警`"
    :title="`当前数据集 ${count} 条未确认告警`"
  >{{ count > 99 ? '99+' : count }}</Badge>
</template>
