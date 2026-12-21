<script setup lang="ts">
import { useQuery, useQueryClient } from '@tanstack/vue-query'
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'

import { queryKeys } from '@/api/queryKeys'
import {
  archiveWiki,
  getWikiBySlug,
  wikiRecurrenceThreshold,
  wikiSource,
  wikiStatusLabels,
} from '@/api/wiki'
import ConfirmationDialog from '@/components/ConfirmationDialog.vue'
import { Badge, Button, Card, PageHeader, Skeleton } from '@/components/ui'
import WikiBody from '@/components/wiki/WikiBody.vue'
import WikiDeleteButton from '@/components/wiki/WikiDeleteButton.vue'
import WikiLinksPanel from '@/components/wiki/WikiLinksPanel.vue'
import { errMsg } from '@/lib/errors'

const route = useRoute()
const client = useQueryClient()
const slug = computed(() => String(route.params.slug))
const { data, isPending, error, refetch } = useQuery({
  queryKey: computed(() => queryKeys.wikiDetail(slug.value)),
  queryFn: () => getWikiBySlug(slug.value),
})
const confirming = ref(false)
const archiving = ref(false)
const actionError = ref('')
const formatDate = (value: string | null) =>
  value ? new Date(value).toLocaleDateString() : '暂无记录'

async function archive() {
  const id = data.value?.page.id
  if (!id || archiving.value) return
  confirming.value = false
  archiving.value = true
  actionError.value = ''
  try {
    await archiveWiki(id)
    await client.invalidateQueries({ queryKey: queryKeys.wikiListAll() })
    await refetch()
  } catch (cause) {
    actionError.value = errMsg(cause)
  } finally {
    archiving.value = false
  }
}
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-5 px-4 py-8 sm:px-6">
    <Button size="sm" to="/wiki">返回知识 Wiki</Button>
    <Skeleton v-if="isPending" class="h-56 w-full" />
    <p v-else-if="error" role="alert" class="text-sm text-red-400">{{ error.message }}</p>
    <template v-else-if="data">
      <PageHeader
        class="break-words"
        :title="data.page.title || '未命名草稿'"
      >
        <template v-if="data.page.module || data.page.fixed_version" #desc>
          <template v-if="data.page.module">
            <strong class="mr-1 font-semibold text-ink-100">模块</strong>{{ data.page.module }}
          </template>
          <span v-if="data.page.module && data.page.fixed_version"> · </span>
          <span v-if="data.page.fixed_version">修复版本 {{ data.page.fixed_version }}</span>
        </template>
        <template #extra
          ><Badge>{{ wikiStatusLabels[data.page.status] }}</Badge></template
        >
      </PageHeader>
      <div
        v-if="data.page.recurrence_count >= wikiRecurrenceThreshold"
        role="status"
        class="rounded-lg border border-amber-700/60 bg-amber-500/5 p-4 text-sm text-amber-400"
      >
        疑似复发 · 已记录 {{ data.page.recurrence_count }} 条反馈
        <Button size="sm" :to="wikiSource(data.page)" class="ml-2">查看来源问题</Button>
      </div>
      <div class="grid gap-4 xl:grid-cols-[minmax(0,1fr)_300px]">
        <Card class="min-w-0 self-start p-5"><WikiBody :content="data.page.content_md" hide-title /></Card>
        <aside class="min-w-0 space-y-4">
          <Card class="space-y-3 p-4">
            <h2 class="font-medium text-ink-100">来源与指标</h2>
            <Button size="sm" :to="wikiSource(data.page)"
              >查看来源问题卡片</Button>
            <dl class="space-y-2 text-sm text-ink-300">
              <div class="flex justify-between gap-2">
                <dt>反馈量</dt>
                <dd>{{ data.page.feedback_count }} 条</dd>
              </div>
              <template v-if="data.reviewProgress">
                <div class="flex justify-between gap-2">
                  <dt>关联反馈已核对</dt>
                  <dd>{{ data.reviewProgress.reviewed }} / {{ data.reviewProgress.total }} 条</dd>
                </div>
                <div class="flex justify-between gap-2">
                  <dt>可对照的不同原文</dt>
                  <dd>{{ data.reviewProgress.distinct }} 条</dd>
                </div>
              </template>
              <div class="flex justify-between gap-2">
                <dt>负面率峰值</dt>
                <dd>
                  {{
                    data.page.negative_rate_peak === null
                      ? '暂无记录'
                      : `${(data.page.negative_rate_peak * 100).toFixed(1)}%`
                  }}
                </dd>
              </div>
              <div class="flex justify-between gap-2">
                <dt>首次反馈</dt>
                <dd>{{ formatDate(data.page.first_seen_at) }}</dd>
              </div>
              <div class="flex justify-between gap-2">
                <dt>解决日期</dt>
                <dd>{{ formatDate(data.page.resolved_at) }}</dd>
              </div>
              <div class="flex justify-between gap-2">
                <dt>疑似复发</dt>
                <dd>{{ data.page.recurrence_count }} 条</dd>
              </div>
            </dl>
            <div v-if="data.page.tags?.length" class="flex flex-wrap gap-2">
              <Badge
                v-for="(tag, index) in data.page.tags"
                :key="index"
                class="max-w-full break-words"
                >{{ tag }}</Badge
              >
            </div>
            <div
              v-if="data.canManage"
              class="flex flex-wrap items-center gap-3"
            >
              <Button size="sm"
                :to="{ name: 'problems', query: { tab: 'quality', dataset: data.page.dataset_id, reviewCard: data.page.problem_card_id } }"
                >核对关联反馈</Button>
              <Button size="sm"
                v-if="data.page.status !== 'archived'"
                :to="{ name: 'wiki-review', params: { id: data.page.id } }"
                >{{ data.page.status === 'draft' ? '审核草稿' : '编辑知识页' }}</Button>
              <Button
                v-if="data.page.status === 'published'"
                size="sm"
                variant="outline"
                :disabled="archiving"
                @click="confirming = true"
                >归档</Button
              >
              <WikiDeleteButton :key="data.page.id" :page="data.page" />
            </div>
            <p v-if="actionError" role="alert" class="text-sm text-red-400">{{ actionError }}</p>
          </Card>
          <WikiLinksPanel
            :key="data.page.id"
            :page-id="data.page.id"
            :links="data.links"
            :editable="data.canManage && data.page.status !== 'archived'"
            @changed="refetch"
          />
          <Card class="space-y-3 p-4">
            <h2 class="font-medium text-ink-100">时间线</h2>
            <ol class="space-y-2 text-sm text-ink-300">
              <li v-for="event in data.timeline" :key="event.id">
                <time :datetime="event.created_at" class="mr-2 text-xs text-ink-400">{{
                  formatDate(event.created_at)
                }}</time
                >{{ event.note }}
              </li>
            </ol>
          </Card>
        </aside>
      </div>
      <ConfirmationDialog
        v-if="confirming"
        title="归档知识页"
        message="归档后此页会从已发布列表移除。具有处理权限的成员仍可查看。"
        confirm-label="归档"
        :on-confirm="archive"
        :on-cancel="
          () => {
            confirming = false
          }
        "
      />
    </template>
  </div>
</template>
