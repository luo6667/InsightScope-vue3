<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, ref } from 'vue'
import { useRouter } from 'vue-router'

import { generateWiki, getWikiForCard } from '@/api/wiki'
import { Button } from '@/components/ui'
import { errMsg } from '@/lib/errors'
import { useSettingsStore } from '@/stores/settings'

const props = defineProps<{
  cardId: string
  resolved: boolean
  canHandle: boolean
  disabled: boolean
}>()
const router = useRouter()
const client = useQueryClient()
const settings = useSettingsStore()
const { data, isPending, error } = useQuery({
  queryKey: computed(() => ['wiki-card', props.cardId]),
  queryFn: () => getWikiForCard(props.cardId),
  refetchInterval: (query) =>
    query.state.data?.page?.generation_status === 'generating' ? 2000 : false,
})
const page = computed(() => data.value?.page)
const generationError = ref('')
const busy = ref(false)
let active = true
onBeforeUnmount(() => {
  active = false
})

async function generate() {
  if (busy.value || !props.canHandle || props.disabled) return
  const id = props.cardId
  busy.value = true
  generationError.value = ''
  try {
    const result = await generateWiki(id, settings.$state)
    await client.invalidateQueries({ queryKey: ['wiki-card', id] })
    await client.invalidateQueries({ queryKey: ['wiki-list'] })
    if (!active || id !== props.cardId) return
    await router.push(
      result.status === 'published'
        ? { name: 'wiki-detail', params: { slug: result.slug } }
        : { name: 'wiki-review', params: { id: result.id } },
    )
  } catch (cause) {
    generationError.value = errMsg(cause)
  } finally {
    busy.value = false
  }
}
defineExpose({ generate })
</script>

<template>
  <section
    v-if="resolved || page"
    class="mt-4 space-y-2 rounded-lg border border-ink-700/60 p-3"
    aria-label="知识沉淀"
  >
    <h3 class="text-sm font-medium text-ink-100">知识沉淀</h3>
    <p v-if="isPending" class="text-xs text-ink-400">正在查询知识页…</p>
    <RouterLink
      v-else-if="page?.status === 'published'"
      :to="{ name: 'wiki-detail', params: { slug: page.slug } }"
      class="text-sm text-accent-500 underline"
      >已发布 · 查看知识页</RouterLink
    >
    <p v-else-if="page?.status === 'archived'" class="text-xs text-ink-400">知识页已归档</p>
    <RouterLink
      v-else-if="page?.status === 'draft' && canHandle"
      :to="{ name: 'wiki-review', params: { id: page.id } }"
      class="text-sm text-accent-500 underline"
    >
      {{ page.generation_status === 'generating' ? '正在生成 · 查看进度' : '待审核 · 打开草稿' }}
    </RouterLink>
    <p v-else-if="error" role="alert" class="text-xs text-red-400">{{ error.message }}</p>
    <Button
      v-else-if="canHandle && resolved"
      size="sm"
      variant="outline"
      :disabled="busy || disabled"
      @click="generate"
      >{{ busy ? '正在提交…' : '生成 Wiki 草稿' }}</Button
    >
    <p v-else class="text-xs text-ink-400">暂无已发布的知识页</p>
    <p v-if="generationError" role="alert" class="text-xs text-red-400">{{ generationError }}</p>
  </section>
</template>
