<script setup lang="ts">
import { useResizeObserver } from '@vueuse/core'
import { ChevronRight, Layers3, Plus } from 'lucide-vue-next'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useRoute } from 'vue-router'

import { getWikiForCard } from '@/api/wiki'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import DatasetPicker from '@/components/DatasetPicker.vue'
import ProblemAiAssist from '@/components/problems/ProblemAiAssist.vue'
import ProblemAlertCard from '@/components/problems/ProblemAlertCard.vue'
import ProblemCardList from '@/components/problems/ProblemCardList.vue'
import ProblemCommentPanel from '@/components/problems/ProblemCommentPanel.vue'
import ProblemDetailPanel from '@/components/problems/ProblemDetailPanel.vue'
import ProblemWikiPanel from '@/components/problems/ProblemWikiPanel.vue'
import type { ProblemUpdatePayload } from '@/components/problems/types'
import { Button, Card, EmptyState, Input, PageHeader } from '@/components/ui'
import WorkflowPanel from '@/components/WorkflowPanel.vue'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets } from '@/composables/useData'
import { useProblems } from '@/composables/useProblems'
import { useWorkflow } from '@/composables/useWorkflow'

const { datasetId, setDatasetId } = useCurrentDataset()
const { data: datasets } = useDatasets()
const { active: workflowActive } = useWorkflow(datasetId)
const route = useRoute()

const showAuxiliary = ref(false)
const aiAssistBusy = ref(false)
const aiAssistRef = ref<InstanceType<typeof ProblemAiAssist> | null>(null)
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
} = useProblems(datasetId, workflowActive, commentPanelRef)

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
    <EmptyState v-if="!datasetId" class="mt-8" title="选择数据集" desc="导入评论后可整理问题卡片">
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
      <div class="mt-5 flex flex-wrap items-center gap-2">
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
        <div
          v-if="canHandle"
          class="flex h-12 w-full min-w-0 items-center gap-2 overflow-x-auto [scrollbar-width:thin] sm:w-auto sm:flex-1"
        >
          <button
            type="button"
            class="flex h-9 shrink-0 items-center gap-1 rounded px-1 text-sm text-ink-400 hover:text-ink-100 focus-visible:outline-2 focus-visible:outline-accent-500"
            :aria-expanded="showAuxiliary"
            aria-controls="problem-auxiliary"
            @click="showAuxiliary = !showAuxiliary"
          >
            <ChevronRight :size="14" :class="{ 'rotate-90': showAuxiliary }" />辅助操作
          </button>
          <div
            v-show="showAuxiliary"
            id="problem-auxiliary"
            class="flex shrink-0 items-center gap-2 whitespace-nowrap"
          >
            <Button
              size="sm"
              variant="outline"
              :disabled="!assistInputsReady || interactionBusy || aiAssistBusy"
              @click="aiAssistRef?.startAssist()"
            >
              AI 整理
            </Button>
            <span class="text-xs text-ink-500">归类与合并建议需分别确认后写入</span>
          </div>
        </div>
      </div>
      <section id="workflow-task" ref="workflowSection" aria-label="分析任务" class="scroll-mt-4">
        <WorkflowPanel :dataset-id="datasetId" />
      </section>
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
