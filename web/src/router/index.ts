import { createRouter, createWebHistory } from 'vue-router'

/**
 * 📘 router/index.ts —— 取代 Next 的 App Router 文件路由
 *
 * 对应关系（旧 app/(site)/<name>/page.tsx 只是 200B 的薄壳，真正内容在 src/views/*.tsx）：
 *   /data      → views/DataView.vue（数据集概览、导入、评论）
 *   /dashboard → views/DashboardView.vue
 *   /problems → views/ProblemsView.vue（问题处理与分析任务）
 *   /reports   → views/ReportsView.vue
 *   /alerts    → views/AlertCenterView.vue
 *   /settings  → views/SettingsView.vue
 *   兜底        → views/NotFoundView.vue（对应 app/not-found.tsx）
 *
 * 视图全部改为动态 import：配合 App.vue 里 <Suspense> + PageLoading 的骨架屏，
 * 等价于 Next 时代 app/(site)/loading.tsx 的路由级 loading，同时天然做了代码分割。
 */
const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', redirect: '/problems' },
    {
      path: '/data',
      name: 'data',
      component: () => import('@/views/DataView.vue'),
      meta: { title: '数据' },
    },
    {
      path: '/datasets',
      name: 'datasets',
      redirect: ({ query, hash }) => ({ name: 'data', query, hash }),
    },
    {
      path: '/import',
      name: 'import',
      redirect: ({ query, hash }) => ({ name: 'data', query: { ...query, tab: 'import' }, hash }),
    },
    {
      path: '/comments',
      name: 'comments',
      redirect: ({ query, hash }) => ({ name: 'data', query: { ...query, tab: 'comments' }, hash }),
    },
    {
      path: '/problems',
      name: 'problems',
      component: () => import('@/views/ProblemsView.vue'),
      meta: { title: '问题处理' },
    },
    {
      path: '/quality',
      name: 'quality',
      redirect: ({ query, hash }) => ({ name: 'problems', query: { ...query, tab: 'quality' }, hash }),
    },
    {
      path: '/wiki',
      name: 'wiki',
      component: () => import('@/views/WikiListView.vue'),
      meta: { title: '知识 Wiki' },
    },
    {
      path: '/wiki/:slug',
      name: 'wiki-detail',
      component: () => import('@/views/WikiDetailView.vue'),
      meta: { title: '知识 Wiki' },
    },
    {
      path: '/wiki/review/:id',
      name: 'wiki-review',
      component: () => import('@/views/WikiReviewView.vue'),
      meta: { title: '审核 Wiki' },
    },
    {
      path: '/dashboard',
      name: 'dashboard',
      component: () => import('@/views/DashboardView.vue'),
      meta: { title: '监控台' },
    },
    {
      path: '/analysis',
      name: 'analysis',
      redirect: ({ query, hash }) => ({ name: 'problems', query, hash: hash || '#workflow-task' }),
    },
    {
      path: '/reports',
      name: 'reports',
      component: () => import('@/views/ReportsView.vue'),
      meta: { title: '舆情报告' },
    },
    {
      path: '/alerts',
      name: 'alerts',
      component: () => import('@/views/AlertCenterView.vue'),
      meta: { title: '告警中心' },
    },
    {
      path: '/settings',
      name: 'settings',
      component: () => import('@/views/SettingsView.vue'),
      meta: { title: '设置' },
    },
    {
      path: '/users',
      name: 'users',
      component: () => import('@/views/UsersView.vue'),
      meta: { title: '成员管理' },
    },
    {
      path: '/:pathMatch(.*)*',
      name: 'not-found',
      component: () => import('@/views/NotFoundView.vue'),
      meta: { title: '页面不存在' },
    },
  ],
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition
    if (to.name === 'problems' && to.hash === '#workflow-task' && document.getElementById('workflow-task')) {
      return { el: to.hash, top: 16 }
    }
    // 仅切换查询参数时保留页面滚动位置。
    if (to.path === from.path) return false
    return { top: 0 }
  },
})

// 对应 Next 的 metadata.title（document.title 随路由更新）
router.afterEach((to) => {
  const title = to.meta.title as string | undefined
  document.title = title ? `${title} · 舆情雷达 InsightScope` : '舆情雷达 InsightScope'
})

export default router
