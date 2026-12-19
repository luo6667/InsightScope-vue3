<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import type { ProblemPriority, ProblemStatus } from '@/api/types'
import ProblemTriageDraft from '@/components/ProblemTriageDraft.vue'
import { Button, Input, Select, Textarea } from '@/components/ui'
import type { SessionUser } from '@/lib/auth'

import type { ProblemDetailData, ProblemUpdatePayload } from './types'

const props = defineProps<{
  datasetId: string
  selectedId: string
  detail: ProblemDetailData
  formVersion: number
  members: SessionUser[]
  canHandle: boolean
  workflowActive: boolean
  interactionBusy: boolean
}>()

const emit = defineEmits<{
  save: [payload: ProblemUpdatePayload]
  dismissRecurrence: [note: string]
}>()

const editTitle = ref('')
const editStatus = ref<ProblemStatus>('pending')
const editPriority = ref<ProblemPriority>('medium')
const editNote = ref('')
const editAssigneeId = ref('')
const editDueAt = ref('')
const editEffectiveAt = ref('')
const initialFields = ref('')
const fields = computed(() => ({
  title: editTitle.value.trim(),
  status: editStatus.value,
  priority: editPriority.value,
  note: editNote.value,
  assigneeId: editAssigneeId.value || null,
  dueAt: editDueAt.value,
  effectiveAt: editEffectiveAt.value,
}))
const dirty = computed(() => JSON.stringify(fields.value) !== initialFields.value)
const triage = ref<InstanceType<typeof ProblemTriageDraft> | null>(null)
defineExpose({ dirty, generateTriage: () => triage.value?.generate() })

function localDateTime(value: string | null) {
  if (!value) return ''
  const date = new Date(value)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

watch(
  () => props.formVersion,
  () => {
    const problem = props.detail.problem
    editTitle.value = problem.title
    editStatus.value = problem.status
    editPriority.value = problem.priority
    editNote.value = ''
    editAssigneeId.value = problem.assigneeId ? String(problem.assigneeId) : ''
    editDueAt.value = localDateTime(problem.dueAt)
    editEffectiveAt.value = localDateTime(problem.effectiveAt)
    initialFields.value = JSON.stringify(fields.value)
  },
  { immediate: true },
)

function saveCard() {
  if (!props.selectedId || !editTitle.value.trim()) return
  emit('save', fields.value)
}
</script>

<template>
  <fieldset :disabled="workflowActive" class="min-w-0">
    <div class="grid gap-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)]">
      <label class="text-xs text-ink-400">问题名称<Input v-model="editTitle" class="mt-1" /></label>
      <label class="text-xs text-ink-400"
        >状态<Select v-model="editStatus" class="mt-1"
          ><option value="pending">待研判</option>
          <option value="in_progress">处理中</option>
          <option value="resolved">已解决</option>
          <option value="ignored">忽略</option></Select
        ></label
      >
      <label class="text-xs text-ink-400"
        >优先级<Select v-model="editPriority" class="mt-1"
          ><option value="low">低</option>
          <option value="medium">中</option>
          <option value="high">高</option></Select
        ></label
      >
    </div>
    <div class="mt-3 grid gap-3 sm:grid-cols-2">
      <label class="text-xs text-ink-400"
        >负责人
        <Select v-model="editAssigneeId" class="mt-1"
          ><option value="">未分配</option>
          <option
            v-for="user in members.filter((row) => row.active)"
            :key="user.id"
            :value="user.id"
          >
            {{ user.displayName }}
          </option></Select
        >
      </label>
      <label class="text-xs text-ink-400"
        >截止时间
        <Input v-model="editDueAt" class="mt-1" type="datetime-local" />
      </label>
    </div>
    <label v-if="editStatus === 'resolved'" class="mt-3 block text-xs text-ink-400"
      >修复实际生效时间
      <Input v-model="editEffectiveAt" class="mt-1" type="datetime-local" />
      <span class="mt-1 block text-ink-500"
        >用于区分修复前后的新增反馈；首次标记已解决时需要填写处理说明。已解决为人工处理状态，不代表已验证修复效果。</span
      >
    </label>
    <div v-if="detail.problem.note" class="mt-3 text-xs text-ink-400">
      最近备注：{{ detail.problem.note }}
    </div>
    <ProblemTriageDraft
      v-if="
        canHandle &&
        detail.problem.id === selectedId &&
        detail.problem.datasetId === datasetId &&
        detail.problem.commentCount > 0
      "
      :key="datasetId + ':' + selectedId"
      ref="triage"
      v-model="editNote"
      :dataset-id="datasetId"
      :problem-id="selectedId"
      :disabled="interactionBusy || workflowActive"
    />
    <Textarea
      v-model="editNote"
      class="mt-3"
      :rows="2"
      placeholder="记录处理依据或下一步动作；忽略时须说明原因"
    />
    <Button v-if="canHandle" size="sm" class="mt-3" :disabled="interactionBusy" @click="saveCard"
      >保存处理记录</Button
    >
  </fieldset>
  <div
    v-if="detail.problem.recurrenceAt"
    role="status"
    class="mt-4 rounded-lg border border-amber-700/60 bg-amber-500/5 p-3 text-xs text-amber-200"
  >
    修复后出现新增同类负面反馈，请核查。可将状态改为“处理中”并保存，或填写判断依据后排除当前待核查反馈。
    <Button size="sm"
      v-if="detail.problem.recurrenceCommentId"
      :to="{
        name: 'data',
        query: { tab: 'comments', dataset: datasetId, comment: detail.problem.recurrenceCommentId },
      }"
      class="ml-2"
      >查看证据</Button>
    <Button
      v-if="canHandle"
      size="sm"
      variant="ghost"
      class="ml-2"
      :disabled="interactionBusy"
      @click="$emit('dismissRecurrence', editNote)"
      >排除提示</Button
    >
  </div>
</template>
