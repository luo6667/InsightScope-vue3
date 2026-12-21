<script setup lang="ts">
import { onClickOutside } from '@vueuse/core'
import { ChevronDown, CircleCheck, Layers3, Pencil, Plus, Sparkles, Trash2, X } from 'lucide-vue-next'
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import type { LocationQueryRaw } from 'vue-router'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute } from 'vue-router'

import { getWikiForCard } from '@/api/wiki'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import DatasetPicker from '@/components/DatasetPicker.vue'
import ProblemAlertCard from '@/components/problems/ProblemAlertCard.vue'
import ProblemCardList from '@/components/problems/ProblemCardList.vue'
import ProblemClusters from '@/components/problems/ProblemClusters.vue'
import ProblemCommentPanel from '@/components/problems/ProblemCommentPanel.vue'
import ProblemDetailPanel from '@/components/problems/ProblemDetailPanel.vue'
import ProblemQualityPanel from '@/components/problems/ProblemQualityPanel.vue'
import ProblemWikiPanel from '@/components/problems/ProblemWikiPanel.vue'
import { memberName, problemPriorityLabels, problemStatusLabels, type ProblemTab, type ProblemUpdatePayload } from '@/components/problems/types'
import { Badge, Button, EmptyState, Input, PageHeader, Select } from '@/components/ui'
import WorkflowPanel from '@/components/WorkflowPanel.vue'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useDatasets } from '@/composables/useData'
import { useProblems } from '@/composables/useProblems'
import { useWorkflow } from '@/composables/useWorkflow'
import { getCurrentUser } from '@/lib/auth'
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
const showClusters = ref(false)
const aiMenuButton = ref<HTMLButtonElement | null>(null)
const workflowSection = ref<HTMLElement | null>(null)
const taskOpen = ref(false)
const showCreate = ref(false)
const createForm = ref<HTMLElement | null>(null)
const wikiPanelRef = ref<InstanceType<typeof ProblemWikiPanel> | null>(null)
const wikiConfirmation = ref('')
const deleteConfirmation = ref<{ id: string; title: string; commentCount: number } | null>(null)
const isAdmin = getCurrentUser()?.role === 'admin'
const commentPanelRef = ref<InstanceType<typeof ProblemCommentPanel> | null>(null)
const detailRegion = ref<HTMLElement | null>(null)
const editing = ref(false)
const showUnassigned = ref(false)
const discardDecision = ref<((allowed: boolean) => void) | null>(null)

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
  selectedComments,
  cards,
  selectedId,
  detail,
  detailFormVersion,
  detailPage,
  unassigned,
  unassignedTotal,
  unassignedPage,
  activeTab,
  alertContext,
  newTitle,
  members,
  refreshAll,
  addCard,
  saveCard,
  dismissRecurrence,
  assign,
  unassign,
  batchComments,
  selectCard,
  removeCard,
} = useProblems(cardsDatasetId, workflowActive, commentPanelRef)

const currentDetail = computed(() => detail.value?.problem.id === selectedId.value ? detail.value : null)
const currentCard = computed(() => currentDetail.value?.problem ?? cards.value.find(card => card.id === selectedId.value))
const detailTitle = computed(() => showUnassigned.value ? '未归类' : currentCard.value?.title ?? '问题详情')
const detailTab = computed<ProblemTab>({
  get: () => showUnassigned.value ? 'unassigned' : activeTab.value === 'history' ? 'history' : 'linked',
  set: value => { activeTab.value = value },
})

function confirmDiscard() {
  if (!editing.value || !problemDetail.value?.dirty) return Promise.resolve(true)
  if (discardDecision.value) return Promise.resolve(false)
  return new Promise<boolean>(resolve => { discardDecision.value = resolve })
}

async function resolveDiscard(allowed: boolean) {
  const resolve = discardDecision.value
  discardDecision.value = null
  if (allowed) {
    await nextTick()
    editing.value = false
  }
  resolve?.(allowed)
}

onBeforeRouteLeave(confirmDiscard)
onBeforeRouteUpdate((to, from) => {
  if (to.query.problem !== from.query.problem || to.query.dataset !== from.query.dataset || to.query.tab !== from.query.tab) {
    return confirmDiscard()
  }
  return true
})

async function openProblem(id: string) {
  if (interactionBusy.value && editing.value) return
  if (showUnassigned.value || selectedId.value !== id) {
    if (!await confirmDiscard()) return
    editing.value = false
    showUnassigned.value = false
    selectCard(id)
  }
  if (window.matchMedia('(max-width: 1023px)').matches) {
    await nextTick()
    detailRegion.value?.scrollIntoView({ block: 'start' })
  }
}

async function closeEditor() {
  if (!await confirmDiscard()) return
  editing.value = false
}

async function openCreate() {
  showCreate.value = !showCreate.value
  if (showCreate.value) {
    await nextTick()
    createForm.value?.querySelector('input')?.focus()
  }
}

async function createCard() {
  if (!await confirmDiscard()) return
  editing.value = false
  await addCard()
  if (!newTitle.value.trim()) {
    showCreate.value = false
    showUnassigned.value = false
  }
}

async function changeDataset(id: string) {
  if (!await confirmDiscard()) return
  editing.value = false
  setDatasetId(id)
}

async function openUnassigned() {
  if (showUnassigned.value || !await confirmDiscard()) return
  editing.value = false
  showUnassigned.value = true
  if (window.matchMedia('(max-width: 1023px)').matches) {
    await nextTick()
    detailRegion.value?.scrollIntoView({ block: 'start' })
  }
}

function selectAssignmentTarget(event: Event) {
  const id = (event.target as HTMLSelectElement).value
  selectCard(id, false)
}

function closeUnassigned() {
  showUnassigned.value = false
  const id = selectedId.value || cards.value[0]?.id
  if (id) selectCard(id, typeof route.query.problem === 'string')
}

async function generateTriage() {
  editing.value = true
  await nextTick()
  void problemDetail.value?.generateTriage()
}

const aiActions = computed(() => [
  {
    label: '一键自动分析',
    description: workflow.value?.canRun ? '批量分析未归类评论，自动归类并生成报告。' : '需要分析、问题处理和报告生成权限。',
    disabled: !workflow.value?.canStart,
    run: () => {
      taskOpen.value = true
      workflow.value?.start()
    },
  },
  {
    label: '全量重新分析',
    description: workflow.value?.canRun ? '重新分析全部评论，并重新评估已有归类。' : '需要分析、问题处理和报告生成权限。',
    disabled: !workflow.value?.canStart,
    run: () => {
      taskOpen.value = true
      workflow.value?.startFull()
    },
  },
  {
    label: '语义聚类与工单',
    description: '按语义分组待归类负面评论，确认后生成工单。',
    embedding: true,
    disabled: interactionBusy.value || workflowActive.value,
    run: () => { showClusters.value = true },
  },
])
onClickOutside(aiMenu, () => { showAi.value = false })
watch([datasetId, qualityActive], () => {
  showUnassigned.value = false
  editing.value = false
  showCreate.value = false
  taskOpen.value = workflowActive.value || route.hash === '#workflow-task'
})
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
onBeforeUnmount(() => { active = false; resolveDiscard(false) })
watch([datasetId, selectedId, canHandle], () => {
  wikiConfirmation.value = ''
  deleteConfirmation.value = null
})
watch(() => route.query.problem, id => {
  if (id) showUnassigned.value = false
  else editing.value = false
})

async function confirmDelete() {
  const card = deleteConfirmation.value
  deleteConfirmation.value = null
  if (!isAdmin || !card || !await confirmDiscard()) return
  await removeCard(card.id)
}

async function saveProblem(payload: ProblemUpdatePayload) {
  const id = selectedId.value
  const dataset = datasetId.value
  const closed = payload.status === 'resolved' && detail.value?.problem.status !== 'resolved'
  if (!await saveCard(payload) || selectedId.value !== id || datasetId.value !== dataset) return
  editing.value = false
  if (!closed || !id || !canHandle.value) return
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

watch([() => route.hash, workflowSection], async ([hash, section]) => {
  if (hash !== '#workflow-task' || !section) return
  taskOpen.value = true
  await nextTick()
  section.scrollIntoView()
}, { flush: 'post', immediate: true })

watch(workflowActive, (running, previous) => {
  if (running) taskOpen.value = true
  else if (previous && route.hash !== '#workflow-task') taskOpen.value = false
}, { flush: 'post', immediate: true })
</script>

<template>
  <div class="mx-auto max-w-7xl px-4 py-8 sm:px-6">
    <PageHeader title="问题处理">
      <template v-if="qualityActive || !datasetId" #extra>
        <DatasetPicker
          :datasets="datasets"
          :dataset-id="datasetId"
          :on-change="changeDataset"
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
        {{ modelError }}。<Button size="sm" to="/settings">前往模型设置</Button>
      </p>
      <div class="mt-5 flex flex-wrap items-center gap-3">
        <Button
          v-if="canHandle"
          variant="primary"
          :aria-expanded="showCreate"
          aria-controls="problem-create"
          :disabled="interactionBusy"
          @click="openCreate"
          ><Plus :size="14" />创建问题</Button
        >
        <Button @click="openUnassigned">未归类（{{ unassignedTotal }}）</Button>
        <div class="flex flex-wrap items-center gap-3 sm:ml-auto">
        <div v-if="canHandle" ref="aiMenu" class="relative" @keydown.esc="showAi = false">
          <button
            ref="aiMenuButton"
            type="button"
            aria-label="AI"
            class="flex h-9 items-center gap-1.5 rounded-lg border border-ink-700 px-3 text-sm text-ink-100 focus-visible:outline-2 focus-visible:outline-accent-500"
            :aria-expanded="showAi"
            aria-controls="problem-ai-actions"
            @click="showAi = !showAi"
          >
            <Sparkles :size="15" />批量 AI <ChevronDown :size="14" />
          </button>
          <div
            v-show="showAi"
            id="problem-ai-actions"
            class="absolute top-full left-0 z-30 mt-2 w-72 max-w-[calc(100vw-2rem)] space-y-1 rounded-xl border border-ink-700 bg-ink-900 p-2 shadow-xl sm:right-0 sm:left-auto"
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
        <div class="flex flex-wrap items-center gap-2 text-sm text-ink-400 sm:border-l sm:border-ink-800 sm:pl-3">
          <template v-if="workflow?.summary">
            <CircleCheck v-if="workflow.summary === '已完成'" :size="17" class="text-emerald-600 dark:text-emerald-400" />
            <span>分析{{ workflow.summary }}</span>
          </template>
          <Button size="sm" type="button" aria-controls="workflow-task" :aria-expanded="taskOpen" class="rounded px-1 py-1 font-medium focus-visible:outline-2" @click="taskOpen = !taskOpen">
            {{ taskOpen ? '收起任务' : workflow?.summary === '已完成' ? '查看结果' : '查看任务' }}
          </Button>
        </div>
        </div>
      </div>
      <form v-show="showCreate && canHandle" id="problem-create" ref="createForm" class="mt-3 flex flex-wrap items-center gap-2" @submit.prevent="createCard" @keydown.esc="showCreate = false">
        <Input v-model="newTitle" aria-label="新问题名称" class="max-w-xs" placeholder="新问题名称，如 登录后闪退" />
        <Button type="submit" size="sm" variant="primary" :disabled="interactionBusy || !newTitle.trim()">保存问题</Button>
        <Button type="button" size="sm" variant="ghost" @click="showCreate = false">取消</Button>
      </form>
      <section v-show="taskOpen" id="workflow-task" ref="workflowSection" aria-label="分析任务" class="scroll-mt-4">
        <WorkflowPanel ref="workflow" :dataset-id="datasetId" external-start />
      </section>
      <ProblemClusters
        v-if="canHandle && showClusters"
        :dataset-id="datasetId"
        :blocked="interactionBusy || workflowActive"
        :on-refresh="() => refreshAll(false)"
        @close="closeClusters"
      />
      <div class="mt-5 grid items-start gap-3 lg:grid-cols-[minmax(260px,28%)_minmax(0,1fr)]">
        <ProblemCardList
          :key="datasetId"
          :cards="cards"
          :selected-id="!showUnassigned ? selectedId : ''"
          :members="members"
          @select-card="openProblem"
        >
          <DatasetPicker :datasets="datasets" :dataset-id="datasetId" :on-change="changeDataset" :show-count="false" class-name="min-w-0 flex-1" />
        </ProblemCardList>
        <section ref="detailRegion" aria-labelledby="problem-detail-title" class="min-w-0 scroll-mt-4 rounded-xl border border-ink-800 bg-ink-900 lg:min-h-[min(75vh,700px)]">
            <header class="space-y-3 border-b border-ink-800 px-4 py-5 sm:px-6">
              <div class="flex flex-wrap items-start justify-between gap-3">
                <h2 id="problem-detail-title" class="min-w-0 break-words text-2xl font-semibold tracking-tight text-ink-100">{{ detailTitle }}</h2>
                <Button v-if="showUnassigned" type="button" size="sm" variant="ghost" aria-label="关闭未归类" @click="closeUnassigned">
                  <X :size="18" />
                </Button>
                <div v-else-if="currentDetail && (canHandle || isAdmin)" class="flex max-w-full flex-wrap justify-end gap-2">
                  <Button v-if="wikiPanelRef?.canGenerate" size="sm" @click="wikiPanelRef?.generate()">生成 Wiki 草稿</Button>
                  <Button v-if="canHandle && currentDetail.problem.commentCount && !modelError" size="sm" :disabled="interactionBusy" @click="generateTriage"><Sparkles :size="14" />生成研判草稿</Button>
                  <div class="flex gap-2">
                    <Button v-if="canHandle" size="sm" :disabled="interactionBusy" @click="editing = true"><Pencil :size="14" />编辑</Button>
                    <Button v-if="isAdmin" size="sm" variant="danger" :disabled="interactionBusy" @click="deleteConfirmation = currentDetail.problem"><Trash2 :size="14" aria-hidden="true" />删除卡片</Button>
                  </div>
                </div>
              </div>
              <div v-if="!showUnassigned && currentCard" class="flex flex-wrap items-center gap-x-3 gap-y-1.5 text-sm text-ink-400">
                <Badge>{{ problemStatusLabels[currentCard.status] }}</Badge>
                <span class="border-l border-ink-800 pl-3">优先级 <Badge>{{ problemPriorityLabels[currentCard.priority] }}</Badge></span>
                <span class="border-l border-ink-800 pl-3">负责人 <Badge>{{ memberName(members, currentCard.assigneeId) }}</Badge></span>
              </div>
            </header>
            <div class="space-y-5 p-4 sm:p-6">
              <p v-if="error && !editing" role="alert" class="rounded-lg border border-red-800 p-3 text-sm text-red-600 dark:text-red-300">{{ error }}</p>
              <label v-if="showUnassigned && canHandle && cards.length" class="block max-w-xs text-sm text-ink-400">
                归入问题
                <Select class="mt-1" :model-value="selectedId" :disabled="interactionBusy" @change="selectAssignmentTarget">
                  <option value="">选择目标问题</option>
                  <option v-for="card in cards" :key="card.id" :value="card.id">{{ card.title }}</option>
                </Select>
              </label>
            <ProblemDetailPanel
              v-if="editing && !showUnassigned && currentDetail"
              ref="problemDetail"
              :dataset-id="datasetId"
              :selected-id="selectedId"
              :detail="currentDetail"
              :form-version="detailFormVersion"
              :members="members"
              :can-handle="canHandle"
              :workflow-active="workflowActive"
              :interaction-busy="interactionBusy"
              :error="error"
              @close="closeEditor"
              @save="saveProblem"
              @dismiss-recurrence="dismissRecurrence"
            />
            <p v-if="!showUnassigned && currentCard?.recurrenceAt" role="status" class="rounded-lg border border-amber-700/50 p-3 text-sm text-amber-600 dark:text-amber-400">
              修复后出现新增同类负面反馈，请核查。
              <Button size="sm" v-if="currentCard.recurrenceCommentId" :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: currentCard.recurrenceCommentId } }">查看证据</Button>
            </p>
            <p v-if="!showUnassigned && !currentDetail && !error" role="status" class="text-sm text-ink-400">{{ currentCard ? '正在加载关联反馈…' : '请选择一张问题卡片。' }}</p>
            <ProblemCommentPanel
              v-if="showUnassigned || currentDetail"
              ref="commentPanelRef"
              v-model:active-tab="detailTab"
              v-model:detail-page="detailPage"
              v-model:unassigned-page="unassignedPage"
              v-model:selected-comments="selectedComments"
              :dataset-id="datasetId"
              :selected-id="selectedId"
              :detail="showUnassigned ? null : currentDetail"
              :tab-scope="showUnassigned ? 'unassigned' : 'problem'"
              :unassigned="unassigned"
              :unassigned-total="unassignedTotal"
              :members="members"
              :can-handle="canHandle"
              :interaction-busy="interactionBusy"
              @assign="assign"
              @unassign="unassign"
              @batch="batchComments"
            />
            <ProblemWikiPanel
              v-if="!showUnassigned && currentDetail"
              :key="selectedId"
              ref="wikiPanelRef"
              :card-id="selectedId"
              :resolved="currentDetail.problem.status === 'resolved'"
              :can-handle="canHandle"
              :disabled="interactionBusy || workflowActive"
            />
            </div>
        </section>
      </div>
      <ConfirmationDialog
        v-if="discardDecision"
        title="放弃未保存的修改？"
        message="确认后，本次编辑内容将丢失。"
        confirm-label="放弃修改"
        :on-confirm="() => resolveDiscard(true)"
        :on-cancel="() => resolveDiscard(false)"
      />
      <ConfirmationDialog
        v-if="deleteConfirmation"
        title="删除问题卡片？"
        :message="deleteConfirmation.commentCount
          ? `确认删除「${deleteConfirmation.title}」？${deleteConfirmation.commentCount} 条关联评论将退回未归类，原文和分析结果会保留。`
          : `确认删除「${deleteConfirmation.title}」？此操作无法撤销。`"
        confirm-label="确认删除卡片"
        danger
        :on-confirm="confirmDelete"
        :on-cancel="() => deleteConfirmation = null"
      />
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
