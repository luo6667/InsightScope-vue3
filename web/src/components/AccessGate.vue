<script setup lang="ts">
import { Loader2, Lock } from 'lucide-vue-next'
import { onMounted, onUnmounted, ref } from 'vue'

import { Button, Card, Field, Input } from '@/components/ui'
import { useInvalidateDataset } from '@/composables/useInvalidateDataset'
import { clearSession, type SessionUser, setSession, UNAUTHORIZED_EVENT } from '@/lib/auth'
import { API_BASE } from '@/lib/env'
import { refreshSocketAuth } from '@/lib/socket'

type GateState = 'checking' | 'locked' | 'open'
const gate = ref<GateState>('checking')
const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)
const setupRequired = ref(false)
const invalidate = useInvalidateDataset()
let cancelled = false

onMounted(async () => {
  try {
    const status = await fetch(`${API_BASE}/auth/status`, { credentials: 'include' })
    if (!status.ok) throw new Error('账号服务暂不可用')
    const info = (await status.json()) as { setupRequired?: boolean; user?: SessionUser; csrfToken?: string }
    setupRequired.value = Boolean(info.setupRequired)
    if (setupRequired.value) {
      gate.value = 'locked'
      return
    }
    if (cancelled) return
    if (!info.user || !info.csrfToken) {
      gate.value = 'locked'
      return
    }
    setSession(info.user, info.csrfToken)
    gate.value = 'open'
  } catch {
    if (!cancelled) {
      gate.value = 'locked'
      error.value = '无法连接后端，请确认服务已启动'
    }
  }
})

const onUnauthorized = () => { gate.value = 'locked' }
onMounted(() => window.addEventListener(UNAUTHORIZED_EVENT, onUnauthorized))
onUnmounted(() => {
  cancelled = true
  window.removeEventListener(UNAUTHORIZED_EVENT, onUnauthorized)
})

const submit = async () => {
  if (!username.value.trim() || !password.value || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const response = await fetch(`${API_BASE}/auth/login`, {
      method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ username: username.value.trim(), password: password.value }),
    })
    if (!response.ok) {
      error.value = response.status === 401 ? '账号或密码错误' : '登录失败，请稍后重试'
      return
    }
    const session = (await response.json()) as { user: SessionUser; csrfToken: string }
    setSession(session.user, session.csrfToken)
    password.value = ''
    refreshSocketAuth()
    invalidate.all()
    gate.value = 'open'
  } catch {
    clearSession()
    error.value = '无法连接后端，请确认服务已启动'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div v-if="gate === 'checking'" class="fixed inset-0 z-[100] flex items-center justify-center bg-ink-950/90">
    <Loader2 :size="22" class="animate-spin text-ink-400" />
  </div>
  <slot v-else-if="gate === 'open'" />
  <div v-else class="fixed inset-0 z-[100] flex items-center justify-center bg-ink-950/90 px-6">
    <Card class="w-full max-w-sm p-6">
      <div class="flex items-center gap-3">
        <span class="flex h-10 w-10 items-center justify-center rounded-xl bg-accent-500/15 text-accent-400"><Lock :size="18" /></span>
        <div>
          <div class="text-[15px] font-semibold text-ink-100">登录 InsightScope</div>
          <div class="text-xs text-ink-400">使用管理员分配的个人账号</div>
        </div>
      </div>
      <p v-if="setupRequired" class="mt-5 text-sm text-ink-300">尚未创建管理员。请在 go-backend 目录运行 <code>go run ./cmd/create-admin</code>。</p>
      <form v-else class="mt-5 space-y-4" @submit.prevent="submit">
        <Field label="账号"><Input v-model="username" autofocus autocomplete="username" placeholder="输入账号" /></Field>
        <Field label="密码"><Input v-model="password" type="password" autocomplete="current-password" placeholder="输入密码" /></Field>
        <div v-if="error" role="alert" class="text-[13px] text-red-400">{{ error }}</div>
        <Button variant="primary" class="w-full" :disabled="!username.trim() || !password || busy">
          <Loader2 v-if="busy" :size="15" class="animate-spin" />{{ busy ? '登录中…' : '登录' }}
        </Button>
      </form>
    </Card>
  </div>
</template>
