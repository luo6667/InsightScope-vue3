<script setup lang="ts">
import { toRef } from 'vue'

import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import { useReplay } from '@/composables/useReplay'

import LiveMonitor from './LiveMonitor.vue'

const props = defineProps<{ datasetId: string; canControl: boolean }>()
const replay = useReplay(toRef(props, 'datasetId'), toRef(props, 'canControl'))
const { state, busy, loading, error, pendingReplay } = replay
</script>

<template>
  <LiveMonitor
    :can-control="canControl"
    :state="state"
    :busy="busy || loading"
    :error="error"
    :on-action="(name) => replay.action(name)"
    :on-replay="replay.replay"
    :on-speed-change="(speed) => replay.action('speed', { speed })"
    :on-dismiss-alert="(alertId) => replay.action('dismiss', { alertId })"
    :on-refresh="() => replay.refresh()"
  />
  <ConfirmationDialog
    v-if="pendingReplay"
    title="重新播放评论"
    message="将清零本轮已流入、负面率窗口和模拟告警，使用当前评论和分析结果从第一条重新播放。确定重播吗？"
    confirm-label="确认重播"
    :on-confirm="replay.confirmReplay"
    :on-cancel="() => (pendingReplay = null)"
  />
</template>
