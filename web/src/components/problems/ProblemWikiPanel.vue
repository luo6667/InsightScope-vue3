<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, onBeforeUnmount, ref } from 'vue'
import { useRouter } from 'vue-router'

import { queryKeys } from '@/api/queryKeys'
import { generateWiki, getWikiForCard, wikiGenerationInterval } from '@/api/wiki'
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
const { data, error } = useQuery({
  queryKey: computed(() => queryKeys.wikiCard(props.cardId)),
  queryFn: () => getWikiForCard(props.cardId),
  refetchInterval: (query) => wikiGenerationInterval(query.state.data?.page),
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
    await client.invalidateQueries({ queryKey: queryKeys.wikiCard(id) })
    await client.invalidateQueries({ queryKey: queryKeys.wikiListAll() })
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
const canGenerate = computed(() => props.canHandle && props.resolved && page.value === null && !busy.value && !props.disabled)
defineExpose({ generate, canGenerate })
</script>

<template>
  <p v-if="error || generationError" role="alert" class="mt-3 text-xs text-red-400">
    {{ generationError || error?.message }}
  </p>
</template>
