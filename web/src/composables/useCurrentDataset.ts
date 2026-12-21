import type { ComputedRef } from 'vue'
import { computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

import { useDatasets } from '@/composables/useData'
import { useWorkspaceStore } from '@/stores/workspace'

/**
 * 📘 composables/useCurrentDataset.ts —— 取代旧 hooks/useCurrentDataset.ts
 *
 * 统一的「当前数据集」选择状态：
 * - URL `?dataset=` 优先（从数据集页跳转带参）；
 * - 否则用全局 store（跨页面保持）；
 * - 选择器变更时同步 URL + store（保留其他查询参数）。
 *
 * Vue 版对应关系：useSearchParams() → route.query，useRouter() → vue-router，
 * router.replace(...) 的 `{ scroll: false }` 由 router/index.ts 的 scrollBehavior
 * （to.path === from.path 时不滚动）统一处理。
 */
export function useCurrentDataset({ keepHistory = false, resetPage = false } = {}): {
  datasetId: ComputedRef<string>
  setDatasetId: (id: string) => void
} {
  const route = useRoute()
  const router = useRouter()
  const store = useWorkspaceStore()
  const { data: allowedDatasets } = useDatasets()

  const urlDs = computed(() => {
    const raw = route.query.dataset
    return typeof raw === 'string' ? raw : undefined
  })
  const datasetId = computed(() => {
    const id = keepHistory ? (urlDs.value ?? store.datasetId) : (urlDs.value || store.datasetId)
    if (keepHistory && allowedDatasets.value && !allowedDatasets.value.some((row) => row.id === id)) {
      return ''
    }
    return id
  })

  // URL 带参（跳转）时同步进 store
  watch(
    keepHistory ? datasetId : urlDs,
    (value) => {
      if (value !== undefined && (keepHistory || value) && value !== store.datasetId) {
        store.setDatasetId(value)
      }
    },
    { immediate: true },
  )

  const setDatasetId = async (id: string) => {
    const query = { ...route.query }
    const hash = route.hash
    if (keepHistory) {
      // 先记录通过工作区恢复的选择，避免返回时读到后来选中的数据集。
      if (urlDs.value === undefined) {
        const failure = await router.replace({ query: { ...query, dataset: datasetId.value }, hash })
        if (failure) return
      }
      await router.push({ query: { ...query, dataset: id }, hash })
      return
    }

    store.setDatasetId(id)
    if (id) query.dataset = id
    else delete query.dataset
    if (resetPage) delete query.page
    await router.replace({ query, hash })
  }

  watch(
    allowedDatasets,
    (rows) => {
      if (!keepHistory && rows && datasetId.value && !rows.some((row) => row.id === datasetId.value))
        void setDatasetId('')
    },
    { immediate: true },
  )

  return { datasetId, setDatasetId }
}
