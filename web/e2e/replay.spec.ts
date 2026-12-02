import { expect, test } from '@playwright/test'

for (const width of [1280, 390]) {
  test(`replay pauses, resumes, resets and survives navigation at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 900 })
    const initial = () => ({ generation: '', status: 'idle', speed: 5, revision: 0, total: 0, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null as number | null, alertCount: 0, alerts: [], liveComments: [] as unknown[] })
    let state = initial()
    const actions: string[] = []
    await page.route('**/socket.io/**', route => route.abort())
    await page.routeWebSocket('**/socket.io/**', socket => socket.close())
    await page.route('**/api/**', route => {
      const request = route.request(), path = new URL(request.url()).pathname
      if (!path.startsWith('/api/')) return route.continue()
      if (path === '/api/auth/status') return route.fulfill({ json: { user: { id: '1', username: 'member', displayName: '重放人员', role: 'member', active: true }, csrfToken: 'test' } })
      if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '重放测试', commentCount: 3, permissions: ['view'] }] } })
      if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [] } })
      if (path.endsWith('/stats')) return route.fulfill({ json: { total: 3, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [], keywords: [], trend: [] } })
      if (path.endsWith('/comments')) return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
      if (path.endsWith('/simulate')) return route.fulfill({ json: state })
      if (path.includes('/simulate/')) {
        const action = path.split('/').at(-1)!
        actions.push(action)
        if (action === 'start') state = { ...initial(), generation: 'round-1', revision: 1, status: 'playing', total: 3, inflow: 1, windowCount: 1, windowAnalyzed: 1, windowNegRate: 100, liveComments: [{ id: '1', content: '物流很慢', author: '甲', platform: '导入', analyzed: true, sentiment: 'neg' }] }
        if (action === 'pause') state = { ...state, status: 'paused', revision: state.revision + 1 }
        if (action === 'resume') state = { ...state, status: 'playing', revision: state.revision + 1 }
        if (action === 'replay') { expect(request.postDataJSON().generation).toBe(state.generation); state = { ...initial(), generation: state.generation === 'round-1' ? 'round-2' : 'round-3', status: 'playing', revision: state.revision + 1, total: 3 } }
        return route.fulfill({ json: state })
      }
      return route.fulfill({ json: {} })
    })
    const pageErrors: string[] = []
    page.on('pageerror', error => pageErrors.push(error.message))
    await page.goto('/dashboard?dataset=7')
    const monitor = page.getByRole('region', { name: '评论重放' })
    await expect(monitor.getByText('暂无数据', { exact: true })).toBeVisible()
    await monitor.getByRole('button', { name: '播放', exact: true }).click()
    await expect(monitor.getByText('物流很慢', { exact: true })).toBeVisible()
    await monitor.getByRole('button', { name: '暂停', exact: true }).click()
    await expect(monitor.getByRole('button', { name: '继续', exact: true })).toBeVisible()
    await page.goto('/comments?dataset=7')
    await page.goto('/dashboard?dataset=7')
    await expect(monitor.getByRole('button', { name: '继续', exact: true })).toBeVisible()
    await expect(monitor.getByText('物流很慢', { exact: true })).toBeVisible()
    await page.reload()
    await expect(monitor.getByText('物流很慢', { exact: true })).toBeVisible()
    await monitor.getByRole('button', { name: '继续', exact: true }).click()
    await page.goto('/comments?dataset=7')
    state = { ...state, inflow: 2, revision: state.revision + 1 }
    await page.goto('/dashboard?dataset=7')
    await expect(monitor.getByRole('button', { name: '暂停', exact: true })).toBeVisible()
    await expect(monitor.getByText('已流入', { exact: true }).locator('..').getByText('2', { exact: true })).toBeVisible()
    await monitor.getByRole('button', { name: '重播', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: '重新播放评论' })
    await expect(dialog).toBeVisible()
    const bounds = (await dialog.boundingBox())!
    const contentWidth = await page.evaluate(() => document.documentElement.clientWidth)
    // Native dialogs may center inside the stable scrollbar gutter.
    expect(Math.abs(bounds.x + bounds.width / 2 - contentWidth / 2)).toBeLessThanOrEqual(8)
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: '确认重播' })).toBeFocused()
    await page.keyboard.press('Escape')
    expect(actions).toEqual(['start', 'pause', 'resume'])
    await monitor.getByRole('button', { name: '重播', exact: true }).click()
    await dialog.getByRole('button', { name: '确认重播' }).click()
    await expect(monitor.getByText('物流很慢', { exact: true })).toHaveCount(0)
    await expect(monitor.getByText('暂无数据', { exact: true })).toBeVisible()
    expect(actions).toEqual(['start', 'pause', 'resume', 'replay'])
    expect(pageErrors).toEqual([])
    state = { ...state, status: 'completed', revision: state.revision + 1, inflow: 3, windowCount: 3, windowAnalyzed: 2, windowNegRate: 50, liveComments: [{ id: '3', content: '尚未分析的评论', author: '乙', platform: '导入', analyzed: false, sentiment: 'neu' }] }
    await expect(monitor.getByText('播放完成', { exact: false })).toBeVisible()
    await expect(monitor.getByText('未分析', { exact: true })).toBeVisible()
    await expect(monitor.getByText('有效分析 2 / 3 条', { exact: true })).toBeVisible()
    await expect(monitor.getByRole('button', { name: '播放', exact: true })).toHaveCount(0)
    await page.reload()
    await expect(monitor.getByText('50%', { exact: true })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`replay-${width}.png`), fullPage: true })
    expect(pageErrors).toEqual([])
    await monitor.getByRole('button', { name: '重播', exact: true }).click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(monitor.getByText('已流入', { exact: true }).locator('..').getByText('0', { exact: true })).toBeVisible()
  })
}

test('replay synchronizes tabs and rejects a late previous-round response', async ({ context, page }) => {
  const idle = () => ({ generation: '', revision: 0, status: 'idle', speed: 5, total: 0, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null as number | null, alertCount: 0, alerts: [] as { id: string; type: string; severity: string; message: string; triggeredAt: string }[], liveComments: [] as unknown[] })
  let state = idle(), failPause = true
  await context.route('**/socket.io/**', route => route.abort())
  await context.routeWebSocket('**/socket.io/**', socket => socket.close())
  await context.route('**/api/**', route => {
    const request = route.request(), path = new URL(request.url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    if (path === '/api/auth/status') return route.fulfill({ json: { user: { id: '1', username: 'replay', displayName: '重放人员', role: 'member', active: true }, csrfToken: 'test' } })
    if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '同步测试', commentCount: 3, permissions: ['view'] }] } })
    if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [] } })
    if (path.endsWith('/comments')) return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
    if (path.endsWith('/stats')) return route.fulfill({ json: { total: 3, analyzed: 3, sentiment: { pos: 1, neg: 2, neu: 0 }, topics: [], keywords: [], trend: [] } })
    if (path.endsWith('/simulate')) return route.fulfill({ json: state })
    if (path.includes('/simulate/')) {
      const action = path.split('/').at(-1)
      if (action === 'start') state = { ...idle(), generation: 'one', revision: 1, status: 'playing', total: 3, inflow: 2, windowCount: 2, windowAnalyzed: 2, windowNegRate: 100, alertCount: 4, alerts: [{ id: 'a', type: 'negativity', severity: 'warning', message: '模拟告警示例', triggeredAt: '2026-12-02T00:00:00Z' }], liveComments: [{ id: '10', content: '上一轮的反馈', analyzed: true, sentiment: 'neg' }] }
      if (action === 'pause') {
        if (failPause) { failPause = false; return route.fulfill({ status: 500, json: { error: '暂停暂时失败，请重试' } }) }
        state = { ...state, status: 'paused', revision: state.revision + 1 }
      }
      if (action === 'resume') state = { ...state, status: 'playing', revision: state.revision + 1 }
      if (action === 'dismiss') state = { ...state, alerts: [], revision: state.revision + 1 }
      if (action === 'replay') state = { ...idle(), generation: 'two', status: 'playing', total: 3, revision: state.revision + 1 }
      return route.fulfill({ json: state })
    }
    return route.fulfill({ json: {} })
  })
  const other = await context.newPage()
  await page.goto('/dashboard?dataset=7')
  await other.goto('/dashboard?dataset=7')
  const monitor = page.getByRole('region', { name: '评论重放' })
  const otherMonitor = other.getByRole('region', { name: '评论重放' })
  await monitor.getByRole('button', { name: '播放', exact: true }).click()
  await expect(otherMonitor.getByRole('button', { name: '暂停', exact: true })).toBeVisible()
  await monitor.getByRole('button', { name: '暂停', exact: true }).click()
  await expect(monitor.getByText('暂停暂时失败，请重试')).toBeVisible()
  await expect(monitor.getByText('上一轮的反馈')).toBeVisible()
  await monitor.getByRole('button', { name: '重试加载' }).click()
  await expect(monitor.getByText('暂停暂时失败，请重试')).toHaveCount(0)
  await otherMonitor.getByRole('button', { name: '暂停', exact: true }).click()
  await expect(monitor.getByRole('button', { name: '继续', exact: true })).toBeVisible()
  await monitor.getByRole('button', { name: '关闭模拟告警' }).click()
  await expect(otherMonitor.getByText('模拟告警示例')).toHaveCount(0)
  await expect(monitor.getByText('本轮模拟告警', { exact: true }).locator('..').getByText('4', { exact: true })).toBeVisible()
  await monitor.getByRole('button', { name: '继续', exact: true }).click()
  let release = () => {}, captured = () => {}
  const gate = new Promise<void>(resolve => { release = resolve })
  const ready = new Promise<void>(resolve => { captured = resolve })
  await page.route('**/api/datasets/7/simulate', async route => {
    const previous = structuredClone(state)
    captured(); await gate
    await route.fulfill({ json: previous })
  }, { times: 1 })
  await ready
  await monitor.getByRole('button', { name: '重播', exact: true }).click()
  await page.getByRole('dialog').getByRole('button', { name: '确认重播' }).click()
  await expect(monitor.getByText('已流入', { exact: true }).locator('..').getByText('0', { exact: true })).toBeVisible()
  release()
  await expect(otherMonitor.getByText('已流入', { exact: true }).locator('..').getByText('0', { exact: true })).toBeVisible()
  await expect(monitor.getByText('上一轮的反馈')).toHaveCount(0)
  await expect(monitor.getByText('本轮模拟告警', { exact: true }).locator('..').getByText('0', { exact: true })).toBeVisible()
})
