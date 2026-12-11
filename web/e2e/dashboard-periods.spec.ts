import { expect, test } from '@playwright/test'

test.use({ timezoneId: 'UTC' })

for (const width of [1280, 390]) {
  test(`period comparison handles empty ranges independently at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 860 })
    await page.route('**/socket.io/**', route => route.abort())
    await page.routeWebSocket('**/socket.io/**', socket => socket.close())
    await page.route('**/api/**', route => {
      const url = new URL(route.request().url())
      if (!url.pathname.startsWith('/api/')) return route.continue()
      if (url.pathname === '/api/auth/status') return route.fulfill({ json: { user: { id: '1', username: 'test', displayName: '测试用户', role: 'admin', active: true }, csrfToken: 'test' } })
      if (url.pathname === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '时段对比测试', permissions: ['view'] }] } })
      if (url.pathname.endsWith('/simulate')) return route.fulfill({ json: { generation: '', status: 'idle', revision: 0, speed: 5, total: 0, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null, alertCount: 0, alerts: [], liveComments: [] } })
    if (url.pathname.endsWith('/problems')) return route.fulfill({ json: { problems: [] } })
      if (url.pathname.endsWith('/stats')) {
        const from = url.searchParams.get('from')
        const total = !from || from.startsWith('2026-10-01') ? 2 : from.startsWith('2026-08-01') ? 3 : 0
        return route.fulfill({ json: { total, analyzed: total, sentiment: { pos: total ? 1 : 0, neu: 0, neg: total ? total - 1 : 0 }, topics: [], keywords: [], trend: [] } })
      }
      if (url.pathname.endsWith('/comments')) return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
      return route.fulfill({ json: {} })
    })
    await page.goto('/dashboard?dataset=7')
    const comparison = page.getByText('时段对比', { exact: true }).locator('..').locator('..')
    const panels = comparison.locator('div.rounded-xl.bg-ink-950')
    const emptyText = '该时段暂无评论，请调整时间范围'
    await expect(comparison.getByText(emptyText, { exact: true })).toHaveCount(2)
    await expect(panels.locator('[_echarts_instance_]')).toHaveCount(0)
    await expect(panels.nth(0)).toContainText('（0 条）')
    const emptyHeight = (await panels.nth(0).boundingBox())!.height
    await comparison.scrollIntoViewIfNeeded()
    await page.screenshot({ path: testInfo.outputPath(`empty-periods-${width}.png`), fullPage: true })

    const dates = comparison.locator('input[type="date"]')
    await dates.nth(0).fill('2026-10-01')
    await expect(panels.nth(0).locator('[_echarts_instance_]')).toHaveCount(1)
    await expect(panels.nth(0)).toContainText('2026-10-01')
    await expect(panels.nth(0)).toContainText('（2 条）')
    await expect(panels.nth(1).getByText(emptyText)).toBeVisible()
    expect((await panels.nth(0).boundingBox())!.height).toBe(emptyHeight)

    await dates.nth(0).fill('2026-09-01')
    await expect(comparison.getByText(emptyText, { exact: true })).toHaveCount(2)
    await dates.nth(2).fill('2026-08-01')
    await expect(panels.nth(0).getByText(emptyText)).toBeVisible()
    await expect(panels.nth(1).locator('[_echarts_instance_]')).toHaveCount(1)
    await expect(panels.nth(1)).toContainText('（3 条）')

    await dates.nth(0).fill('2026-10-01')
    await expect(comparison.getByText(emptyText, { exact: true })).toHaveCount(0)
    await expect(panels.locator('[_echarts_instance_]')).toHaveCount(2)
  })
}
