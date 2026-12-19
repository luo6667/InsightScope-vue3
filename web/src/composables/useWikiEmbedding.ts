import { useQuery } from '@tanstack/vue-query'
import { computed } from 'vue'

import { getWikiEmbeddingProvider } from '@/api/wiki'
import { useSettingsStore } from '@/stores/settings'

export function useWikiEmbedding() {
  const settings = useSettingsStore()
  const { data, isPending } = useQuery({
    queryKey: ['wiki-embedding-provider'],
    queryFn: getWikiEmbeddingProvider,
    staleTime: 30_000,
    retry: false,
  })
  const localModel = computed(() => data.value?.localModel || '')
  const ready = computed(
    () => !!(localModel.value || (settings.apiKey.trim() && settings.embeddingModel.trim())),
  )
  function config() {
    if (localModel.value) return undefined
    return { apiKey: settings.apiKey, baseUrl: settings.baseUrl, model: settings.embeddingModel }
  }
  return { localModel, ready, isPending, config }
}
