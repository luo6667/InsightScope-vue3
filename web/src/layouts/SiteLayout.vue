<script setup lang="ts">
/**
 * 📘 SiteLayout.vue —— 取代 app/(site)/layout.tsx
 *
 * 主站布局：桌面悬浮岛导航 + 移动端底部 Tab + 内容区路由淡入。
 * React → Vue 的对应关系：
 * - next/link 的 <Link> → vue-router 的 <RouterLink>（全局注册，无需 import）；
 * - usePathname() → useRoute().path；
 * - motion/react 的 motion.div/motion.span + layoutId → motion-v（同名 API）；
 * - lucide-react 图标 → lucide-vue-next（同名图标、同名 props）。
 */
import {
  Bell,
  BookOpen,
  Database,
  FileText,
  Gauge,
  Layers3,
  LogOut,
  Moon,
  MoreHorizontal,
  Radar,
  Settings,
  Sun,
  UserRound,
  Users,
} from 'lucide-vue-next'
import { motion } from 'motion-v'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { toast } from 'vue-sonner'

import { http } from '@/api/client'
import { useCurrentDataset } from '@/composables/useCurrentDataset'
import { useAlerts } from '@/composables/useData'
import { useDatasetSocket } from '@/composables/useDatasetSocket'
import { useInvalidateDataset } from '@/composables/useInvalidateDataset'
import { useTheme } from '@/composables/useTheme'
import AlertBadge from '@/layouts/AlertBadge.vue'
import IslandItem from '@/layouts/IslandItem.vue'
import { clearSession, getCurrentUser, SESSION_CHANGED_EVENT, UNAUTHORIZED_EVENT } from '@/lib/auth'
import { disconnectSocket, getSocket } from '@/lib/socket'

interface NavItem {
  to: string
  label: string
  icon: typeof Database
  mobile?: boolean
}

// 前三项属于「工作区」分组，其余归「洞察」。
const nav: NavItem[] = [
  { to: '/problems', label: '问题处理', icon: Layers3, mobile: true },
  { to: '/wiki', label: '知识 Wiki', icon: BookOpen, mobile: true },
  { to: '/data', label: '数据', icon: Database, mobile: true },
  { to: '/dashboard', label: '监控台', icon: Gauge, mobile: true },
  { to: '/reports', label: '舆情报告', icon: FileText },
  { to: '/alerts', label: '告警中心', icon: Bell },
]

const route = useRoute()
const router = useRouter()
const isCommentsTab = computed(() => route.name === 'data' && route.query.tab === 'comments')
const { theme, toggleTheme } = useTheme()
const currentUser = ref(getCurrentUser())
const { datasetId } = useCurrentDataset()
const { unacknowledged } = useAlerts(datasetId)
const invalidate = useInvalidateDataset()

useDatasetSocket(datasetId, {
  connect: () => invalidate.alerts(datasetId.value),
  'alert:new': (event) => {
    if (!event || typeof event !== 'object' || !('datasetId' in event) ||
      event.datasetId !== datasetId.value ||
      !('id' in event) || typeof event.id !== 'string' ||
      !('message' in event) || typeof event.message !== 'string') return
    const { id, datasetId: alertDatasetId, message } = event
    invalidate.alerts(alertDatasetId)
    toast.warning('告警已触发', {
      id: `dataset-alert:${id}`,
      description: message,
      duration: 10000,
      position: 'top-center',
      class: 'dataset-alert-toast',
      closeButton: true,
      closeButtonPosition: 'top-right',
      action: {
        label: '查看告警',
        onClick: () => { void router.push({ name: 'alerts', query: { dataset: alertDatasetId } }) },
      },
    })
  },
})

const syncUser = () => {
  currentUser.value = getCurrentUser()
}
onMounted(() => {
  window.addEventListener(SESSION_CHANGED_EVENT, syncUser)
  if (currentUser.value) getSocket()
})
const dismissAlertToasts = () => {
  for (const entry of toast.getToasts()) {
    if (typeof entry.id === 'string' && entry.id.startsWith('dataset-alert:')) toast.dismiss(entry.id)
  }
}
watch(datasetId, dismissAlertToasts)
onUnmounted(() => {
  window.removeEventListener(SESSION_CHANGED_EVENT, syncUser)
  dismissAlertToasts()
})
const logout = async () => {
  try {
    await http.post('/auth/logout')
  } catch {
    /* Server may already have expired the session. */
  }
  disconnectSocket()
  clearSession()
  window.dispatchEvent(new Event(UNAUTHORIZED_EVENT))
}

const mobileNav = computed(() => nav.filter((n) => n.mobile))
const mobileMore = nav.filter((item) => !item.mobile)
const moreOpen = ref(false)
watch(() => route.fullPath, () => { moreOpen.value = false })
const insightNav = nav.slice(3)
const workspaceNav = nav.slice(0, 3)
const isActive = (to: string) => route.path === to || (to === '/wiki' && route.path.startsWith('/wiki/'))
</script>

<template>
  <div class="min-h-[100dvh]">
    <!-- 桌面悬浮岛（lg 以上） -->
    <nav
      aria-label="主导航"
      class="desktop-nav island-glass fixed left-6 top-1/2 z-50 hidden max-h-[calc(100dvh-2.5rem)] w-56 -translate-y-1/2 flex-col overflow-y-auto overscroll-contain rounded-3xl py-4 [scrollbar-width:thin] lg:flex"
    >
      <div class="nav-brand flex shrink-0 items-center gap-3 border-b border-ink-800/80 px-4 pb-3">
        <span
          class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-accent-400 to-accent-600 text-accent-950 shadow-[0_4px_14px_-4px_rgba(245,158,11,0.55)]"
        >
          <Radar :size="18" :stroke-width="2.4" />
        </span>
        <div class="min-w-0">
          <div class="text-[15px] font-semibold tracking-tight text-ink-100">舆情雷达</div>
          <div class="text-[11.5px] text-ink-400">InsightScope</div>
        </div>
      </div>

      <div class="nav-groups flex shrink-0 flex-col gap-3">
        <div class="nav-section px-2.5">
          <div
            class="nav-group-title"
          >
            工作区
          </div>
          <div class="nav-list flex flex-col gap-2">
            <IslandItem
              v-for="item in workspaceNav"
              :key="item.to"
              :to="item.to"
              :label="item.label"
              :icon="item.icon"
              :active="isActive(item.to)"
            />
          </div>
        </div>

        <div class="nav-section px-2.5">
          <div
            class="nav-group-title"
          >
            洞察
          </div>
          <div class="nav-list flex flex-col gap-2">
            <IslandItem
              v-for="item in insightNav"
              :key="item.to"
              :to="item.to"
              :label="item.label"
              :icon="item.icon"
              :active="isActive(item.to)"
            >
              <AlertBadge v-if="item.to === '/alerts'" :count="unacknowledged" class="ml-auto" />
            </IslandItem>
          </div>
        </div>
      </div>

      <div class="nav-footer mt-3 shrink-0 border-t border-ink-800/80 px-2.5">
        <div class="nav-group-title">管理</div>
        <div v-if="currentUser" aria-label="当前账号" class="nav-account mb-2 flex items-center gap-3 rounded-xl border border-accent-500/20 bg-accent-500/8 px-3 py-3">
          <span class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-accent-500/15 text-accent-500"><UserRound :size="20" /></span>
          <div class="min-w-0">
            <p class="truncate text-[15px] font-semibold leading-5 text-ink-100" :title="currentUser.displayName">{{ currentUser.displayName }}</p>
            <p class="mt-1 text-xs font-medium text-ink-400">{{ currentUser.role === 'admin' ? '管理员' : '普通员工' }}</p>
          </div>
        </div>
        <IslandItem
          v-if="currentUser?.role === 'admin'"
          to="/users"
          label="成员管理"
          :icon="Users"
          :active="isActive('/users')"
        />
        <div class="flex items-center gap-1.5">
          <RouterLink to="/settings" class="flex-1">
            <span
              class="nav-settings flex items-center gap-3 rounded-xl px-3.5 py-2.5 text-sm transition-all duration-150"
              :class="
                isActive('/settings')
                  ? 'bg-accent-500/12 font-medium text-accent-300'
                  : 'text-ink-400 hover:bg-ink-800/60 hover:text-ink-200'
              "
            >
              <Settings :size="17" :stroke-width="2" />
              设置
            </span>
          </RouterLink>
          <button
            :title="theme === 'dark' ? '切换浅色' : '切换深色'"
            class="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl border border-ink-700 text-ink-400 transition-colors hover:text-accent-600 dark:hover:text-accent-400"
            @click="toggleTheme"
          >
            <Sun v-if="theme === 'dark'" :size="15" />
            <Moon v-else :size="15" />
          </button>
        </div>
        <button
          class="nav-logout mt-2 flex w-full items-center gap-3 rounded-xl px-3.5 py-2 text-sm text-ink-400 hover:bg-ink-800/60 hover:text-ink-200"
          @click="logout"
        >
          <LogOut :size="17" />退出登录
        </button>
      </div>
    </nav>

    <!-- 移动端底部 Tab（lg 以下） -->
    <nav aria-label="移动导航" class="island-glass fixed bottom-3 left-3 right-3 z-50 rounded-2xl px-2 py-2 lg:hidden">
      <div class="flex items-center justify-around">
        <RouterLink
          v-for="item in mobileNav"
          :key="item.to"
          :to="item.to"
          class="flex flex-col items-center gap-0.5 whitespace-nowrap rounded-lg px-1.5 py-1 text-[10px] min-[390px]:px-3"
          :class="isActive(item.to) ? 'text-accent-600 dark:text-accent-400' : 'text-ink-400'"
        >
          <component :is="item.icon" :size="18" :stroke-width="2" />
          {{ item.label }}
        </RouterLink>
        <button
          type="button"
          class="flex flex-col items-center gap-0.5 rounded-lg px-1.5 py-1 text-[10px] min-[390px]:px-3"
          :class="moreOpen || mobileMore.some(item => isActive(item.to)) || isActive('/settings') || isActive('/users') ? 'text-accent-600 dark:text-accent-400' : 'text-ink-400'"
          :aria-expanded="moreOpen"
          aria-controls="mobile-more-links"
          @click="moreOpen = !moreOpen"
        >
          <span class="relative">
            <MoreHorizontal :size="18" />
            <AlertBadge v-if="!moreOpen" :count="unacknowledged" class="absolute -right-2.5 -top-2" />
          </span>
          更多
        </button>
        <button
          class="flex flex-col items-center gap-0.5 rounded-lg px-1.5 py-1 text-[10px] text-ink-400 min-[390px]:px-3"
          @click="toggleTheme"
        >
          <Sun v-if="theme === 'dark'" :size="18" />
          <Moon v-else :size="18" />
          主题
        </button>
      </div>
      <div
        v-show="moreOpen"
        id="mobile-more-links"
        class="absolute bottom-full right-0 mb-2 grid w-44 gap-1 rounded-2xl border border-ink-700 bg-ink-900 p-2 shadow-xl"
        @keydown.esc="moreOpen = false"
      >
        <RouterLink v-for="item in mobileMore" :key="item.to" :to="item.to" class="flex items-center gap-2 rounded-lg px-3 py-2 text-sm text-ink-100 hover:bg-ink-800" @click="moreOpen = false">
          <component :is="item.icon" :size="16" />{{ item.label }}
          <AlertBadge v-if="item.to === '/alerts'" :count="unacknowledged" class="ml-auto" />
        </RouterLink>
        <RouterLink to="/settings" class="flex items-center gap-2 rounded-lg px-3 py-2 text-sm text-ink-100 hover:bg-ink-800" @click="moreOpen = false">
          <Settings :size="16" />设置
        </RouterLink>
        <RouterLink v-if="currentUser?.role === 'admin'" to="/users" class="flex items-center gap-2 rounded-lg px-3 py-2 text-sm text-ink-100 hover:bg-ink-800" @click="moreOpen = false">
          <Users :size="16" />成员管理
        </RouterLink>
      </div>
    </nav>

    <!-- 内容区（路由切换淡入，key=当前路径，对应 React 版 key={pathname}） -->
    <main
      class="px-4 pb-24 pt-2 sm:px-6 lg:pl-72 lg:pb-6"
      :class="{ 'h-dvh overflow-clip': isCommentsTab }"
    >
      <motion.div
        :key="route.path"
        :class="{ 'h-full': isCommentsTab }"
        :initial="{ opacity: 0, y: 8 }"
        :animate="{ opacity: 1, y: 0 }"
        :transition="{ duration: 0.18, ease: 'easeOut' }"
      >
        <slot />
      </motion.div>
    </main>
  </div>
</template>

<style scoped>
:global([data-sonner-toast].dataset-alert-toast[data-styled='true']) {
  padding: 18px;
  font-size: 14px;
}

@media (min-width: 601px) {
  :global([data-sonner-toast].dataset-alert-toast[data-styled='true']) {
    left: 50%;
    width: 26rem;
    translate: -50% 0;
  }
}

.nav-group-title {
  padding: 0.75rem 0.875rem 0.5rem;
  font-size: 0.875rem;
  font-weight: 600;
  line-height: 1.25rem;
  letter-spacing: 0.08em;
  color: var(--ink-400);
}

@media (min-width: 1024px) and (max-height: 850px) {
  .nav-list {
    gap: 0.125rem;
  }
}

@media (min-width: 1024px) and (max-height: 720px) {
  .desktop-nav {
    padding-top: 0.5rem;
    padding-bottom: 0.5rem;
  }

  .nav-brand {
    padding-bottom: 0.5rem;
  }

  .nav-group-title {
    padding-top: 0.25rem;
    padding-bottom: 0.25rem;
  }

  .desktop-nav :deep(.nav-item > span),
  .nav-settings,
  .nav-logout {
    padding-top: 0.375rem;
    padding-bottom: 0.375rem;
  }

  .nav-footer {
    padding-top: 0.25rem;
  }

  .nav-account {
    padding-top: 0.5rem;
    padding-bottom: 0.5rem;
  }

  .nav-logout {
    margin-top: 0.125rem;
  }
}

@media (min-width: 1024px) and (max-height: 560px) {
  .nav-list {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .nav-list :deep(.nav-item > span) {
    justify-content: center;
    padding-right: 0.25rem;
    padding-left: 0.25rem;
  }

  .nav-list :deep(.nav-icon) {
    display: none;
  }
}

</style>
