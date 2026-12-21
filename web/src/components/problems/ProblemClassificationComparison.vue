<script setup lang="ts">
import { useQuery } from '@tanstack/vue-query'
import { computed, onUnmounted, ref, watch } from 'vue'

import { compareClassifications, type ClassificationComparison, type ComparisonArm, listComparisonWiki } from '@/api/classificationComparison'
import { queryKeys } from '@/api/queryKeys'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import { Button, Card, Select } from '@/components/ui'
import { errMsg } from '@/lib/errors'
import { analysisRunSchema, firstError } from '@/lib/validation'
import { useSettingsStore } from '@/stores/settings'

const props = defineProps<{ datasetId: string }>()
const settings = useSettingsStore()
const model = computed(() => analysisRunSchema.safeParse(settings.$state))
const confirming = ref(false)
const busy = ref(false)
const progress = ref('')
const error = ref('')
const result = ref<ClassificationComparison>()
const wikiId = ref('')
const { data: wikiOptions, error: wikiError, isPending: wikiPending } = useQuery({
  queryKey: computed(() => queryKeys.wikiList({ datasetId: props.datasetId, comparison: true })),
  queryFn: () => listComparisonWiki(props.datasetId),
})
const selectedWiki = computed(() => wikiOptions.value?.pages.find((page) => page.id === wikiId.value))
let controller: AbortController | undefined

function cancel() {
  controller?.abort()
  controller = undefined
  busy.value = false
}

watch(() => props.datasetId, () => {
  cancel()
  wikiId.value = ''
  confirming.value = false
  result.value = undefined
  error.value = ''
})
watch(wikiId, () => {
  result.value = undefined
  error.value = ''
})
onUnmounted(cancel)

async function run() {
  confirming.value = false
  const config = model.value
  if (busy.value || !config.success || (wikiId.value && !selectedWiki.value)) return
  const request = new AbortController()
  controller = request
  busy.value = true
  progress.value = '正在抽取人工已评估样本…'
  result.value = undefined
  error.value = ''
  try {
    const report = await compareClassifications(props.datasetId, config.data, (completed, total) => {
      if (!request.signal.aborted) progress.value = `已完成 ${completed} / ${total} 次模型请求`
    }, request.signal, wikiId.value)
    if (!request.signal.aborted) result.value = report
  } catch (cause) {
    if (!request.signal.aborted) error.value = errMsg(cause)
  } finally {
    if (controller === request) {
      controller = undefined
      busy.value = false
    }
  }
}

function formatTokens(arm: ComparisonArm, key: keyof ComparisonArm['usage']) {
  if (!arm.usageRequests) return '未返回'
  const value = arm.usage[key].toLocaleString()
  return arm.usageRequests < arm.requests ? `${value}（${arm.usageRequests}/${arm.requests} 次返回）` : value
}

const rows = computed(() => {
  const report = result.value
  if (!report) return []
  const accuracy = (arm: ComparisonArm) => `${(100 * arm.correct / report.sampleSize).toFixed(1)}%（${arm.correct}/${report.sampleSize}）`
  const metrics: [string, (arm: ComparisonArm) => string][] = [
    ['归类耗时', (arm: ComparisonArm) => `${(arm.elapsedMs / 1000).toFixed(2)} 秒`],
    ['输入 Token', (arm: ComparisonArm) => formatTokens(arm, 'prompt_tokens')],
    ['输出 Token', (arm: ComparisonArm) => formatTokens(arm, 'completion_tokens')],
    ['总 Token', (arm: ComparisonArm) => formatTokens(arm, 'total_tokens')],
    ['归类准确率', accuracy],
    ['有效预测', (arm: ComparisonArm) => `${arm.valid} / ${report.sampleSize}`],
    ['模型请求', (arm: ComparisonArm) => `${arm.requests} 次，失败 ${arm.failedRequests} 次`],
  ]
  return metrics.map(([label, value]) => ({ label, baseline: value(report.baseline), enhanced: value(report.enhanced) }))
})
</script>

<template>
  <Card class="p-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0">
        <h3 class="text-sm font-medium text-ink-100">归类效果对照</h3>
        <p class="mt-1 text-xs text-ink-400">用当前模型比较当前数据集的同批人工已评估评论，在加参考前后的表现。</p>
      </div>
      <Button v-if="busy" size="sm" @click="cancel">取消对照</Button>
      <Button v-else size="sm" :disabled="!model.success || (!!wikiId && !selectedWiki)" @click="confirming = true">运行真实对照</Button>
    </div>
    <label class="mt-3 block max-w-lg text-xs text-ink-400">
      参考 Wiki
      <Select v-model="wikiId" aria-label="参考 Wiki" class="mt-1" :disabled="busy || wikiPending || confirming">
        <option value="">自动匹配相关参考</option>
        <option v-for="page in wikiOptions?.pages" :key="page.id" :value="page.id">{{ page.title }}</option>
      </Select>
    </label>
    <p v-if="wikiError" class="mt-2 text-xs text-red-600 dark:text-red-400">{{ wikiError.message }}</p>
    <p v-else-if="wikiOptions && !wikiOptions.pages.length" class="mt-2 text-xs text-ink-400">当前数据集暂无可选的已发布 Wiki。</p>
    <p v-else-if="selectedWiki" class="mt-2 text-xs text-ink-400">
      优先抽取问题卡片里人工核对过的评论，也可使用人工判定为同一问题的评论。至少需要 2 条不同评论。
    </p>
    <p v-if="!model.success" class="mt-2 text-xs text-ink-400">{{ firstError(model.error) }}</p>
    <p v-if="busy" role="status" class="mt-3 text-sm text-ink-400">{{ progress }}</p>
    <p v-if="error" role="alert" class="mt-3 text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    <div v-if="result" class="mt-4">
      <p class="mb-2 text-xs text-ink-400">
        同批 {{ result.sampleSize }} 条评论 · {{ result.enrichedBatches }} 批用到了参考资料
      </p>
      <p v-if="result.alternateSample" class="mb-2 text-xs text-ink-400">
        首组样本没有匹配到参考资料，本次两组使用同一批备用样本。
      </p>
      <p v-if="result.wikiTitle" class="mb-2 text-xs text-ink-400">本次参考 Wiki：{{ result.wikiTitle }}</p>
      <table class="w-full table-fixed text-left text-xs">
        <thead>
          <tr class="border-b border-ink-800 text-ink-400">
            <th scope="col" class="py-2 pr-2 font-medium">指标</th>
            <th scope="col" class="py-2 pr-2 font-medium">原有归类</th>
            <th scope="col" class="py-2 font-medium">加入参考</th>
          </tr>
        </thead>
        <tbody class="divide-y divide-ink-800 tabular-nums">
          <tr v-for="row in rows" :key="row.label">
            <th scope="row" class="py-2 pr-2 font-medium text-ink-400">{{ row.label }}</th>
            <td class="wrap-anywhere py-2 pr-2">{{ row.baseline }}</td>
            <td class="wrap-anywhere py-2">{{ row.enhanced }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <ConfirmationDialog
      v-if="confirming"
      title="运行真实归类对照？"
      :message="`将使用当前模型 ${settings.model}，${selectedWiki ? `优先从「${selectedWiki.title}」对应的问题卡片` : '从当前数据集'}抽取最多 20 条人工已评估评论。两组使用同一批评论，合计最多 8 次模型请求。\n对照会消耗 API 用量，结果仅展示在当前页面。`"
      confirm-label="开始对照"
      :on-confirm="run"
      :on-cancel="() => { confirming = false }"
    />
  </Card>
</template>
