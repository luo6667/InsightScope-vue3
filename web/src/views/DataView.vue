<script setup lang="ts">
import { computed } from 'vue'
import type { LocationQueryRaw } from 'vue-router'
import { useRoute } from 'vue-router'

import DatasetComments from '@/components/data/DatasetComments.vue'
import DatasetImport from '@/components/data/DatasetImport.vue'
import DatasetOverview from '@/components/data/DatasetOverview.vue'
import DatasetPicker from '@/components/DatasetPicker.vue'
import { Button, EmptyState, PageHeader } from '@/components/ui'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets } from '@/composables/useData'
import { getCurrentUser } from '@/lib/auth'

const route = useRoute()
const { data: datasets, isPending, error } = useDatasets()
const { datasetId, setDatasetId } = useCurrentDataset({ keepHistory: true })
const selectedId = computed(() => (datasets.value ? datasetId.value : ''))
const isAdmin = getCurrentUser()?.role === 'admin'
const canImport = computed(
  () => isAdmin || datasets.value?.some((d) => d.permissions?.includes('append_import')),
)

const tabs = [
  { id: 'overview', label: '概览' },
  { id: 'import', label: '导入' },
  { id: 'comments', label: '评论' },
] as const
type DataTab = (typeof tabs)[number]['id']

const activeTab = computed(() => tabs.find((tab) => tab.id === route.query.tab)?.id ?? 'overview')
const visibleTabs = computed(() => tabs.filter((tab) => tab.id !== 'import' || canImport.value))

function tabLink(tab: DataTab) {
  const query: LocationQueryRaw = { ...route.query, tab }
  if (query.dataset === undefined && selectedId.value) query.dataset = selectedId.value
  return { name: 'data', query, hash: route.hash }
}
</script>

<template>
  <div
    class="mx-auto max-w-6xl px-2 py-6 sm:px-6 sm:py-8"
    :class="{ 'flex h-full flex-col': activeTab === 'comments' }"
  >
    <PageHeader title="数据">
      <template #extra>
        <DatasetPicker :datasets="datasets" :dataset-id="selectedId" :on-change="setDatasetId" />
      </template>
    </PageHeader>

    <nav aria-label="数据标签" class="mt-4 flex shrink-0 gap-2 border-b border-ink-800">
      <RouterLink
        v-for="tab in visibleTabs"
        :key="tab.id"
        v-slot="{ href, navigate }"
        :to="tabLink(tab.id)"
        custom
      >
        <a
          :href="href"
          :aria-current="activeTab === tab.id ? 'page' : undefined"
          class="border-b-2 px-4 py-2 text-sm font-medium"
          :class="
            activeTab === tab.id
              ? 'border-accent-500 text-accent-600 dark:text-accent-400'
              : 'border-transparent text-ink-400 hover:text-ink-100'
          "
          @click="navigate"
          >{{ tab.label }}</a
        >
      </RouterLink>
    </nav>

    <div class="mt-6" :class="{ 'min-h-0 flex-1': activeTab === 'comments' }">
      <DatasetOverview v-if="activeTab === 'overview'" :dataset-id="selectedId">
        <template #import-action>
          <Button size="sm"
            v-if="isAdmin"
            :to="tabLink('import')"
            >去导入</Button>
        </template>
      </DatasetOverview>
      <KeepAlive>
        <DatasetImport v-if="activeTab === 'import' && canImport" :dataset-id="selectedId" />
      </KeepAlive>
      <EmptyState
        v-if="activeTab === 'import' && !canImport && !isPending"
        :title="error ? '数据集加载失败' : '当前账号没有导入权限'"
      />
      <DatasetComments v-if="activeTab === 'comments'" :dataset-id="selectedId" />
    </div>
  </div>
</template>
