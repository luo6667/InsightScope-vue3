<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{ content: string; hideTitle?: boolean }>()
const unescape = (text: string) => text.replace(/\\([\\<>#*_[\]`!~|+=-])/g, '$1')
// The server emits a fixed heading structure and escapes the content. All
// sections use Vue text bindings, including any HTML pasted into the editor.
const sections = computed(() =>
  props.content.split(/^## /m).map((section, index) => {
    const [heading, ...lines] = section.trim().split('\n')
    return {
      title: unescape(index === 0 ? (heading ?? '').replace(/^# /, '') : (heading ?? '')),
      body: unescape(lines.join('\n').trim()),
    }
  }),
)
</script>

<template>
  <section v-if="content" class="space-y-6 break-words">
    <template v-for="(section, index) in sections" :key="index">
      <h2 v-if="index === 0 && !hideTitle" class="text-xl font-semibold text-ink-100">
        {{ section.title }}
      </h2>
      <div v-if="index > 0">
        <h3 class="text-sm font-semibold text-ink-100">{{ section.title }}</h3>
        <p class="mt-2 whitespace-pre-wrap text-sm leading-7 text-ink-300">{{ section.body }}</p>
      </div>
    </template>
  </section>
</template>
