<script setup lang="ts">
/**
 * 📘 SettingsView.vue —— 取代 src/views/SettingsPage.tsx
 *
 * 设置页：AI 服务配置（baseUrl / apiKey / model / temperature，zod 字段级校验）。
 * 相比 React 版的差异：
 * - `useSettings()`（zustand hook）→ `useSettingsStore()`（Pinia store），保存走 `settings.update(partial)`；
 * - 表单草稿 `useState` → `reactive`，`setDraft({ ...draft, x })` 对应 `Object.assign(draft, { x })`；
 * - 校验结果 `parsed` / `errs` 在 React 里是每次渲染重算的普通变量，Vue 里改为 `computed`（随草稿自动重算）；
 * - `value` + `onChange` → `v-model`；文案、Tailwind class 与原 TSX 逐字一致。
 */
import { FlaskConical, KeyRound, ShieldCheck } from 'lucide-vue-next'
import { computed, reactive } from 'vue'
import { toast } from 'vue-sonner'

import { Button, Card, CardHeader, Field, Input, PageHeader } from '@/components/ui'
import { useDemoMode } from '@/composables/useDemoMode'
import { useWikiEmbedding } from '@/composables/useWikiEmbedding'
import { aiSettingsSchema, fieldErrors } from '@/lib/validation'
import { useSettingsStore } from '@/stores/settings'

const settings = useSettingsStore()
const demoMode = useDemoMode()
const { localModel, isPending: embeddingPending } = useWikiEmbedding()
const draft = reactive({
  baseUrl: settings.baseUrl,
  apiKey: settings.apiKey,
  model: settings.model,
  temperature: settings.temperature,
  embeddingModel: settings.embeddingModel,
})

// zod 字段级校验（语义与原手写 ASCII 检查一致，并覆盖长度/范围）
const parsed = computed(() => aiSettingsSchema.safeParse(draft))
const errs = computed(() => {
  const result = parsed.value
  return result.success ? {} : fieldErrors(result.error)
})
const keyInvalid = computed(() => !!errs.value.apiKey)
const urlInvalid = computed(() => !!errs.value.baseUrl)

const save = () => {
  const result = parsed.value
  if (!result.success) return
  const { apiKey, baseUrl, model, temperature } = result.data
  // key 去掉所有空白（sk- 格式），其余字段已由 schema trim / 范围校验
  const cleanKey = apiKey.replace(/\s+/g, '')
  const saved = {
    apiKey: cleanKey,
    baseUrl,
    model,
    temperature,
    embeddingModel: draft.embeddingModel.trim(),
  }
  settings.update(saved)
  Object.assign(draft, saved)
  toast.success('AI 服务设置已保存')
}

// temperature 输入：空字符串按 0 处理，NaN 时保持原值（避免非法值进入状态）
const setTemperature = (v: string | number | undefined) => {
  const n = v === '' || v === undefined ? 0 : Number(v)
  draft.temperature = Number.isFinite(n) ? n : draft.temperature
}
</script>

<template>
  <div class="mx-auto max-w-xl px-6 py-8">
    <PageHeader title="设置" desc="演示模式与 AI 服务配置" />

    <Card id="demo-mode" class="mt-6">
      <CardHeader title="演示模式">
        <template #icon><FlaskConical :size="15" /></template>
      </CardHeader>
      <label class="flex cursor-pointer items-center justify-between gap-4 p-5">
        <span class="min-w-0">
          <span class="block text-sm font-medium text-ink-100">启用演示模式</span>
          <span id="demo-mode-description" class="mt-1 block text-xs leading-5 text-ink-400">
            在监控台显示评论重放。管理员也可在导入页创建内置场景。设置保存在当前浏览器。
          </span>
        </span>
        <input
          v-model="demoMode"
          type="checkbox"
          role="switch"
          aria-label="启用演示模式"
          aria-describedby="demo-mode-description"
          class="peer sr-only"
        />
        <span
          aria-hidden="true"
          class="relative h-6 w-11 shrink-0 rounded-full border border-ink-600 bg-ink-800 transition-colors after:absolute after:top-0.5 after:left-0.5 after:h-4 after:w-4 after:rounded-full after:bg-ink-300 after:transition-transform peer-checked:border-accent-500 peer-checked:bg-accent-500 peer-checked:after:translate-x-5 peer-checked:after:bg-ink-950 peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-accent-500"
        />
      </label>
    </Card>

    <Card class="mt-6">
      <CardHeader title="AI 服务">
        <template #icon>
          <KeyRound :size="15" />
        </template>
        <template #extra>
          <span class="flex items-center gap-1.5 text-xs text-ink-400">
            <ShieldCheck :size="12" />
            设置保存在本浏览器
          </span>
        </template>
      </CardHeader>
      <div class="space-y-4 p-5">
        <Field
          label="API Base URL"
          hint="兼容 OpenAI 协议即可，如 DeepSeek 填 https://api.deepseek.com/v1"
          :error="urlInvalid ? 'Base URL 含非 ASCII 字符，请检查' : undefined"
        >
          <Input v-model="draft.baseUrl" placeholder="https://api.openai.com/v1" />
        </Field>
        <Field
          label="API Key"
          hint="分析任务期间后端会加密暂存 Key，任务结束后删除"
          :error="keyInvalid ? 'key 混入了非 ASCII 字符，只保留 sk-... 那段' : undefined"
        >
          <Input v-model="draft.apiKey" type="password" placeholder="sk-..." />
        </Field>
        <div class="grid grid-cols-2 gap-3">
          <Field label="模型">
            <Input v-model="draft.model" placeholder="gpt-4o-mini" />
          </Field>
          <Field label="temperature">
            <Input
              type="number"
              step="0.1"
              min="0"
              max="2"
              :model-value="draft.temperature"
              @update:model-value="setTemperature"
            />
          </Field>
        </div>
        <p v-if="localModel" class="text-sm text-ink-300">Wiki 向量模型使用本地 {{ localModel }}</p>
        <Field
          v-else-if="!embeddingPending"
          label="向量模型"
          hint="用于 Wiki 语义搜索与复发匹配，填写当前 AI 服务支持的 Embeddings 模型 ID。"
        >
          <Input v-model="draft.embeddingModel" maxlength="128" placeholder="选填" />
        </Field>
        <div class="flex items-center gap-3 pt-1">
          <Button variant="primary" :disabled="keyInvalid || urlInvalid" @click="save">
            保存设置
          </Button>
        </div>
      </div>
    </Card>
  </div>
</template>
