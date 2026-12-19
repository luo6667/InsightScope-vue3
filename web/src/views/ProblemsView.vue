<script setup lang="ts">
import { onClickOutside, useResizeObserver } from '@vueuse/core'
import { ChevronDown, Layers3, Plus } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import type { LocationQueryRaw } from 'vue-router'
import { useRoute } from 'vue-router'

import { getWikiForCard } from '@/api/wiki'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import DatasetPicker from '@/components/DatasetPicker.vue'
import ProblemAiAssist from '@/components/problems/ProblemAiAssist.vue'
import ProblemAlertCard from '@/components/problems/ProblemAlertCard.vue'
import ProblemCardList from '@/components/problems/ProblemCardList.vue'
import ProblemClusters from '@/components/problems/ProblemClusters.vue'
import ProblemCommentPanel from '@/components/problems/ProblemCommentPanel.vue'
import ProblemDetailPanel from '@/components/problems/ProblemDetailPanel.vue'
import ProblemQualityPanel from '@/components/problems/ProblemQualityPanel.vue'
import ProblemWikiPanel from '@/components/problems/ProblemWikiPanel.vue'
import type { ProblemUpdatePayload } from '@/components/problems/types'
import { Button, Card, EmptyState, Input, PageHeader } from '@/components/ui'
import WorkflowPanel from '@/components/WorkflowPanel.vue'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets } from '@/composables/useData'
import { useProblems } from '@/composables/useProblems'
import { useWorkflow } from '@/composables/useWorkflow'
import { analysisRunSchema, firstError } from '@/lib/validation'
import { useSettingsStore } from '@/stores/settings'

const { datasetId, setDatasetId } = useCurrentDataset()
const { data: datasets } = useDatasets()
const route = useRoute()
const qualityActive = computed(() => route.query.tab === 'quality')
const cardsDatasetId = computed(() => qualityActive.value ? '' : datasetId.value)
const canViewQuality = computed(() => datasets.value?.some(
  (row) => row.id === datasetId.value && row.permissions?.includes('view'),
))
const { active: workflowActive } = useWorkflow(cardsDatasetId)

function tabLink(quality: boolean) {
  const query: LocationQueryRaw = { ...route.query }
  if (query.dataset === undefined && datasetId.value) query.dataset = datasetId.value
  if (quality) query.tab = 'quality'
  else delete query.tab
  return { name: 'problems', query, hash: route.hash }
}

const showAi = ref(false)
const aiMenu = ref<HTMLElement | null>(null)
const settings = useSettingsStore()
const modelError = computed(() => {
  const parsed = analysisRunSchema.safeParse(settings.$state)
  return parsed.success ? '' : firstError(parsed.error)
})
const workflow = ref<InstanceType<typeof WorkflowPanel> | null>(null)
const problemDetail = ref<InstanceType<typeof ProblemDetailPanel> | null>(null)
const aiAssistBusy = ref(false)
const aiAssistRef = ref<InstanceType<typeof ProblemAiAssist> | null>(null)
const showClusters = ref(false)
const aiMenuButton = ref<HTMLButtonElement | null>(null)
const cardListRef = ref<InstanceType<typeof ProblemCardList> | null>(null)
const workflowSection = ref<HTMLElement | null>(null)
const wikiPanelRef = ref<InstanceType<typeof ProblemWikiPanel> | null>(null)
const wikiConfirmation = ref('')
const commentPanelRef = ref<InstanceType<typeof ProblemCommentPanel> | null>(null)

const canHandle = computed(
  () =>
    datasets.value
      ?.find((row) => row.id === datasetId.value)
      ?.permissions?.includes('manage_problems') ?? false,
)
const canAnalyze = computed(() => datasets.value?.find((row) => row.id === datasetId.value)?.permissions?.includes('run_analysis'))
const isSynthetic = computed(
  () => datasets.value?.find((row) => row.id === datasetId.value)?.type === 'synthetic',
)
watch(
  datasets,
  (rows) => {
    if (rows && datasetId.value && !rows.some((row) => row.id === datasetId.value)) setDatasetId('')
  },
  { immediate: true },
)

const {
  error,
  interactionBusy,
  category,
  praise,
  selectedComments,
  cards,
  selectedId,
  detail,
  detailFormVersion,
  detailPage,
  unassigned,
  unassignedTotal,
  unassignedPage,
  assistInputsReady,
  activeTab,
  alertContext,
  newTitle,
  members,
  refreshAll,
  addCard,
  switchCategory,
  moveComment,
  saveCard,
  dismissRecurrence,
  assign,
  unassign,
  batchComments,
  selectCard,
  handleMerged,
} = useProblems(cardsDatasetId, workflowActive, commentPanelRef)

const aiActions = computed(() => [
  {
    label: '一键自动分析',
    description: workflow.value?.canRun ? '批量分析未归类评论，自动归类并生成报告。' : '需要分析、问题处理和报告生成权限。',
    disabled: !workflow.value?.canStart,
    run: () => workflow.value?.start(),
  },
  {
    label: 'AI 整理',
    description: '生成归类与合并建议，确认后写入。',
    disabled: !assistInputsReady.value || interactionBusy.value || aiAssistBusy.value,
    run: () => aiAssistRef.value?.startAssist(),
  },
  {
    label: '语义聚类与工单',
    description: '按语义分组待归类负面评论，确认后生成工单。',
    embedding: true,
    disabled: interactionBusy.value || aiAssistBusy.value || workflowActive.value,
    run: () => { showClusters.value = true },
  },
  {
    label: '生成 AI 研判草稿',
    description: selectedId.value ? '依据关联评论拟写研判，核对后可追加到备注。' : '先选择有关联评论的问题卡片。',
    disabled: !problemDetail.value?.canGenerateTriage(),
    run: () => problemDetail.value?.generateTriage(),
  },
  {
    label: '生成 Wiki 草稿',
    description: detail.value?.problem.status === 'resolved' ? '根据处理记录生成待审核知识页。' : '选择已解决的问题后可生成待审核草稿。',
    disabled: !wikiPanelRef.value?.canGenerate,
    run: () => wikiPanelRef.value?.generate(),
  },
])
onClickOutside(aiMenu, () => { showAi.value = false })
watch([datasetId, qualityActive, canHandle], () => {
  showAi.value = false
  showClusters.value = false
})

function closeClusters() {
  showClusters.value = false
  aiMenuButton.value?.focus()
}

function runAi(action: (typeof aiActions.value)[number]) {
  if ((!action.embedding && modelError.value) || action.disabled) return
  showAi.value = false
  void action.run()
}

let active = true
onBeforeUnmount(() => { active = false })
watch([datasetId, selectedId, canHandle], () => { wikiConfirmation.value = '' })

async function saveProblem(payload: ProblemUpdatePayload) {
  const id = selectedId.value
  const dataset = datasetId.value
  const closed = payload.status === 'resolved' && detail.value?.problem.status !== 'resolved'
  if (!await saveCard(payload) || !closed || !id || !canHandle.value) return
  try {
    const { page } = await getWikiForCard(id)
    if (active && page === null && selectedId.value === id && datasetId.value === dataset) wikiConfirmation.value = id
  } catch {
    // The card is already saved. Wiki remains independently available in its panel.
  }
}

function confirmWiki() {
  const id = wikiConfirmation.value
  wikiConfirmation.value = ''
  if (selectedId.value === id) void wikiPanelRef.value?.generate()
}

watch(
  [datasetId, datasets, canHandle, isSynthetic, workflowActive, alertContext, error],
  () => cardListRef.value?.updateListPanelHeight(),
  { flush: 'post' },
)
useResizeObserver(workflowSection, () => cardListRef.value?.updateListPanelHeight())
watch([() => route.hash, workflowSection], ([hash, section]) => {
  if (hash === '#workflow-task') section?.scrollIntoView()
}, { flush: 'post' })
</script>

<template>
  <div class="mx-auto max-w-6xl px-6 py-8">
    <PageHeader title="问题处理" desc="把相似反馈整理成问题，核对原文并记录处理进展">
      <template #extra>
        <DatasetPicker
          :datasets="datasets"
          :dataset-id="datasetId"
          :on-change="setDatasetId"
          :show-count="false"
        />
      </template>
    </PageHeader>
    <nav aria-label="问题处理标签" class="mt-4 flex gap-2 border-b border-ink-800">
      <RouterLink
        v-for="tab in [{ label: '问题卡片', quality: false }, { label: '归类评估', quality: true }]"
        :key="tab.label"
        v-slot="{ href, navigate }"
        :to="tabLink(tab.quality)"
        custom
      >
        <a
          :href="href"
          :aria-current="qualityActive === tab.quality ? 'page' : undefined"
          class="border-b-2 px-4 py-2 text-sm font-medium"
          :class="qualityActive === tab.quality ? 'border-accent-500 text-accent-600 dark:text-accent-400' : 'border-transparent text-ink-400 hover:text-ink-100'"
          @click="navigate"
          >{{ tab.label }}</a
        >
      </RouterLink>
    </nav>
    <template v-if="qualityActive">
      <ProblemQualityPanel v-if="canViewQuality" :dataset-id="datasetId" />
      <EmptyState v-else-if="datasets" class="mt-8" title="选择有查看权限的数据集" />
    </template>
    <EmptyState v-else-if="!datasetId" class="mt-8" title="选择数据集" desc="导入评论后可整理问题卡片">
      <template #icon><Layers3 :size="26" /></template>
      <template #action>
        <RouterLink
          to="/data?tab=import"
          class="rounded-lg bg-accent-500 px-4 py-2 text-sm font-medium text-ink-950"
          >导入第一批反馈</RouterLink
        >
      </template>
    </EmptyState>
    <template v-else>
      <div
        v-if="isSynthetic"
        class="mt-4 rounded-lg border border-amber-800/60 bg-amber-500/5 p-3 text-xs text-amber-300"
      >
        当前为合成演示数据。评论、处理时间线和改善幅度均为程序生成，不代表真实业务效果。
      </div>
      <div v-if="error" class="mt-4 rounded-lg border border-red-800 p-3 text-sm text-red-300">
        {{ error }}
      </div>
      <ProblemAlertCard
        v-if="alertContext"
        :alert-context="alertContext"
        :dataset-id="datasetId"
        :selected-id="selectedId"
        :can-handle="canHandle"
        :interaction-busy="interactionBusy"
        @assign="assign"
      />
      <p v-if="(canHandle || canAnalyze) && modelError" role="status" class="mt-3 text-xs text-amber-600 dark:text-amber-400">
        {{ modelError }}。<RouterLink to="/settings" class="underline">前往模型设置</RouterLink>
      </p>
      <div class="relative mt-5 flex flex-wrap items-center gap-2">
        <Input
          v-model="newTitle"
          class="max-w-xs"
          placeholder="新问题名称，如 登录后闪退"
          @keyup.enter="addCard"
        />
        <Button
          v-if="canHandle"
          size="sm"
          :disabled="interactionBusy || !newTitle.trim()"
          @click="addCard"
          ><Plus :size="14" />创建问题</Button
        >
        <div v-if="canHandle" ref="aiMenu" @keydown.esc="showAi = false">
          <button
            ref="aiMenuButton"
            type="button"
            class="flex h-8 items-center gap-1 rounded-lg border border-ink-700 px-3 text-sm text-ink-100 focus-visible:outline-2 focus-visible:outline-accent-500"
            :aria-expanded="showAi"
            aria-controls="problem-ai-actions"
            @click="showAi = !showAi"
          >
            AI <ChevronDown :size="14" />
          </button>
          <div
            v-show="showAi"
            id="problem-ai-actions"
            class="absolute left-0 top-full z-30 mt-2 w-full max-w-xs space-y-1 rounded-xl border border-ink-700 bg-ink-900 p-2 shadow-xl"
            @keydown.esc.stop="showAi = false"
          >
            <button
              v-for="(action, index) in aiActions"
              :key="action.label"
              type="button"
              :aria-label="action.label"
              :aria-describedby="`ai-action-desc-${index}`"
              :disabled="(!action.embedding && !!modelError) || action.disabled"
              class="w-full rounded-lg px-2.5 py-2 text-left hover:bg-ink-800 disabled:opacity-50"
              @click="runAi(action)"
            >
              <span class="block text-sm text-ink-100">{{ action.label }}</span>
              <span :id="`ai-action-desc-${index}`" class="mt-0.5 block text-xs text-ink-300">{{ action.description }}</span>
            </button>
          </div>
        </div>
      </div>
      <section id="workflow-task" ref="workflowSection" aria-label="分析任务" class="scroll-mt-4">
        <WorkflowPanel ref="workflow" :dataset-id="datasetId" external-start />
      </section>
      <ProblemClusters
        v-if="canHandle && showClusters"
        :dataset-id="datasetId"
        :blocked="interactionBusy || aiAssistBusy || workflowActive"
        :on-refresh="() => refreshAll(false)"
        @close="closeClusters"
      />
      <ProblemAiAssist
        ref="aiAssistRef"
        :dataset-id="datasetId"
        :cards="cards"
        :unassigned="unassigned"
        :assist-inputs-ready="assistInputsReady"
        :interaction-busy="interactionBusy"
        :workflow-active="workflowActive"
        :can-handle="canHandle"
        :on-refresh="() => refreshAll(false)"
        @update:busy="aiAssistBusy = $event"
        @merged="handleMerged"
      />
      <div class="mt-4 grid gap-4 lg:grid-cols-[290px_minmax(0,1fr)]">
        <ProblemCardList
          ref="cardListRef"
          :category="category"
          :cards="cards"
          :praise="praise"
          :selected-id="selectedId"
          :members="members"
          @switch-category="switchCategory"
          @select-card="selectCard"
        />
        <div class="space-y-4">
          <Card class="p-5 lg:min-h-[470px]">
            <ProblemDetailPanel
              v-if="detail && category === 'problem'"
              ref="problemDetail"
              :dataset-id="datasetId"
              :selected-id="selectedId"
              :detail="detail"
              :form-version="detailFormVersion"
              :members="members"
              :can-handle="canHandle"
              :workflow-active="workflowActive"
              :interaction-busy="interactionBusy"
              @save="saveProblem"
              @dismiss-recurrence="dismissRecurrence"
            />
            <ProblemWikiPanel
              v-if="detail && category === 'problem' && detail.problem.id === selectedId"
              :key="selectedId"
              ref="wikiPanelRef"
              :card-id="selectedId"
              :resolved="detail.problem.status === 'resolved'"
              :can-handle="canHandle"
              :disabled="interactionBusy || workflowActive"
            />
            <ProblemCommentPanel
              ref="commentPanelRef"
              v-model:active-tab="activeTab"
              v-model:detail-page="detailPage"
              v-model:unassigned-page="unassignedPage"
              v-model:selected-comments="selectedComments"
              :dataset-id="datasetId"
              :category="category"
              :selected-id="selectedId"
              :detail="detail"
              :cards="cards"
              :unassigned="unassigned"
              :unassigned-total="unassignedTotal"
              :members="members"
              :can-handle="canHandle"
              :interaction-busy="interactionBusy"
              @assign="assign"
              @unassign="unassign"
              @move-comment="moveComment"
              @batch="batchComments"
            />
          </Card>
        </div>
      </div>
      <ConfirmationDialog
        v-if="wikiConfirmation"
        title="生成 Wiki 草稿？"
        message="问题已保存为已解决。确认后，模型将根据处理记录和代表反馈生成草稿，由你审核后发布。"
        confirm-label="生成草稿"
        :on-confirm="confirmWiki"
        :on-cancel="() => { wikiConfirmation = '' }"
      />
    </template>
  </div>
</template>
