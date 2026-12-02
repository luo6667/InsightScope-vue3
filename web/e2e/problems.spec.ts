import { expect, test } from '@playwright/test'

const user = { id: '1', username: 'test', displayName: '测试用户', role: 'admin', active: true }
const cards = [
  { id: '1', datasetId: '7', title: '物流问题', kind: 'problem', status: 'pending', priority: 'medium', note: '', commentCount: 0, recentCount: 0, assigneeId: null, dueAt: null, overdue: false, resolvedAt: null, effectiveAt: null, recurrenceAt: null, recurrenceCommentId: null },
  { id: '2', datasetId: '7', title: '好评', kind: 'praise', status: 'pending', priority: 'medium', note: '', commentCount: 0, recentCount: 0, assigneeId: null, dueAt: null, overdue: false, resolvedAt: null, effectiveAt: null, recurrenceAt: null, recurrenceCommentId: null },
  { id: '3', datasetId: '7', title: '发货问题', kind: 'problem', status: 'pending', priority: 'medium', note: '', commentCount: 1, recentCount: 0, assigneeId: null, dueAt: null, overdue: false, resolvedAt: null, effectiveAt: null, recurrenceAt: null, recurrenceCommentId: null },
]
const comments = [{ id: '10', content: '物流很慢', author: 'A' }, { id: '11', content: '体验很好', author: 'B' }]

test.beforeEach(async ({ page }) => {
  await page.route('**/socket.io/**', (route) => route.abort())
  await page.routeWebSocket('**/socket.io/**', (socket) => socket.close())
  await page.addInitScript(() => localStorage.setItem('insight-ai-settings:1', JSON.stringify({ baseUrl: 'https://example.com/v1', apiKey: 'test-key', model: 'mock', temperature: 0.2 })))
  await page.route('**/api/**', async (route) => {
    const path = new URL(route.request().url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    const method = route.request().method()
    if (path === '/api/auth/status') return route.fulfill({ json: { user, csrfToken: 'test' } })
    if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems'] }] } })
    if (path === '/api/users') return route.fulfill({ json: { users: [user] } })
    if (path.endsWith('/analysis') && method === 'GET') return route.fulfill({ json: { job: null } })
    if (path.endsWith('/problems/unassigned')) return route.fulfill({ json: { comments, total: comments.length, page: 1 } })
    if (path.endsWith('/problems') && method === 'GET') return route.fulfill({ json: { problems: cards } })
    if (path.endsWith('/trend')) return route.fulfill({ json: { state: 'not_resolved' } })
    if (/\/problems\/\d+$/.test(path) && method === 'GET') return route.fulfill({ json: { problem: cards.find((card) => path.endsWith('/' + card.id)), comments: path.endsWith('/3') ? [comments[0]] : [], events: [], page: 1 } })
    if (path === '/api/problem-ai') {
      const results = [{ commentId: '10', kind: 'problem', problemId: '1', newTitle: '', reason: '发货慢' }, { commentId: '11', kind: 'praise', problemId: '', newTitle: '', reason: '明确好评' }]
      return route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content: JSON.stringify(results) } }] })}\n\ndata: [DONE]\n\n` })
    }
    if (path.endsWith('/suggestions/confirm')) return route.fulfill({ json: { results: [{ commentId: '10', ok: true }, { commentId: '11', ok: false, error: '请重试' }] } })
    if (path.endsWith('/problems/praise')) return route.fulfill({ json: { problem: cards[1] } })
    if (path.endsWith('/comments') && method === 'POST') return route.fulfill({ json: { ok: true } })
    if (path.endsWith('/problems/merge')) return route.fulfill({ json: { ok: true } })
    return route.fulfill({ json: {} })
  })
  await page.goto('/problems?dataset=7')
  await page.getByText('辅助操作', { exact: true }).click()
})

test('AI suggestions support filtering, select all, and partial failures', async ({ page }) => {
  await page.getByRole('button', { name: 'AI 辅助归类当前页' }).click()
  const dialog = page.getByRole('dialog', { name: 'AI 归类预览' })
  await expect(dialog).toBeVisible()
  await expect(dialog.getByText('物流很慢')).toBeVisible()
  await expect(dialog.getByText('体验很好')).toBeVisible()
  await dialog.getByLabel('筛选类型').selectOption('praise')
  await expect(dialog.getByText('物流很慢')).toBeHidden()
  await expect(dialog.getByText('体验很好')).toBeVisible()
  await dialog.getByLabel('筛选类型').selectOption('all')
  await dialog.getByRole('button', { name: '全选筛选结果' }).click()
  await expect(dialog.getByText(/已选 2 条/)).toBeVisible()
  await dialog.getByRole('button', { name: '确认勾选的建议' }).click()
  await expect(dialog.getByText(/成功 1 条，失败 1 条/)).toBeVisible()
  await expect(dialog.getByText('请重试')).toBeVisible()
})

test('automatic workflow shares progress and controls across pages', async ({ page }) => {
  const job = { id: '91', datasetId: '7', status: 'running', stage: 'classification', total: 2, analysisDone: 2, processed: 1, assigned: 1, failed: 0, unassigned: 0, attempt: 1, error: '', reportId: null as number | null }
  let started = false
  const actions: string[] = []
  page.on('dialog', (dialog) => dialog.accept())
  await page.route('**/api/datasets', (route) => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems', 'run_analysis', 'generate_reports'] }] } }))
  await page.route('**/api/datasets/7/workflows**', async (route) => {
    const path = new URL(route.request().url()).pathname
    if (path.endsWith('/current')) return route.fulfill({ json: { job: started ? job : null } })
    if (path.endsWith('/items')) return route.fulfill({ json: { items: [{ commentId: '10', content: '物流很慢', status: 'done', kind: 'problem', reason: '物流问题', error: '' }], total: 1 } })
    const action = path.split('/').at(-1)!
    actions.push(action)
    if (action === 'workflows') started = true
    if (action === 'pause') job.status = 'paused'
    if (action === 'resume') job.status = 'running'
    if (action === 'stop') job.status = 'stopped'
    if (action === 'retry') { job.status = 'running'; job.attempt++ }
    return route.fulfill({ json: { id: job.id, ok: true } })
  })
  await page.reload()
  await page.getByRole('button', { name: '一键自动分析', exact: true }).click()
  await expect(page.getByText('任务 #91 · 运行中', { exact: false })).toBeVisible()
  await expect(page.getByRole('progressbar', { name: '自动流程进度' })).toHaveAttribute('aria-valuenow', '60')
  await expect(page.getByRole('button', { name: '创建问题', exact: true })).toBeDisabled()
  await page.getByText('辅助操作', { exact: true }).click()
  await expect(page.getByRole('button', { name: 'AI 辅助归类当前页' })).toBeDisabled()
  await page.getByRole('button', { name: '暂停整个流程' }).click()
  await expect(page.getByRole('button', { name: '继续自动流程' })).toBeVisible()
  await page.goto('/analysis?dataset=7')
  await expect(page.getByText('任务 #91 · 已暂停', { exact: false })).toBeVisible()
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词', exact: false })).toBeDisabled()
  await page.getByRole('button', { name: '继续自动流程' }).click()
  await page.getByRole('button', { name: '停止自动流程' }).click()
  await expect(page.getByText('任务 #91 · 已停止', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: '重试失败或未完成部分' }).click()
  await expect(page.getByText('任务 #91 · 运行中', { exact: false })).toBeVisible()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: '查看逐条结果' }).click()
  await expect(page.getByText('物流很慢', { exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
  job.status = 'completed'; job.stage = 'done'; job.processed = 2; job.assigned = 2; job.reportId = 51
  await expect(page.getByRole('link', { name: '查看自动报告' })).toBeVisible({ timeout: 10000 })
  await page.route('**/api/datasets/7/reports', (route) => route.fulfill({ json: { reports: [{ id: '51', datasetId: '7', datasetName: '测试评论集', content: '自动分析报告已保存。\n[评论 #10](/comments?dataset=7&comment=10)', createdAt: new Date().toISOString() }] } }))
  await page.route('**/api/datasets/7/problem-reports', (route) => route.fulfill({ json: { reports: [] } }))
  await page.getByRole('link', { name: '查看自动报告' }).click()
  await expect(page.getByText('自动分析报告已保存。', { exact: false })).toBeVisible()
  await expect(page.getByRole('link', { name: '查看评论 #10' })).toHaveAttribute('href', '/comments?dataset=7&comment=10')
  expect(actions).toEqual(['workflows', 'pause', 'resume', 'stop', 'retry'])
})

test('praise tab works at a narrow viewport', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: '好评', exact: true }).first().click()
  await expect(page.getByRole('region', { name: '问题卡片列表' }).getByText('好评')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
})

test('analysis can be stopped and retried', async ({ page }) => {
  let calls = 0
  await page.route('**/api/problem-ai', async (route) => {
    calls++
    if (calls === 1) { await new Promise((resolve) => setTimeout(resolve, 1500)); await route.abort().catch(() => {}); return }
    const results = [{ commentId: '10', kind: 'problem', problemId: '1', reason: '物流' }, { commentId: '11', kind: 'praise', reason: '好评' }]
    await route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content: JSON.stringify(results) } }] })}\n\ndata: [DONE]\n\n` })
  })
  await page.getByRole('button', { name: 'AI 辅助归类当前页' }).click()
  await expect(page.getByRole('progressbar', { name: '评论分析进度' })).toBeVisible()
  await page.getByRole('button', { name: '停止分析' }).click()
  await expect(page.getByText(/分析已停止/)).toBeVisible()
  await page.getByRole('button', { name: '重试未完成项' }).click()
  await expect(page.getByRole('dialog', { name: 'AI 归类预览' }).getByText('体验很好')).toBeVisible()
})

test('malformed AI output can be retried', async ({ page }) => {
  let calls = 0
  await page.route('**/api/problem-ai', async (route) => {
    calls++
    const content = calls === 1 ? '{invalid' : JSON.stringify([{ commentId: '10', kind: 'problem', problemId: '1' }, { commentId: '11', kind: 'praise' }])
    await route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content } }] })}\n\ndata: [DONE]\n\n` })
  })
  await page.getByRole('button', { name: 'AI 辅助归类当前页' }).click()
  await expect(page.getByText(/部分评论未能分析/)).toBeVisible()
  await page.getByRole('button', { name: '重试未完成项' }).click()
  await expect(page.getByRole('dialog', { name: 'AI 归类预览' }).getByText('体验很好')).toBeVisible()
})

test('types can be merged and comments moved to praise', async ({ page }) => {
  page.on('dialog', (dialog) => dialog.accept())
  await page.getByLabel('选择要合并的类型').selectOption('3')
  await page.getByLabel('选择保留的类型').selectOption('1')
  const merged = page.waitForRequest((request) => request.url().endsWith('/problems/merge') && request.method() === 'POST')
  await page.getByRole('button', { name: '确认合并' }).click()
  expect((await merged).postDataJSON()).toMatchObject({ sourceId: '3', targetId: '1' })
  await page.getByRole('button', { name: /发货问题/ }).click()
  await expect(page.getByRole('button', { name: /发货问题/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('button', { name: /物流问题/ })).toHaveAttribute('aria-pressed', 'false')
  await expect(page.getByRole('tab', { name: /已关联/ })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('tab', { name: /未归类/ }).click()
  await page.getByRole('button', { name: /发货问题/ }).click()
  await expect(page.getByRole('tab', { name: /已关联/ })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('button', { name: '问题', exact: true }).click()
  await expect(page.getByRole('tab', { name: /已关联/ })).toHaveAttribute('aria-selected', 'true')
  const moved = page.waitForRequest((request) => request.url().endsWith('/problems/2/comments') && request.method() === 'POST')
  await page.getByRole('button', { name: '移入好评' }).click()
  expect((await moved).postDataJSON()).toMatchObject({ commentId: '10' })
})

test('measures batched AI analysis with controlled responses', async ({ page }) => {
  const rows = Array.from({ length: 20 }, (_, i) => ({ id: String(i + 100), content: `物流反馈 ${i}`, author: '测试' }))
  await page.route('**/api/datasets/7/problems/unassigned*', (route) => route.fulfill({ json: { comments: rows, total: rows.length, page: 1 } }))
  let calls = 0
  let failures = 0
  await page.route('**/api/problem-ai', async (route) => {
    calls++
    await new Promise((resolve) => setTimeout(resolve, 100))
    try {
      const input = route.request().postDataJSON() as { messages: { content: string }[] }
      const payload = JSON.parse(input.messages[1]!.content) as { comments: { id: string }[] }
      const result = payload.comments.map((row) => ({ commentId: row.id, kind: 'problem', problemId: '1', reason: '物流' }))
      await route.fulfill({ contentType: 'text/event-stream', body: `data: ${JSON.stringify({ choices: [{ delta: { content: JSON.stringify(result) } }] })}\n\ndata: [DONE]\n\n` })
    } catch (error) { failures++; throw error }
  })
  await page.reload()
  await page.getByText('辅助操作', { exact: true }).click()
  await page.getByRole('tab', { name: /未归类/ }).click()
  await expect(page.getByText('物流反馈 0')).toBeVisible()
  const start = Date.now()
  await page.getByRole('button', { name: 'AI 辅助归类当前页' }).click()
  await expect(page.getByText('分析完成，共 20 条建议。')).toBeVisible()
  console.log(`AI mock: ${Date.now() - start} ms, ${calls} batches, ${failures} failures, 100 ms simulated latency per batch`)
  expect(calls).toBe(4)
  expect(failures).toBe(0)
  const dialog = page.getByRole('dialog', { name: 'AI 归类预览' })
  const scrolling = dialog.locator('.overflow-y-auto')
  expect(await scrolling.evaluate((element) => element.scrollHeight > element.clientHeight)).toBeTruthy()
  expect(await page.locator('body').evaluate((element) => element.style.overflow)).toBe('hidden')
  await dialog.getByRole('button', { name: '关闭' }).focus()
  await page.keyboard.press('Tab')
  expect(await dialog.evaluate((element) => element.contains(document.activeElement))).toBeTruthy()
})

test('dashboard loads the deferred charts', async ({ page }) => {
  await page.route('**/api/datasets/7/stats**', (route) => route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [{ name: '物流', count: 1 }], keywords: [], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', (route) => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  const start = Date.now()
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('情感分布', { exact: true })).toBeVisible()
  await expect(page.getByText('评论趋势（按天）', { exact: true })).toBeVisible()
  console.log(`Dashboard mock: charts visible after ${Date.now() - start} ms`)
})

test('quality review can label praise before a praise category exists', async ({ page }) => {
  await page.route('**/api/datasets/7/problems', (route) => route.fulfill({ json: { problems: [cards[0]] } }))
  await page.route('**/api/datasets/7/classification-labels*', (route) => route.fulfill({ json: { items: [{ id: '9', commentId: '11', content: '体验很好', predictedProblemId: null, goldProblemId: null, reviewedAt: null }], total: 1 } }))
  await page.route('**/api/datasets/7/classification-quality', (route) => route.fulfill({ json: { labeled: 0, wrong: 0, missed: 0, positive: 0, examples: [], confusion: {}, strata: { assigned: { labeled: 0, wrong: 0 }, unassigned: { labeled: 0, missed: 0 } } } }))
  await page.goto('/quality?dataset=7')
  await page.locator('select').filter({ has: page.locator('option[value="__praise"]') }).selectOption('__praise')
  const saved = page.waitForRequest((request) => request.url().endsWith('/classification-labels/9') && request.method() === 'PATCH')
  await page.getByRole('button', { name: '确认正确归属' }).click()
  expect((await saved).postDataJSON()).toMatchObject({ goldProblemId: '2' })
})
