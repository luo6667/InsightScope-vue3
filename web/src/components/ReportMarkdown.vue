<script lang="ts">
import MarkdownIt, { type Token } from 'markdown-it'

import { buttonBase, buttonLinkLayout, buttonLinkSizes, buttonVariants } from '@/components/ui/buttonStyles'

const markdown = new MarkdownIt({ html: false, breaks: true }).disable('image')
markdown.renderer.rules.link_open = (tokens, index, options, _env, renderer) => {
  tokens[index].attrJoin('class', `${buttonBase} ${buttonVariants.outline} ${buttonLinkSizes.sm} ${buttonLinkLayout}`)
  return renderer.renderToken(tokens, index, options)
}
const referenceClass = 'ml-1 inline-flex rounded-md border border-accent-500/35 bg-accent-500/10 px-2 text-xs font-medium text-accent-700 hover:bg-accent-500/20 aria-pressed:ring-1 aria-pressed:ring-accent-500 dark:text-accent-400'
markdown.renderer.rules.report_reference = (tokens, index) => {
  const token = tokens[index]!
  return ` <button type="button" class="${referenceClass}" data-report-evidence="${token.content}" aria-pressed="false">${markdown.utils.escapeHtml(token.info)}</button>`
}
</script>

<script setup lang="ts">
import { computed, nextTick, ref, watchPostEffect } from 'vue'

import type { ProblemReport } from '@/api/types'
import { Button } from '@/components/ui'

type Reference = { commentId: string; problemId?: string; content?: string; sourceUrl?: string }

const props = defineProps<{
  content: string
  datasetId: string
  references?: ProblemReport['references']
}>()
const active = ref<number | null>(0)
const article = ref<HTMLElement>()
const sidebar = ref<HTMLElement>()

const report = computed(() => {
  const references = new Map<string, Reference>(props.references?.map(row => [row.commentId, { ...row }]))
  const groups: string[][] = []
  const tokens = markdown.parse(props.content, {})
  const headings = new Map<Token, Set<string>>()
  let heading: Set<string> | undefined

  function referenceButton(ids: string[], label: string) {
    const token = new MarkdownIt.Token('report_reference', '', 0)
    token.content = String(groups.push(ids) - 1)
    token.info = label
    return token
  }

  for (let i = 0; i < tokens.length; i++) {
    const token = tokens[i]!
    if (token.type !== 'inline' || !token.children) continue
    const previous = tokens[i - 1]
    if (previous?.type === 'heading_open' && /^h[12]$/.test(previous.tag)) heading = undefined
    if (props.references && previous?.type === 'heading_open' && previous.tag === 'h3') {
      heading = new Set()
      headings.set(token, heading)
    }

    const storedId = token.content.match(/^评论 #(\d+)[：:]/)?.[1]
    if (storedId && references.has(storedId)) {
      heading?.add(storedId)
      token.children.push(referenceButton([storedId], '查看依据'))
    }

    if (props.references) continue
    for (let j = 0; j < token.children.length - 2; j++) {
      const [open, label, close] = token.children.slice(j, j + 3)
      if (open?.type !== 'link_open' || label?.type !== 'text' || close?.type !== 'link_close') continue
      const id = label.content.match(/^评论 #(\d+)$/)?.[1]
      if (!id || open.attrGet('href') !== `/comments?dataset=${props.datasetId}&comment=${id}`) continue
      const reference = references.get(id) ?? { commentId: id }
      // The generated evidence appendix puts the saved excerpt after its citation link.
      const excerpt = j === 0 ? token.children[j + 3]?.content.match(/^[：:]\s*(.+)$/)?.[1] : undefined
      if (excerpt) reference.content = excerpt
      references.set(id, reference)
      token.children.splice(j, 3, referenceButton([id], label.content))
    }
  }
  for (const [token, ids] of headings) {
    if (ids.size) token.children?.push(referenceButton([...ids], '查看问题依据'))
  }
  return { html: markdown.renderer.render(tokens, markdown.options, {}), groups, references }
})

const selectedGroup = computed(() => active.value === null ? undefined : report.value.groups[active.value])
const visibleReferences = computed(() => {
  const { references } = report.value
  return selectedGroup.value?.flatMap(id => references.get(id) ?? []) ?? [...references.values()]
})
const problemIds = computed(() => [...new Set(visibleReferences.value.flatMap(row => row.problemId ?? []))])

watchPostEffect(() => {
  const index = active.value
  if (!report.value.groups.length) return
  article.value?.querySelectorAll<HTMLButtonElement>('[data-report-evidence]').forEach(button => {
    button.setAttribute('aria-pressed', String(index !== null && button.dataset.reportEvidence === String(index)))
  })
})

async function selectEvidence(event: MouseEvent) {
  if (!(event.target instanceof HTMLElement)) return
  const button = event.target.closest<HTMLButtonElement>('button[data-report-evidence]')
  if (!button) return
  active.value = Number(button.dataset.reportEvidence)
  await nextTick()
  const panel = sidebar.value
  if (!panel || !article.value) return
  panel.focus({ preventScroll: true })
  if (panel.getBoundingClientRect().left <= article.value.getBoundingClientRect().left) {
    panel.scrollIntoView({ block: 'nearest' })
  }
}
</script>

<template>
  <div class="@container">
    <div class="grid gap-4" :class="{ '@min-[620px]:grid-cols-[minmax(0,1fr)_minmax(13rem,34%)]': visibleReferences.length }">
      <!-- markdown-it escapes raw HTML and validates link destinations. -->
      <!-- eslint-disable-next-line vue/no-v-html -->
      <article ref="article" class="report-markdown min-w-0 wrap-anywhere text-sm leading-relaxed text-ink-200" v-html="report.html" @click="selectEvidence" />
      <aside
        v-if="visibleReferences.length"
        ref="sidebar"
        tabindex="-1"
        aria-label="报告依据"
        class="min-w-0 self-start rounded-lg border border-ink-800 bg-ink-950 p-3 @min-[620px]:sticky @min-[620px]:top-3 @min-[620px]:max-h-[70vh] @min-[620px]:overflow-y-auto"
      >
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 class="text-sm font-medium">{{ selectedGroup ? '所选正文的依据' : '报告依据' }}</h3>
          <Button v-if="selectedGroup && visibleReferences.length < report.references.size" size="sm" variant="outline" @click="active = null">全部依据</Button>
        </div>
        <div v-if="problemIds.length" class="mt-2 flex flex-wrap gap-2">
          <Button
            size="sm"
            :to="{ name: 'problems', query: { dataset: datasetId, problem: problemIds.length === 1 ? problemIds[0] : undefined } }"
          >{{ problemIds.length === 1 ? '问题卡片' : '查看问题列表' }}</Button>
        </div>
        <ul class="mt-2 divide-y divide-ink-800">
          <li v-for="reference in visibleReferences" :key="reference.commentId" class="space-y-2 py-2 last:pb-0">
            <div class="flex flex-wrap gap-2">
              <Button size="sm" :to="{ name: 'data', query: { tab: 'comments', dataset: datasetId, comment: reference.commentId } }">
                {{ references ? '评论' : '查看评论' }} #{{ reference.commentId }}
              </Button>
              <Button v-if="reference.sourceUrl && /^https?:\/\//i.test(reference.sourceUrl)" size="sm" :href="reference.sourceUrl" target="_blank" rel="noopener noreferrer">外部原文</Button>
            </div>
            <p v-if="reference.content" class="wrap-anywhere text-xs leading-relaxed text-ink-300">{{ reference.content }}</p>
          </li>
        </ul>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.report-markdown :deep(> * + *) {
  margin-top: 0.75rem;
}

.report-markdown :deep(:is(h1, h2, h3, h4, h5, h6)) {
  font-weight: 600;
  line-height: 1.35;
}

.report-markdown :deep(h1) { font-size: 1.375rem; }
.report-markdown :deep(h2) { font-size: 1.125rem; }
.report-markdown :deep(h3) { font-size: 1rem; }

.report-markdown :deep(:is(ul, ol)) { padding-inline-start: 1.5rem; }
.report-markdown :deep(ul) { list-style: disc; }
.report-markdown :deep(ol) { list-style: decimal; }

.report-markdown :deep(blockquote) {
  border-inline-start: 3px solid var(--color-ink-700);
  padding-inline-start: 0.75rem;
}

.report-markdown :deep(pre) {
  overflow-x: auto;
  border-radius: 0.5rem;
  background: var(--color-ink-950);
  padding: 0.75rem;
}

.report-markdown :deep(table) {
  display: block;
  overflow-x: auto;
}

.report-markdown :deep(:is(th, td)) {
  border: 1px solid var(--color-ink-700);
  padding: 0.375rem 0.625rem;
}
</style>
