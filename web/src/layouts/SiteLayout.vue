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
  BrainCircuit,
  CheckCheck,
  Database,
  FileText,
  Gauge,
  Layers3,
  LogOut,
  MessageSquare,
  Moon,
  Radar,
  Settings,
  Sun,
  Upload,
  UserRound,
  Users,
} from 'lucide-vue-next'
import { motion } from 'motion-v'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'

import { http } from '@/api/client'
import { useDatasets } from '@/composables/useData'
import { useTheme } from '@/composables/useTheme'
import IslandItem from '@/layouts/IslandItem.vue'
import { clearSession, getCurrentUser, SESSION_CHANGED_EVENT, UNAUTHORIZED_EVENT } from '@/lib/auth'
import { disconnectSocket, getSocket } from '@/lib/socket'

interface NavItem {
  to: string
  label: string
  icon: typeof Database
  mobile?: boolean
}

// 前五项属于「数据」分组，其余归「洞察」。
// 评论浏览紧跟「导入数据」，同属数据链路（导入 → 浏览/检索 → 监控）。
const nav: NavItem[] = [
  { to: '/problems', label: '问题处理', icon: Layers3, mobile: true },
  { to: '/wiki', label: '知识 Wiki', icon: BookOpen, mobile: true },
  { to: '/datasets', label: '数据集', icon: Database, mobile: true },
  { to: '/import', label: '导入数据', icon: Upload },
  { to: '/comments', label: '评论浏览', icon: MessageSquare },
  { to: '/dashboard', label: '监控台', icon: Gauge, mobile: true },
  { to: '/analysis', label: '智能分析', icon: BrainCircuit },
  { to: '/reports', label: '舆情报告', icon: FileText },
  { to: '/alerts', label: '告警中心', icon: Bell },
]

const route = useRoute()
const { data: datasets } = useDatasets()
const { theme, toggleTheme } = useTheme()
const currentUser = ref(getCurrentUser())
const syncUser = () => {
  currentUser.value = getCurrentUser()
}
onMounted(() => {
  window.addEventListener(SESSION_CHANGED_EVENT, syncUser)
  if (currentUser.value) getSocket()
})
onUnmounted(() => window.removeEventListener(SESSION_CHANGED_EVENT, syncUser))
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
const insightNav = nav.slice(5)
const canAccessQuality = computed(() => route.matched.length > 0 && (currentUser.value?.role === 'admin' || (datasets.value?.some(dataset => dataset.permissions?.includes('view') && dataset.permissions?.includes('manage_problems')) ?? false)))
const qualityHref = computed(() => typeof route.query.dataset === 'string' ? `/quality?dataset=${encodeURIComponent(route.query.dataset)}` : '/quality')
const dataNav = computed(() =>
  nav
    .slice(0, 5)
    .filter(
      (item) =>
        item.to !== '/import' ||
        currentUser.value?.role === 'admin' ||
        datasets.value?.some((dataset) => dataset.permissions?.includes('append_import')),
    ),
)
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
            数据
          </div>
          <div class="nav-list flex flex-col gap-2">
            <IslandItem
              v-for="item in dataNav"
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
            />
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
          v-if="canAccessQuality"
          :to="qualityHref"
          label="归类评估"
          :icon="CheckCheck"
          :active="isActive('/quality')"
        />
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
        <RouterLink v-if="canAccessQuality" :to="qualityHref" class="flex flex-col items-center gap-0.5 rounded-lg px-1.5 py-1 text-[10px] min-[390px]:px-3" :class="isActive('/quality') ? 'text-accent-600 dark:text-accent-400' : 'text-ink-400'">
          <CheckCheck :size="18" :stroke-width="2" />质检
        </RouterLink>
        <button
          class="flex flex-col items-center gap-0.5 rounded-lg px-1.5 py-1 text-[10px] text-ink-400 min-[390px]:px-3"
          @click="toggleTheme"
        >
          <Sun v-if="theme === 'dark'" :size="18" />
          <Moon v-else :size="18" />
          主题
        </button>
      </div>
    </nav>

    <!-- 内容区（路由切换淡入，key=当前路径，对应 React 版 key={pathname}） -->
    <main class="px-4 pb-24 pt-2 sm:px-6 lg:pl-72 lg:pb-6">
      <motion.div
        :key="route.path"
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
