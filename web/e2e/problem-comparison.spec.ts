import { expect, test } from '@playwright/test'

test.use({ timezoneId: 'UTC' })

const problem = { id: '1', datasetId: '7', title: '登录问题', kind: 'problem', mergedInto: null }
const praise = { id: '2', datasetId: '7', title: '好评', kind: 'praise', mergedInto: null }
const other = { id: '3', datasetId: '7', title: '显示问题', kind: 'problem', mergedInto: null }
const overall = { total: 100, analyzed: 100, sentiment: { pos: 70, neu: 10, neg: 20 }, topics: [], keywords: [], trend: [] }
const result = { problem: { id: '1', title: '登录问题', effectiveAt: '2026-08-03T00:00:00Z' }, a: { total: 100, problemCount: 25, unassignedCount: 60, share: 0.25 }, b: { total: 200, problemCount: 0, unassignedCount: 0, share: 0 } }

test.beforeEach(async ({ page }) => {
  await page.route('**/socket.io/**', route => route.abort())
  await page.routeWebSocket('**/socket.io/**', socket => socket.close())
  await page.route('**/api/**', route => {
    const url = new URL(route.request().url())
    if (!url.pathname.startsWith('/api/')) return route.continue()
    if (url.pathname === '/api/auth/status') return route.fulfill({ json: { user: { id: '9', username: 'viewer', displayName: '只读员工', role: 'member', active: true }, csrfToken: 'test' } })
    if (url.pathname === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '对比评论集', commentCount: 100, permissions: ['view'] }, { id: '8', name: '另一评论集', commentCount: 1, permissions: ['view'] }] } })
    if (url.pathname.endsWith('/simulate')) return route.fulfill({ json: { generation: '', status: 'idle', revision: 0, speed: 5, total: 0, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null, alertCount: 0, alerts: [], liveComments: [] } })
    if (url.pathname.endsWith('/problems')) return route.fulfill({ json: { problems: [problem, praise, other] } })
    if (url.pathname.endsWith('/stats')) return route.fulfill({ json: overall })
    if (url.pathname.endsWith('/comparison')) return route.fulfill({ json: result })
    if (url.pathname.endsWith('/comments')) {
      if (!url.searchParams.has('problemId')) return route.fulfill({ json: { total: 0, comments: [], page: 1 } })
      const page = Number(url.searchParams.get('page') || '1')
      const count = page === 1 ? 20 : 5
      return route.fulfill({ json: { total: 25, page, limit: 20, comments: Array.from({ length: count }, (_, index) => ({ id: String((page - 1) * 20 + index + 10), content: `核查反馈${(page - 1) * 20 + index + 1}：` + '登录后闪退，请尽快处理。'.repeat(12), author: '反馈用户', timestamp: '2026-08-01T10:00:00Z', analyzed: true, sentiment: 'neu', sourceUrl: 'https://example.com/original' })) } })
    }
    return route.fulfill({ json: {} })
  })
  await page.goto('/dashboard?dataset=7')
})

for (const width of [1280, 390]) {
  test(`problem comparison and readonly feedback work at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 860 })
    const section = page.getByText('时段对比', { exact: true }).locator('..').locator('..')
    const selector = page.getByRole('combobox', { name: '问题类型筛选' })
    await expect(selector.getByRole('option', { name: '好评', exact: true })).toHaveCount(0)
    await section.getByLabel('时段 A 开始日期').fill('2026-08-01')
    await section.getByLabel('时段 A 结束日期').fill('2026-08-03')
    await section.getByLabel('时段 B 开始日期').fill('2026-08-03')
    await section.getByLabel('时段 B 结束日期').fill('2026-08-06')
    const request = page.waitForRequest(request => request.url().includes('/problems/1/comparison'))
    await selector.selectOption('1')
    const params = new URL((await request).url()).searchParams
    expect(params.get('fromA')).toBe('2026-08-01T00:00:00.000Z')
    expect(params.get('toA')).toBe('2026-08-03T23:59:59.999Z')
    const a = page.getByRole('region', { name: '时段 A问题反馈' })
    const b = page.getByRole('region', { name: '时段 B问题反馈' })
    await expect(a).toContainText('25 条')
    await expect(a).toContainText('100 条')
    await expect(a).toContainText('25%')
    await expect(a).toContainText('还有 60 条未归类')
    await expect(b).toContainText('0 条')
    await expect(b).toContainText('0%')
    await expect(b.getByRole('button', { name: '查看该时段反馈' })).toBeDisabled()
    await expect(section.getByText('时间范围有重叠', { exact: false })).toBeVisible()
    await expect(section.getByText('两个时段长度不同', { exact: false })).toBeVisible()
    await expect(section.getByText('修复生效时间（仅供参考）', { exact: false })).toBeVisible()
    await expect(section.locator('[_echarts_instance_]')).toHaveCount(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await section.screenshot({ path: testInfo.outputPath(`problem-comparison-${width}.png`) })
    const feedbackRequest = page.waitForRequest(request => request.url().includes('/comments?') && new URL(request.url()).searchParams.has('problemId'))
    await a.getByRole('button', { name: '查看该时段反馈' }).click()
    expect(new URL((await feedbackRequest).url()).searchParams.get('from')).toBe(params.get('fromA'))
    const dialog = page.getByRole('dialog', { name: '时段 A · 登录问题 · 反馈明细' })
    await expect(dialog.locator('article')).toHaveCount(20)
    await expect(dialog.getByRole('button', { name: /移出|移入|保存/ })).toHaveCount(0)
    await expect(dialog.getByRole('link', { name: '前往问题处理' })).toHaveAttribute('href', '/problems?dataset=7&problem=1')
    await expect(dialog.getByRole('link', { name: '查看原评论', exact: true }).first()).toHaveAttribute('href', '/comments?dataset=7&comment=10')
    await expect(dialog.getByRole('link', { name: '外部原文' }).first()).toHaveAttribute('rel', 'noopener noreferrer')
    expect(await page.evaluate(() => document.body.style.overflow)).toBe('hidden')
    expect(await dialog.locator('.overflow-y-auto').evaluate(el => el.scrollHeight > el.clientHeight)).toBe(true)
    const bounds = (await dialog.boundingBox())!
    expect(bounds.height).toBeLessThanOrEqual(860 * 0.85 + 2)
    expect(bounds.x).toBeGreaterThanOrEqual(0)
    expect(bounds.x + bounds.width).toBeLessThanOrEqual(width)
    await dialog.screenshot({ path: testInfo.outputPath(`problem-feedback-${width}.png`) })
    await dialog.getByRole('button', { name: '下一页' }).click()
    await expect(dialog.locator('article')).toHaveCount(5)
    await expect(dialog).toContainText('第 2 / 2 页')
    await dialog.getByRole('button', { name: '上一页' }).focus()
    await page.keyboard.press('Tab')
    expect(await dialog.evaluate(el => el.contains(document.activeElement))).toBe(true)
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await expect(selector).toHaveValue('1')
    await expect(section.getByLabel('时段 A 开始日期')).toHaveValue('2026-08-01')
    expect(await page.evaluate(() => document.body.style.overflow)).not.toBe('hidden')
    await selector.selectOption('')
    await expect(section.locator('[_echarts_instance_]')).toHaveCount(2)
  })
}

test('comparison handles errors, empty data, invalid dates and stale selections', async ({ page }) => {
  let fail = true
  let merged = false
  await page.route('**/api/datasets/7/problems', route => route.fulfill({ json: { problems: merged ? [other, praise] : [problem, other, praise] } }))
  await page.route('**/api/datasets/7/problems/1/comparison**', route => fail ? route.fulfill({ status: 500, json: { error: '对比失败，可重试' } }) : route.fulfill({ json: { ...result, a: { total: 0, problemCount: 0, unassignedCount: 0, share: null } } }))
  const selector = page.getByRole('combobox', { name: '问题类型筛选' })
  await selector.selectOption('1')
  await expect(page.getByText('对比失败，可重试', { exact: true })).toBeVisible()
  fail = false
  await page.getByRole('button', { name: '刷新对比' }).click()
  const a = page.getByRole('region', { name: '时段 A问题反馈' })
  await expect(a).toContainText('该时段暂无评论，请调整时间范围')
  await expect(a.getByText('0%')).toHaveCount(0)
  const dates = page.getByLabel('时段 A 开始日期')
  await dates.fill('')
  await expect(page.getByRole('alert').filter({ hasText: '请填写合法的时段起止日期' })).toBeVisible()
  await expect(a).toHaveCount(0)
  await dates.fill('2026-01-01')
  await expect(a).toBeVisible()
  merged = true
  await page.getByRole('button', { name: '刷新对比' }).click()
  await expect(page.getByText('所选问题类型不存在或已合并，请重新选择。')).toBeVisible()
  await expect(selector).toHaveValue('1')
  await page.locator('#app').getByText('对比评论集（100 条）', { exact: true }).click()
  await page.getByRole('option', { name: '另一评论集（1 条）', exact: true }).click()
  await expect(selector).toHaveValue('')
})

test('late comparison results do not replace a newly selected problem', async ({ page }) => {
  let release = () => {}
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/datasets/7/problems/1/comparison**', async route => { await gate; await route.fulfill({ json: result }) })
  await page.route('**/api/datasets/7/problems/3/comparison**', route => route.fulfill({ json: { ...result, problem: { ...result.problem, id: '3', title: '显示问题' }, a: { total: 100, problemCount: 2, unassignedCount: 1, share: 0.02 } } }))
  const selector = page.getByRole('combobox', { name: '问题类型筛选' })
  const pending = page.waitForRequest(request => request.url().includes('/problems/1/comparison'))
  await selector.selectOption('1')
  await pending
  await selector.selectOption('3')
  const a = page.getByRole('region', { name: '时段 A问题反馈' })
  await expect(a).toContainText('显示问题')
  release()
  await expect(a).toContainText('2%')
  await expect(a).not.toContainText('登录问题')
})

test('feedback loading failure can be retried without changing comparison', async ({ page }) => {
  let fail = true
  await page.route('**/api/datasets/7/comments**', route => new URL(route.request().url()).searchParams.has('problemId') && fail ? route.fulfill({ status: 500, json: { error: '明细暂时不可用' } }) : route.fallback())
  const selector = page.getByRole('combobox', { name: '问题类型筛选' })
  await selector.selectOption('1')
  const opener = page.getByRole('region', { name: '时段 A问题反馈' }).getByRole('button', { name: '查看该时段反馈' })
  await opener.click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.getByText('明细暂时不可用')).toBeVisible()
  fail = false
  await dialog.getByRole('button', { name: '重试加载' }).click()
  await expect(dialog.locator('article')).toHaveCount(20)
  await dialog.getByRole('button', { name: '关闭', exact: true }).click()
  await expect(opener).toBeFocused()
  await expect(selector).toHaveValue('1')
})
