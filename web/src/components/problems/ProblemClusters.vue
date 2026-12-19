<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

import type { ProblemCluster } from '@/api/problemClusters'
import { confirmProblemCluster, previewProblemClusters } from '@/api/problemClusters'
import { Button, Card, Input } from '@/components/ui'
import { useWikiEmbedding } from '@/composables/useWikiEmbedding'
import { errMsg } from '@/lib/errors'

const props = defineProps<{
  datasetId: string
  blocked: boolean
  onRefresh: () => Promise<void>
}>()
defineEmits<{ close: [] }>()
const embeddings = useWikiEmbedding()
const heading = ref<HTMLHeadingElement>()
onMounted(() => heading.value?.focus())
const previewing = ref(false)
const saving = ref('')
const busy = computed(() => previewing.value || !!saving.value)
const scanned = ref<number>()
const limited = ref(false)
const error = ref('')
const clusters = ref<(ProblemCluster & { problemId?: string; error?: string })[]>([])
let request: AbortController | undefined
let mounted = true
onBeforeUnmount(() => {
  mounted = false
  request?.abort()
})

async function preview() {
  if (!embeddings.ready.value || busy.value || props.blocked) return
  request = new AbortController()
  previewing.value = true
  error.value = ''
  try {
    const response = await previewProblemClusters(props.datasetId, embeddings.config(), request.signal)
    clusters.value = response.clusters
    scanned.value = response.scanned
    limited.value = response.limited
  } catch (e) {
    if (mounted) error.value = errMsg(e)
  } finally {
    previewing.value = false
  }
}

async function confirm(cluster: (typeof clusters.value)[number]) {
  const title = cluster.title.trim()
  if (!title || cluster.problemId || busy.value || props.blocked) return
  saving.value = cluster.comments[0]!.id
  cluster.error = ''
  try {
    const { problemId } = await confirmProblemCluster(props.datasetId, title, cluster.comments.map(({ id }) => id))
    if (!mounted) return
    cluster.problemId = problemId
    try {
      await props.onRefresh()
    } catch {
      cluster.error = '工单已写入，列表刷新失败。可直接打开工单。'
    }
  } catch (e) {
    cluster.error = errMsg(e)
  } finally {
    saving.value = ''
  }
}

</script>

<template>
  <Card role="region" class="mt-4 p-4 sm:p-5" aria-labelledby="problem-clusters-title">
    <div class="flex items-start justify-between gap-2">
      <div>
        <h2 id="problem-clusters-title" ref="heading" tabindex="-1" class="text-base font-semibold">语义聚类与工单</h2>
        <p class="mt-1 text-sm text-ink-300">按语义分组本数据集中最近 100 条已分析但未归类的负面评论。确认分组后，系统将整组关联到问题卡片，同名卡片会被复用。</p>
      </div>
      <Button size="sm" variant="ghost" :disabled="busy" @click="$emit('close')">收起</Button>
    </div>
    <div class="mt-4 flex flex-wrap items-center gap-3">
      <Button
        size="sm"
        :disabled="blocked || !embeddings.ready.value || busy"
        @click="preview"
      >
        {{ previewing ? '正在聚类…' : scanned === undefined ? '开始聚类' : '重新聚类' }}
      </Button>
      <p v-if="embeddings.isPending.value" role="status" class="text-xs text-ink-400">正在检查向量服务…</p>
      <p v-else-if="!embeddings.ready.value" class="text-xs text-amber-600 dark:text-amber-400">
        请启用本地向量服务，或在<RouterLink to="/settings" class="underline">模型设置</RouterLink>配置支持 Embeddings 的服务。
      </p>
      <p v-if="blocked" role="status" class="text-xs text-ink-400">请等待当前问题处理操作结束。</p>
      <p v-else-if="scanned !== undefined" role="status" class="text-xs text-ink-400">
        已检查 {{ scanned }} 条，共 {{ clusters.length }} 组<span v-if="limited">，本次仅检查最近 100 条</span>
      </p>
    </div>
    <p v-if="error" role="alert" class="mt-3 text-sm text-red-500">{{ error }}</p>
    <p v-if="scanned !== undefined && !clusters.length" class="mt-4 text-sm text-ink-400">暂无可建单的相似评论组。</p>
    <ol v-if="clusters.length" class="mt-4 grid gap-3">
      <li v-for="(cluster, index) in clusters" :key="cluster.comments[0]!.id" class="min-w-0 rounded-lg border border-ink-700 p-3">
        <label :for="`cluster-title-${index}`" class="text-sm font-medium">工单标题 · {{ cluster.comments.length }} 条评论</label>
        <Input :id="`cluster-title-${index}`" v-model="cluster.title" class="mt-1" maxlength="200" :disabled="busy || !!cluster.problemId" />
        <ul class="my-3 grid max-h-52 gap-2 overflow-auto text-sm">
          <li v-for="comment in cluster.comments" :key="comment.id" class="rounded-md bg-ink-800/50 p-2">
            <p class="break-words text-ink-300">{{ comment.content }}</p>
            <RouterLink
              :to="{ name: 'data', query: { dataset: datasetId, tab: 'comments', comment: comment.id } }"
              class="text-xs text-accent-500 underline"
              target="_blank"
              rel="noopener"
            >查看原评论 #{{ comment.id }}（新标签页）</RouterLink>
          </li>
        </ul>
        <RouterLink v-if="cluster.problemId" :to="{ name: 'problems', query: { dataset: datasetId, problem: cluster.problemId } }" class="text-sm text-accent-500 underline">
          打开工单 #{{ cluster.problemId }}
        </RouterLink>
        <Button v-else size="sm" variant="primary" :disabled="blocked || busy || !cluster.title.trim()" @click="confirm(cluster)">
          {{ saving === cluster.comments[0]!.id ? '正在写入…' : '确认建单' }}
        </Button>
        <p v-if="cluster.error" role="alert" class="mt-2 text-sm text-red-500">{{ cluster.error }}</p>
      </li>
    </ol>
  </Card>
</template>
