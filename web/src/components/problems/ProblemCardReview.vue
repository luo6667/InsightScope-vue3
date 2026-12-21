<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'
import { toast } from 'vue-sonner'

import { get, patch } from '@/api/client'
import type { ProblemCard } from '@/api/types'
import { Button, Card, Select } from '@/components/ui'

type ReviewItem = {
  commentId: string
  content: string
  goldKind: string
  goldProblemId: number | null
  goldTitle: string
  reviewedAt: string | null
}

const props = defineProps<{ datasetId: string; cardId: string; cards: ProblemCard[]; canLabel: boolean }>()
const client = useQueryClient()
const page = ref(1)
const saving = ref('')
const choices = ref<Record<string, string>>({})
const path = computed(() => `/datasets/${props.datasetId}/problems/${props.cardId}/reviews`)
const { data, error, isPending, refetch } = useQuery({
  queryKey: computed(() => ['card-reviews', props.datasetId, props.cardId, page.value]),
  queryFn: () => get<{ items: ReviewItem[]; total: number; limit: number }>(path.value, { page: page.value }),
})
watch(data, value => {
  choices.value = Object.fromEntries((value?.items ?? []).map(item => [
    item.commentId,
    item.goldKind === 'problem' ? String(item.goldProblemId ?? '') : item.goldKind || '',
  ]))
}, { immediate: true })
const lastPage = computed(() => Math.max(1, Math.ceil((data.value?.total ?? 0) / (data.value?.limit ?? 20))))

async function save(item: ReviewItem) {
  const choice = choices.value[item.commentId]
  if (!props.canLabel || saving.value || !choice) return
  const current = path.value
  saving.value = item.commentId
  try {
    const answer = choice === 'praise' || choice === 'uncertain'
      ? { kind: choice }
      : { kind: 'problem', problemId: choice }
    await patch(`${current}/${item.commentId}`, answer)
    if (current === path.value) await refetch()
    void client.invalidateQueries({ queryKey: ['wiki-detail'] })
    toast.success('人工答案已保存')
  } catch (cause) {
    toast.error(cause instanceof Error ? cause.message : '保存人工答案失败')
  } finally {
    saving.value = ''
  }
}
</script>

<template>
  <Card class="space-y-3 p-5">
    <h3 class="font-medium">按问题卡片核对</h3>
    <p class="text-sm text-ink-400">核对卡片关联的全部反馈。保存人工答案只更新评估记录。</p>
    <p v-if="error" role="alert" class="text-sm text-red-500">{{ error.message }}</p>
    <p v-else-if="isPending" role="status" class="text-sm text-ink-400">正在加载关联反馈…</p>
    <p v-else-if="!data?.items.length" class="text-sm text-ink-400">这张卡片暂无关联反馈。</p>
    <template v-else>
      <p class="text-sm text-ink-400">共 {{ data.total }} 条关联反馈</p>
      <article v-for="item in data.items" :key="item.commentId" class="space-y-2 border-t border-ink-800 py-3">
        <p class="whitespace-pre-wrap break-words text-sm">{{ item.content }}</p>
        <p class="text-xs text-ink-400">
          {{ item.reviewedAt ? `人工答案：${item.goldTitle}` : '待核对' }}
        </p>
        <div class="flex flex-wrap items-center gap-2">
          <Select
            v-model="choices[item.commentId]"
            aria-label="人工判定归属"
            class="max-w-xs"
            :disabled="!canLabel || !!saving"
          >
            <option value="">选择人工答案</option>
            <option v-if="item.goldProblemId && !cards.some(card => card.id === String(item.goldProblemId))" :value="String(item.goldProblemId)" disabled>
              {{ item.goldTitle }}
            </option>
            <option v-for="card in cards" :key="card.id" :value="card.id">{{ card.title }}</option>
            <option value="praise">好评</option>
            <option value="uncertain">暂不归类</option>
          </Select>
          <Button v-if="canLabel" size="sm" :disabled="!!saving || !choices[item.commentId]" @click="save(item)">
            保存人工答案
          </Button>
          <Button size="sm" :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: item.commentId } }">
            查看原评论
          </Button>
        </div>
      </article>
      <nav v-if="lastPage > 1" aria-label="卡片核对分页" class="flex items-center gap-3 text-xs text-ink-400">
        第 {{ page }} / {{ lastPage }} 页
        <Button size="sm" :disabled="!!saving || page <= 1" @click="page--">上一页</Button>
        <Button size="sm" :disabled="!!saving || page >= lastPage" @click="page++">下一页</Button>
      </nav>
    </template>
  </Card>
</template>
