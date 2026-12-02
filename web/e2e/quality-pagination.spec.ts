import { expect, test } from '@playwright/test'

test('manual quality review shows ten comments per page and preserves labels', async ({ page }) => {
  const items = Array.from({ length: 23 }, (_, i) => ({ id: String(i + 1), commentId: String(i + 1), content: `人工核对评论${i + 1}`, predictedProblemId: null, goldProblemId: null, reviewedAt: null as string | null }))
  await page.route('**/socket.io/**', route => route.abort())
  await page.routeWebSocket('**/socket.io/**', socket => socket.close())
  await page.route('**/api/**', route => {
    const url = new URL(route.request().url())
    if (!url.pathname.startsWith('/api/')) return route.continue()
    if (url.pathname === '/api/auth/status') return route.fulfill({ json: { user: { id: '1', username: 'test', displayName: '核对人员', role: 'member', active: true }, csrfToken: 'test' } })
    if (url.pathname === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems'] }] } })
    if (url.pathname.endsWith('/problems')) return route.fulfill({ json: { problems: [] } })
    if (url.pathname.endsWith('/classification-quality')) return route.fulfill({ json: { labeled: 0, wrong: 0, missed: 0, positive: 0, examples: [], confusion: {}, strata: { assigned: { labeled: 0, wrong: 0 }, unassigned: { labeled: 0, missed: 0 } } } })
    if (route.request().method() === 'PATCH') {
      const item = items.find(row => url.pathname.endsWith('/' + row.id))!
      item.reviewedAt = '2026-12-02T08:00:00Z'
      return route.fulfill({ json: { ok: true } })
    }
    if (url.pathname.endsWith('/classification-labels')) {
      expect(url.searchParams.get('limit')).toBe('10')
      const current = Number(url.searchParams.get('page') || 1)
      return route.fulfill({ json: { total: items.length, page: current, limit: 10, items: items.slice((current - 1) * 10, current * 10) } })
    }
    return route.fulfill({ json: {} })
  })
  await page.goto('/quality?dataset=7')
  const reviews = page.getByLabel('人工标注归属')
  await expect(reviews).toHaveCount(10)
  await expect(page.getByText('待核对反馈 · 23 条样本')).toBeVisible()
  await expect(page.getByText('第 1 / 3 页')).toBeVisible()
  await expect(page.getByRole('button', { name: '上一页' })).toBeDisabled()
  await page.getByRole('button', { name: '下一页' }).click()
  await expect(page.getByText('人工核对评论11', { exact: true })).toBeVisible()
  await expect(reviews).toHaveCount(10)
  await page.getByRole('button', { name: '确认正确归属' }).first().click()
  await expect(page.getByText('标注已保存', { exact: true })).toBeVisible()
  await expect(page.getByText('第 2 / 3 页')).toBeVisible()
  await expect(reviews).toHaveCount(10)
  await page.getByRole('button', { name: '下一页' }).click()
  await expect(page.getByText('人工核对评论21', { exact: true })).toBeVisible()
  await expect(reviews).toHaveCount(3)
  await expect(page.getByRole('button', { name: '下一页' })).toBeDisabled()
  await page.getByRole('button', { name: '上一页' }).click()
  await expect(page.getByText('第 2 / 3 页')).toBeVisible()
  await expect(page.getByText('系统预测：暂不归类 · 已标注')).toBeVisible()
})
