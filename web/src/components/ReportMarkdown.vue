<script lang="ts">
import MarkdownIt from 'markdown-it'

import { buttonBase, buttonLinkLayout, buttonLinkSizes, buttonVariants } from '@/components/ui/buttonStyles'

const markdown = new MarkdownIt({ html: false, breaks: true }).disable('image')
markdown.renderer.rules.link_open = (tokens, index, options, _env, renderer) => {
  tokens[index].attrJoin('class', `${buttonBase} ${buttonVariants.outline} ${buttonLinkSizes.sm} ${buttonLinkLayout}`)
  return renderer.renderToken(tokens, index, options)
}
</script>

<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ content: string }>()
const rendered = computed(() => markdown.render(props.content))
</script>

<template>
  <!-- markdown-it escapes raw HTML and validates link destinations. -->
  <!-- eslint-disable-next-line vue/no-v-html -->
  <article class="report-markdown wrap-anywhere text-sm leading-relaxed text-ink-200" v-html="rendered" />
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
