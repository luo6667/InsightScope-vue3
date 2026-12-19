<script setup lang="ts">
/**
 * 导入标签：内置场景、粘贴评论、异步 CSV 导入与批次记录、URL 定时抓取。
 */
import { useMutation, useQuery } from '@tanstack/vue-query'
import {
  ArrowRight,
  ClipboardPaste,
  Clock,
  FileDown,
  FileSpreadsheet,
  FileUp,
  History,
  Info,
  MessagesSquare,
  Radio,
} from 'lucide-vue-next'
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { toast } from 'vue-sonner'

import {
  createFeedDataset,
  createScenarioDataset,
  importComments,
  listScenarios,
} from '@/api/api'
import { http } from '@/api/client'
import ImportBatchHistory from '@/components/data/ImportBatchHistory.vue'
import ImportFieldsModal from '@/components/ImportFieldsModal.vue'
import { Button, Card, Field, Input, Select, Textarea } from '@/components/ui'
import { fieldCls } from '@/components/ui/field'
import WorkflowPanel from '@/components/WorkflowPanel.vue'
import { useDatasets } from '@/composables/useData'
import { useDemoMode } from '@/composables/useDemoMode'
import { useImportForm } from '@/composables/useImportForm'
import { useInvalidateDataset } from '@/composables/useInvalidateDataset'
import { getCurrentUser } from '@/lib/auth'
import { downloadCsvTemplate, splitCsvLine } from '@/lib/csv'
import { errMsg } from '@/lib/errors'
import { feedImportSchema, firstError, pasteImportSchema } from '@/lib/validation'

const props = defineProps<{ datasetId: string }>()
const invalidate = useInvalidateDataset()
const router = useRouter()
const route = useRoute()
const isAdmin = getCurrentUser()?.role === 'admin'
const demoMode = useDemoMode()
const showScenarios = computed(() => isAdmin && demoMode.value)
const { data: scenarios } = useQuery({
  queryKey: ['scenarios'],
  queryFn: listScenarios,
  enabled: showScenarios,
})
const { data: datasets } = useDatasets()

const showFields = ref(false)

/** 点场景卡 → 按场景创建数据集，成功后刷新数据集列表并跳监控台 */
const { mutate: createScenario, isPending: creating } = useMutation({
  mutationFn: (scenarioId: string) => createScenarioDataset(scenarioId),
  onSuccess: (r) => {
    invalidate.datasets()
    router.push({ path: '/dashboard', query: { dataset: r.id } })
  },
})

/** 三个导入表单共用的成功回调（React 的 onDone）：跳转到刚导入的数据集 */
const goDashboard = (id: string) => router.push({ path: '/dashboard', query: { dataset: id } })

/** 原 TSX 文件内局部 Badge（tone=accent）的配色，本页只用在一处，直接内联成 span */
const featuredBadgeCls =
  'rounded-md px-1.5 py-0.5 text-xs font-medium bg-accent-500/10 text-accent-600 dark:text-accent-400'

// ============ 粘贴评论导入（原 PasteImport） ============
const pasteName = ref('')
const pasteText = ref('')
const { loading: pasteLoading, error: pasteError, fail: pasteFail, run: pasteRun } = useImportForm()

/** React 里写在 placeholder 字符串里的换行，放进脚本避免模板属性里出现裸换行 */
const pastePlaceholder =
  '快递太慢了，等了三天才到\n客服态度很好，问题解决很快\n手机用起来很流畅，性能不错'

const submitPaste = async () => {
  const parsed = pasteImportSchema.safeParse({
    name: pasteName.value,
    comments: pasteText.value
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean),
  })
  if (!parsed.success) {
    pasteFail(firstError(parsed.error))
    return
  }
  const { name: n, comments } = parsed.data
  await pasteRun(
    () =>
      importComments(
        comments.map((content) => ({ content, analyzed: false })),
        n ?? '',
      ),
    (r) => `导入成功，共 ${r.count} 条评论`,
    goDashboard,
  )
}

const importedDatasets = computed(() => datasets.value?.filter((d) => d.type === 'imported' && d.permissions?.includes('append_import')) ?? [])
type Preview = { id: string; totalCount: number; validCount: number; invalidCount: number; errors: string[]; samples: { row: number; content: string; author: string }[] }
type ImportJob = { id: string; datasetId: string; status: string; totalCount: number; processedCount: number; addedCount: number; skippedCount: number; failedCount: number; errorMessage: string }
const asyncFile = ref<File | null>(null)
const asyncFileInput = ref<HTMLInputElement | null>(null)
const asyncHeaders = ref<string[]>([])
const asyncMapping = ref<Record<string, string>>({ content: '' })
const asyncPreview = ref<Preview | null>(null)
const asyncJob = ref<ImportJob | null>(null)
const asyncHistory = ref<ImportJob[]>([])
const selectedImportTarget = computed(() => importedDatasets.value.find((d) => d.id === props.datasetId)?.id)
const defaultImportTarget = () => selectedImportTarget.value ?? (isAdmin ? 'new' : importedDatasets.value[0]?.id ?? '')
const asyncTarget = ref(defaultImportTarget())
const historyDatasetId = computed(() => selectedImportTarget.value ?? (asyncTarget.value === 'new' ? '' : asyncTarget.value))
const historyDatasetName = computed(() => datasets.value?.find(row => row.id === historyDatasetId.value)?.name)
const historyDialog = ref<HTMLDialogElement | null>(null)
const historyOpen = ref(false)

function openImportHistory() {
  if (!historyDialog.value || historyDialog.value.open) return
  historyOpen.value = true
  historyDialog.value.showModal()
}

function hideImportHistory() {
  historyOpen.value = false
  historyDialog.value?.close()
}

function closeImportHistory() {
  hideImportHistory()
  if (route.hash === '#import-history') void router.replace({ query: route.query, hash: '' })
}

watch([() => route.name, () => route.query.tab, () => route.hash, historyDialog], ([name, tab, hash]) => {
  if (name === 'data' && tab === 'import' && hash === '#import-history') openImportHistory()
  else hideImportHistory()
}, { immediate: true, flush: 'post' })
watch(selectedImportTarget, () => { asyncTarget.value = defaultImportTarget() })
watch(importedDatasets, (list) => {
  if (asyncTarget.value !== 'new' && !list.some((d) => d.id === asyncTarget.value)) {
    asyncTarget.value = defaultImportTarget()
  }
})
watch(asyncTarget, () => { asyncPreview.value = null })
const asyncName = ref('')
const asyncError = ref('')
const asyncBusy = ref(false)
const mappingFields = [
  { key: 'content', label: '评论内容（必填）' }, { key: 'author', label: '作者' },
  { key: 'platform', label: '来源平台' }, { key: 'sentiment', label: '情感' },
  { key: 'sourceId', label: '来源 ID' }, { key: 'sourceUrl', label: '原文链接' },
  { key: 'timestamp', label: '反馈时间' },
]
let importPoll: ReturnType<typeof setInterval> | null = null
onUnmounted(() => { if (importPoll) clearInterval(importPoll) })
watch(asyncTarget, async (id, _, onCleanup) => {
  asyncHistory.value = []
  if (!id || id === 'new') return
  let current = true
  onCleanup(() => { current = false })
  try {
    const { data } = await http.get<{ jobs: ImportJob[] }>(`/datasets/${id}/import-jobs`)
    if (current) asyncHistory.value = data.jobs
  } catch (error) {
    if (current) asyncError.value = errMsg(error)
  }
}, { immediate: true })
const selectAsyncFile = async (event: Event) => {
  const file = (event.target as HTMLInputElement).files?.[0] ?? null
  asyncFile.value = file; asyncPreview.value = null; asyncJob.value = null; asyncError.value = ''
  if (!file) return
  try {
    const start = await file.slice(0, 16384).text()
    asyncHeaders.value = splitCsvLine(start.split(/\r?\n/, 1)[0] ?? '').map((value) => value.replace(/^\ufeff/, '').trim())
    const aliases: Record<string, RegExp> = {
      content: /^(content|评论|内容|评论内容|text|review_text)$/i,
      author: /^(author|作者|用户|昵称)$/i,
      platform: /^(platform|平台|来源)$/i,
      sentiment: /^(sentiment|情感|情绪)$/i,
      sourceId: /^(sourceId|来源ID|原始ID)$/i,
      sourceUrl: /^(sourceUrl|原文链接|来源链接)$/i,
      timestamp: /^(timestamp|评论时间|反馈时间|时间)$/i,
    }
    asyncMapping.value = Object.fromEntries(
      mappingFields.map(({ key }) => [key, asyncHeaders.value.find((header) => aliases[key]?.test(header)) ?? '']),
    )
  } catch { asyncError.value = '读取 CSV 表头失败' }
}
const preflightAsync = async () => {
  if (!asyncFile.value || !asyncMapping.value.content) return
  asyncBusy.value = true; asyncError.value = ''; asyncPreview.value = null
  try {
    const form = new FormData(); form.append('file', asyncFile.value); form.append('mapping', JSON.stringify(asyncMapping.value)); form.append('datasetId', asyncTarget.value === 'new' ? '' : asyncTarget.value)
    const { data } = await http.post<{ preview: Preview }>('/import-previews', form)
    asyncPreview.value = data.preview
  } catch (error) { asyncError.value = errMsg(error) }
  finally { asyncBusy.value = false }
}
const pollImportJob = async () => {
  if (!asyncJob.value) return
  try {
    const { data } = await http.get<{ job: ImportJob }>(`/import-jobs/${asyncJob.value.id}`)
    asyncJob.value = data.job
    if (data.job.status === 'succeeded') invalidate.datasets()
    if (['succeeded', 'failed', 'cancelled'].includes(data.job.status)) {
      if (data.job.datasetId) invalidate.importBatches(data.job.datasetId)
      if (importPoll) {
        clearInterval(importPoll); importPoll = null
        if (data.job.status === 'succeeded') toast.success(`导入完成，新增 ${data.job.addedCount} 条`)
      }
    }
  } catch (error) { asyncError.value = errMsg(error) }
}
const confirmAsync = async () => {
  if (!asyncPreview.value || (asyncTarget.value === 'new' && !asyncName.value.trim())) return
  asyncBusy.value = true; asyncError.value = ''
  try {
    const { data } = await http.post<{ job: ImportJob }>('/import-jobs', {
      previewId: asyncPreview.value.id, datasetId: asyncTarget.value === 'new' ? '' : asyncTarget.value,
      name: asyncName.value.trim(), platform: 'CSV 导入',
    })
    asyncJob.value = data.job
    await pollImportJob()
    if (asyncJob.value && !['succeeded', 'failed', 'cancelled'].includes(asyncJob.value.status)) {
      importPoll = setInterval(() => { void pollImportJob() }, 1500)
    }
  } catch (error) { asyncError.value = errMsg(error) }
  finally { asyncBusy.value = false }
}
const cancelAsync = async () => {
  if (!asyncJob.value) return
  try { await http.post(`/import-jobs/${asyncJob.value.id}/cancel`); await pollImportJob() }
  catch (error) { asyncError.value = errMsg(error) }
}
const retryAsync = async () => {
  if (!asyncJob.value) return
  try {
    await http.post(`/import-jobs/${asyncJob.value.id}/retry`)
    await pollImportJob()
    if (!importPoll) importPoll = setInterval(() => { void pollImportJob() }, 1500)
  } catch (error) { asyncError.value = errMsg(error) }
}
const showAsyncHistory = async (item: ImportJob) => {
  asyncJob.value = item
  if (importPoll) { clearInterval(importPoll); importPoll = null }
  await pollImportJob()
  if (asyncJob.value && !['succeeded', 'failed', 'cancelled'].includes(asyncJob.value.status)) {
    importPoll = setInterval(() => { void pollImportJob() }, 1500)
  }
}
// ============ URL 定时抓取（原 FeedImport） ============
const feedName = ref('')
const feedUrl = ref('')
const feedInterval = ref(5)
const { loading: feedLoading, error: feedError, fail: feedFail, run: feedRun } = useImportForm()

const submitFeed = async () => {
  const parsed = feedImportSchema.safeParse({
    name: feedName.value,
    url: feedUrl.value,
    intervalMin: feedInterval.value,
  })
  if (!parsed.success) {
    feedFail(firstError(parsed.error))
    return
  }
  const { name: n, url: u, intervalMin } = parsed.data
  await feedRun(
    () => createFeedDataset(n ?? '定时抓取数据源', u, intervalMin),
    (r) =>
      r.count > 0 ? `抓取导入成功，共 ${r.count} 条评论` : '数据集已创建，将按设定间隔自动抓取',
    goDashboard,
  )
}

const closeFields = () => {
  showFields.value = false
}
</script>

<template>
  <div>
    <div class="flex flex-wrap items-center justify-between gap-2">
      <Button variant="outline" size="sm" @click="showFields = true">
        <Info :size="14" />导入字段说明
      </Button>
      <Button size="sm" aria-haspopup="dialog" aria-controls="import-history" :aria-expanded="historyOpen" @click="openImportHistory">
        <History :size="15" aria-hidden="true" />导入记录
      </Button>
    </div>

    <h2 v-if="showScenarios" class="mt-8 flex items-center gap-2 text-sm font-medium text-ink-200">
      <FileUp :size="15" class="text-accent-600 dark:text-accent-400" />
      演示数据 · 内置舆情场景
    </h2>
    <div v-if="showScenarios" class="mt-3 grid gap-3 lg:grid-cols-2">
      <button
        v-for="(s, i) in scenarios ?? []"
        :key="s.id"
        :disabled="creating"
        class="group h-full text-left transition-all duration-150 disabled:opacity-50"
        :class="i === 0 ? 'lg:col-span-2' : ''"
        @click="createScenario(s.id)"
      >
        <Card
          hover
          class="flex h-full items-start gap-4 p-5"
          :class="i === 0 ? 'lg:flex-row lg:items-center' : ''"
        >
          <span
            class="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-ink-800 text-accent-600 dark:text-accent-400 transition-colors group-hover:bg-accent-500/15"
          >
            <MessagesSquare :size="20" :stroke-width="1.8" />
          </span>
          <div class="min-w-0 flex-1">
            <div class="flex items-center gap-2">
              <span class="font-medium text-ink-100">{{ s.name }}</span>
              <span v-if="i === 0" :class="featuredBadgeCls">推荐演示</span>
            </div>
            <p
              class="mt-1 text-[13px] leading-relaxed text-ink-400"
              :class="i === 0 ? 'lg:max-w-xl' : ''"
            >
              {{ s.description }}
            </p>
            <div class="mt-3 flex items-center gap-4 text-[13px] text-ink-400">
              <span class="flex items-center gap-1.5">
                <MessagesSquare :size="12" class="text-ink-500" />
                <span class="tabular-nums">{{ s.count }}</span> 条评论
              </span>
              <span class="flex items-center gap-1.5">
                <Clock :size="12" class="text-ink-500" />
                {{ s.days }} 天时间线
              </span>
              <span
                class="ml-auto flex items-center gap-1 text-accent-600 dark:text-accent-400 opacity-0 transition-opacity group-hover:opacity-100"
              >
                导入
                <ArrowRight :size="13" />
              </span>
            </div>
          </div>
        </Card>
      </button>
    </div>

    <h2 v-if="isAdmin" class="mt-9 flex items-center gap-2 text-sm font-medium text-ink-200">
      <ClipboardPaste :size="15" class="text-accent-600 dark:text-accent-400" />
      粘贴评论导入
    </h2>
    <div v-if="isAdmin" class="mt-3">
      <Card class="p-5">
        <Field label="数据集名称（可选）">
          <input
            v-model="pasteName"
            placeholder="例如：某电商平台 7 月用户反馈"
            :class="['h-9', fieldCls]"
          />
        </Field>
        <div class="mt-3">
          <Field label="评论内容（每行一条）">
            <Textarea v-model="pasteText" :rows="7" :placeholder="pastePlaceholder" />
          </Field>
        </div>
        <div v-if="pasteError" class="mt-2 text-xs text-red-600 dark:text-red-400">
          {{ pasteError }}
        </div>
        <div class="mt-4">
          <Button
            variant="primary"
            :disabled="pasteLoading || !pasteText.trim()"
            @click="submitPaste"
          >
            <FileUp :size="15" />
            {{ pasteLoading ? '导入中…' : '导入评论' }}
          </Button>
        </div>
      </Card>
    </div>

    <h2 v-if="isAdmin || importedDatasets.length" class="mt-9 flex items-center gap-2 text-sm font-medium text-ink-200">
      <FileSpreadsheet :size="15" class="text-accent-600 dark:text-accent-400" />
      大批量 CSV 导入 · 字段映射与预检
    </h2>
    <Card v-if="isAdmin || importedDatasets.length" class="mt-3 space-y-4 p-5">
      <p class="text-xs text-ink-400">最多 5 万行、64 MB。CSV 首行是列名；评论内容必填，其余列可选。先核对字段映射并预检，再确认导入；失败可从已完成位置重试。</p>
      <div class="grid gap-3 sm:grid-cols-2">
        <Field label="导入到"><Select v-model="asyncTarget"><option v-if="isAdmin" value="new">新建产品</option><option v-for="dataset in importedDatasets" :key="dataset.id" :value="dataset.id">{{ dataset.name }}</option></Select></Field>
        <Field v-if="asyncTarget === 'new'" label="产品名称"><Input v-model="asyncName" placeholder="例如：电商售后反馈" /></Field>
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <input ref="asyncFileInput" type="file" accept=".csv,text/csv" class="sr-only" tabindex="-1" @change="selectAsyncFile" />
        <Button variant="outline" size="sm" @click="asyncFileInput?.click()"><FileUp :size="13" />选择 CSV 文件</Button>
        <span class="max-w-xs truncate text-xs text-ink-400">{{ asyncFile?.name || '尚未选择文件' }}</span>
        <Button variant="outline" size="sm" @click="downloadCsvTemplate"><FileDown :size="13" />下载 CSV 模板</Button>
      </div>
      <div v-if="asyncHeaders.length" class="grid gap-3 sm:grid-cols-2">
        <Field v-for="field in mappingFields" :key="field.key" :label="field.label">
          <Select v-model="asyncMapping[field.key]"><option value="">不导入此字段</option><option v-for="header in asyncHeaders" :key="header" :value="header">{{ header }}</option></Select>
        </Field>
      </div>
      <Button variant="outline" :disabled="asyncBusy || !asyncFile || !asyncMapping.content" @click="preflightAsync">{{ asyncBusy ? '检查中…' : '预检 CSV' }}</Button>
      <div v-if="asyncPreview" class="rounded-lg border border-ink-800 bg-ink-950 p-4 text-xs text-ink-300">
        <div>共 {{ asyncPreview.totalCount }} 行；有效 {{ asyncPreview.validCount }}，无效 {{ asyncPreview.invalidCount }}。</div>
        <div v-for="sample in asyncPreview.samples" :key="sample.row" class="mt-2 truncate">第 {{ sample.row }} 行：{{ sample.content }}</div>
        <div v-for="message in asyncPreview.errors" :key="message" class="mt-1 text-red-400">{{ message }}</div>
        <Button variant="primary" class="mt-4" :disabled="asyncBusy || (asyncTarget === 'new' && !asyncName.trim())" @click="confirmAsync">确认并开始导入</Button>
      </div>
      <div v-if="asyncJob" class="rounded-lg border border-ink-800 p-4 text-xs text-ink-300">
        <div>任务 #{{ asyncJob.id }} · {{ asyncJob.status }} · 已处理 {{ asyncJob.processedCount }} / {{ asyncJob.totalCount }}</div>
        <div class="mt-2 h-2 overflow-hidden rounded bg-ink-800"><div class="h-full bg-accent-500 transition-all" :style="{ width: `${asyncJob.totalCount ? Math.round(asyncJob.processedCount / asyncJob.totalCount * 100) : 0}%` }"></div></div>
        <div class="mt-2">新增 {{ asyncJob.addedCount }} · 重复跳过 {{ asyncJob.skippedCount }} · 无效 {{ asyncJob.failedCount }}</div>
        <div v-if="asyncJob.errorMessage" class="mt-2 text-red-400">{{ asyncJob.errorMessage }}</div>
        <div class="mt-3 flex gap-2"><Button v-if="['pending', 'running'].includes(asyncJob.status)" size="sm" variant="outline" @click="cancelAsync">取消任务</Button><Button v-if="['failed', 'cancelled'].includes(asyncJob.status)" size="sm" @click="retryAsync">重试</Button><Button size="sm" v-if="asyncJob.status === 'succeeded'" :to="`/problems?dataset=${asyncJob.datasetId}`">查看问题卡片</Button></div>
      </div>
      <WorkflowPanel v-if="asyncJob?.status === 'succeeded' && asyncJob.datasetId" :dataset-id="asyncJob.datasetId" />
      <div v-if="asyncHistory.length" class="text-xs text-ink-400">最近导入任务：<Button size="sm" type="button" v-for="item in asyncHistory" :key="item.id" class="ml-2" @click="showAsyncHistory(item)">#{{ item.id }} {{ item.status }}</Button></div>
      <div v-if="asyncError" role="alert" class="text-xs text-red-400">{{ asyncError }}</div>
    </Card>

    <h2 v-if="isAdmin" class="mt-9 flex items-center gap-2 text-sm font-medium text-ink-200">
      <Radio :size="15" class="text-accent-600 dark:text-accent-400" />
      URL 定时抓取
    </h2>
    <div v-if="isAdmin" class="mt-3">
      <Card class="p-5">
        <div class="grid gap-3 lg:grid-cols-2">
          <Field label="数据集名称（可选）">
            <Input v-model="feedName" placeholder="例如：官网用户反馈" />
          </Field>
          <Field label="抓取间隔（分钟）">
            <Input v-model="feedInterval" type="number" :min="1" :max="1440" />
          </Field>
        </div>
        <div class="mt-3">
          <Field
            label="数据源 URL"
            hint="返回 JSON 数组（或 { comments: [...] }）的接口，字段支持 content/author/platform/sentiment"
          >
            <Input v-model="feedUrl" placeholder="https://example.com/comments" />
          </Field>
        </div>
        <div v-if="feedError" class="mt-2 text-xs text-red-600 dark:text-red-400">
          {{ feedError }}
        </div>
        <div class="mt-4">
          <Button variant="primary" :disabled="feedLoading || !feedUrl.trim()" @click="submitFeed">
            <Radio :size="15" />
            {{ feedLoading ? '创建中…' : '创建并开始定时抓取' }}
          </Button>
        </div>
      </Card>
    </div>

    <ImportFieldsModal :open="showFields" :on-close="closeFields" />
    <Teleport to="body">
      <dialog
        id="import-history"
        ref="historyDialog"
        aria-labelledby="import-history-title"
        class="m-auto max-h-[85dvh] w-[min(92vw,640px)] max-w-none overflow-y-auto rounded-xl border border-ink-700 bg-ink-900 p-4 text-ink-100 shadow-xl backdrop:bg-black/60 sm:p-5"
        @cancel.prevent="closeImportHistory"
      >
        <header class="mb-4 flex items-start justify-between gap-3">
          <div class="min-w-0">
            <h2 id="import-history-title" class="flex items-center gap-2 text-base font-semibold">
              <History :size="17" aria-hidden="true" class="text-accent-600 dark:text-accent-400" />导入记录
            </h2>
            <p v-if="historyDatasetName" class="mt-1 break-words text-sm text-ink-400">{{ historyDatasetName }}</p>
          </div>
          <Button type="button" size="sm" autofocus @click="closeImportHistory">关闭</Button>
        </header>
        <ImportBatchHistory v-if="historyOpen && historyDatasetId" :dataset-id="historyDatasetId" />
        <p v-else-if="historyOpen" class="rounded-lg bg-ink-850 p-3 text-sm text-ink-400">选择已有的导入数据集后，可查看批次记录。</p>
      </dialog>
    </Teleport>
  </div>
</template>
