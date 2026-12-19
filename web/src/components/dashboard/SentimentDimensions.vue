<script setup lang="ts">
import { computed } from 'vue'

import type { DatasetStats } from '@/api/types'
import { Card, CardHeader } from '@/components/ui'
import {
  type DimensionPolarity,
  dimensionPolarityLabels,
  sentimentDimensionKeys,
  sentimentDimensionLabels,
} from '@/lib/sentimentDimensions'

const props = defineProps<{ stats: DatasetStats }>()
const polarities = Object.keys(dimensionPolarityLabels) as DimensionPolarity[]
const rows = computed(() =>
  sentimentDimensionKeys.flatMap((key) => {
    const counts = props.stats.sentimentDimensions?.[key]
    return counts ? [{ key, counts }] : []
  }),
)
</script>

<template>
  <Card class="mt-4">
    <CardHeader title="AI 分维度情感" />
    <div class="px-4 pb-4 text-sm">
      <p v-if="!rows.length" class="text-ink-400">暂无维度结果。新分析的评论会记录已提及的维度。</p>
      <template v-else>
        <p class="mb-3 text-xs text-ink-400">
          {{ stats.sentimentDimensionComments ?? 0 }} 条评论有维度结果，同一条可计入多个维度。
        </p>
        <dl class="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
          <div v-for="row in rows" :key="row.key" class="rounded-lg border border-ink-800 p-3">
            <dt class="font-medium">{{ sentimentDimensionLabels[row.key] }}</dt>
            <dd class="mt-1 flex flex-wrap gap-x-3 gap-y-1 text-xs text-ink-300">
              <span v-for="polarity in polarities" :key="polarity">
                {{ dimensionPolarityLabels[polarity] }} {{ row.counts[polarity] ?? 0 }}
              </span>
            </dd>
          </div>
        </dl>
      </template>
    </div>
  </Card>
</template>
