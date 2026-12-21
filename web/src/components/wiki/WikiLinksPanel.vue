<script setup lang="ts">
import { useMutation, useQuery } from '@tanstack/vue-query'
import { computed, ref, watch } from 'vue'

import { queryKeys } from '@/api/queryKeys'
import {
  addWikiLink,
  matchWikiRecurrence,
  removeWikiLink,
  suggestWikiLinks,
  type WikiLink,
  wikiLinkLabels,
} from '@/api/wiki'
import { Button, Card, Select } from '@/components/ui'
import { useWikiEmbedding } from '@/composables/useWikiEmbedding'
import { errMsg } from '@/lib/errors'

const props = defineProps<{ pageId: string; links: WikiLink[]; editable: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const targetId = ref('')
const writing = ref(false)
const actionError = ref('')
const {
  ready: embeddingReady,
  isPending: embeddingPending,
  config: embeddingConfig,
} = useWikiEmbedding()
const recurrence = useMutation({
  mutationFn: () => matchWikiRecurrence(props.pageId, embeddingConfig()),
})
const { data: recurrenceResults, isPending: recurrencePending, error: recurrenceError } = recurrence
const recurrenceMatches = computed(() =>
  recurrenceResults.value?.matches.filter(
    (match) =>
      !props.links.some(
        (link) => link.to_page_id === match.id && link.link_type === 'recurrence_of',
      ),
  ),
)
watch(
  () => props.pageId,
  () => {
    targetId.value = ''
    recurrence.reset()
  },
)
const { data, refetch, error, isPending } = useQuery({
  queryKey: computed(() => queryKeys.wikiSuggestions(props.pageId)),
  queryFn: () => suggestWikiLinks(props.pageId),
  enabled: computed(() => props.editable),
})

async function change(action: () => Promise<unknown>) {
  if (writing.value) return
  writing.value = true
  actionError.value = ''
  try {
    await action()
    emit('changed')
    await refetch()
  } catch (cause) {
    actionError.value = errMsg(cause)
  } finally {
    writing.value = false
  }
}

function addManual() {
  const id = targetId.value
  if (!data.value?.pages?.some(page => page.id === id)) return
  void change(async () => {
    await addWikiLink(props.pageId, { to_page_id: id, link_type: 'manual' })
    targetId.value = ''
  })
}
</script>

<template>
  <Card class="min-w-0 space-y-3 p-4" aria-label="相关知识页">
    <h2 class="font-medium text-ink-100">相关知识页</h2>
    <p v-if="!links.length" class="text-sm text-ink-400">暂无关联知识页</p>
    <ul v-else class="space-y-2 text-sm">
      <li v-for="link in links" :key="link.id" class="flex items-start justify-between gap-2">
        <div class="min-w-0 break-words">
          <Button size="sm"
            :to="{ name: 'wiki-detail', params: { slug: link.slug } }"
            >{{ link.title }}</Button>
          <span class="ml-2 text-xs text-ink-400">{{ wikiLinkLabels[link.link_type] }}</span>
        </div>
        <Button
          v-if="editable"
          size="sm"
          variant="ghost"
          :disabled="writing"
          @click="change(() => removeWikiLink(link.id))"
          >移除关联</Button
        >
      </li>
    </ul>
    <template v-if="editable">
      <div class="space-y-2 border-t border-ink-700/60 pt-3">
        <Button
          v-if="!embeddingPending && embeddingReady"
          size="sm"
          variant="outline"
          :disabled="recurrencePending"
          @click="recurrence.mutate()"
          >{{ recurrencePending ? '匹配中…' : '匹配疑似复发' }}</Button
        >
        <Button size="sm"
          v-else-if="!embeddingPending"
          to="/settings"
          >配置复发匹配的向量模型</Button>
        <p v-if="recurrenceError" role="alert" class="text-sm text-red-400">
          {{ recurrenceError.message }}
        </p>
        <p v-if="recurrenceResults?.limited" class="text-xs text-ink-400">
          本次匹配最近更新的 100 个候选知识页。
        </p>
        <p v-if="recurrenceMatches?.length === 0" class="text-sm text-ink-400">
          暂无待确认的复发匹配
        </p>
        <div
          v-for="match in recurrenceMatches"
          :key="match.id"
          class="flex items-center justify-between gap-2 text-sm"
        >
          <Button size="sm"
            :to="{ name: 'wiki-detail', params: { slug: match.slug } }"
            class="break-words"
          >
            {{ match.title }}
          </Button>
          <Button
            size="sm"
            variant="outline"
            :disabled="writing"
            @click="
              change(() =>
                addWikiLink(pageId, { to_page_id: match.id, link_type: 'recurrence_of' }),
              )
            "
            >确认复发关联</Button
          >
        </div>
      </div>
      <div v-if="data?.links.length" class="space-y-2 border-t border-ink-700/60 pt-3">
        <h3 class="text-sm text-ink-300">建议关联</h3>
        <div
          v-for="link in data.links"
          :key="link.to_page_id"
          class="flex items-center justify-between gap-2 text-sm"
        >
          <Button size="sm"
            :to="{ name: 'wiki-detail', params: { slug: link.slug } }"
            class="min-w-0 break-words"
            >{{ link.title }} · {{ wikiLinkLabels[link.link_type] }}</Button>
          <Button
            size="sm"
            variant="outline"
            :disabled="writing"
            @click="change(() => addWikiLink(pageId, link))"
            >添加关联</Button
          >
        </div>
      </div>
      <form class="space-y-2" @submit.prevent="addManual">
        <label class="block text-xs text-ink-400"
          >关联知识页
          <Select v-model="targetId" aria-label="关联知识页" class="mt-1 w-full" :disabled="writing || isPending || !data?.pages?.length">
            <option value="">{{ isPending ? '正在加载 Wiki…' : data?.pages?.length ? '选择当前数据集的 Wiki' : '暂无可关联的 Wiki' }}</option>
            <option v-for="page in data?.pages" :key="page.id" :value="page.id">{{ page.title }}</option>
          </Select>
        </label>
        <Button type="submit" size="sm" variant="outline" :disabled="writing || !targetId"
          >关联所选 Wiki</Button
        >
      </form>
      <p v-if="actionError || error" role="alert" class="text-sm text-red-400">
        {{ actionError || error?.message }}
      </p>
    </template>
  </Card>
</template>
