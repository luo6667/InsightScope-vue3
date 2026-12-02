import { expect, test } from '@playwright/test'

test('replay streams each comment and smoothly moves previous comments down', async ({ page }, testInfo) => {
  const base = { generation: 'stream-round', revision: 1, status: 'playing', speed: 5, total: 6, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null as number | null, alertCount: 0, alerts: [], liveComments: [] as { id: string; content: string; analyzed: boolean; sentiment: string; author: string; platform: string }[] }
  let persisted = { ...base, status: 'idle', generation: '', revision: 0 }
  let send: ((value: unknown) => void) | undefined
  const pending: unknown[] = []
  function push(snapshot: typeof base, userId = '1', datasetId = '7') {
    const event = ['replay:update', { userId, datasetId, snapshot }]
    if (send) send(event); else pending.push(event)
  }
  await page.route('**/socket.io/**', route => route.abort())
  await page.routeWebSocket('**/socket.io/**', socket => {
    socket.send('0' + JSON.stringify({ sid: 'replay-engine', upgrades: [], pingInterval: 25000, pingTimeout: 20000, maxPayload: 1000000 }))
    socket.onMessage(message => {
      if (String(message).startsWith('40')) {
        socket.send('40' + JSON.stringify({ sid: 'replay-socket' }))
        send = event => socket.send('42' + JSON.stringify(event))
        for (const event of pending.splice(0)) send(event)
      }
      if (String(message) === '2') socket.send('3')
    })
  })
  await page.route('**/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    if (path === '/api/auth/status') return route.fulfill({ json: { user: { id: '1', username: 'viewer', displayName: '播放人员', role: 'member', active: true }, csrfToken: 'test' } })
    if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '逐条播放', commentCount: 6, permissions: ['view'] }] } })
    if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [] } })
    if (path.endsWith('/comments')) return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
    if (path.endsWith('/stats')) return route.fulfill({ json: { total: 6, analyzed: 6, sentiment: { pos: 6, neg: 0, neu: 0 }, topics: [], keywords: [], trend: [] } })
    if (path.endsWith('/simulate')) return route.fulfill({ json: persisted })
    if (path.endsWith('/start')) { persisted = { ...base }; return route.fulfill({ json: persisted }) }
    return route.fulfill({ json: {} })
  })
  await page.goto('/dashboard?dataset=7')
  await page.waitForLoadState('networkidle')
  const monitor = page.getByRole('region', { name: '评论重放' })
  await monitor.getByRole('button', { name: '播放', exact: true }).click()
  const comment = (index: number) => ({ id: String(index), content: `第${index}条逐条流入的评论`, author: '用户', platform: '导入', analyzed: true, sentiment: 'pos' })
  const first = { ...base, revision: 2, inflow: 1, windowCount: 1, windowAnalyzed: 1, windowNegRate: 0, liveComments: [comment(1)] }
  push(first)
  await expect(monitor.getByText(comment(1).content)).toBeVisible()
  const movement = page.evaluate(() => new Promise<number[]>(resolve => {
    const positions: number[] = [], start = performance.now()
    function sample() {
      const item = Array.from(document.querySelectorAll('p')).find(element => element.textContent?.trim() === '第1条逐条流入的评论')
      if (item) positions.push(Math.round(item.getBoundingClientRect().y))
      if (performance.now() - start < 350) requestAnimationFrame(sample); else resolve(positions)
    }
    requestAnimationFrame(sample)
  }))
  const second = { ...first, revision: 3, inflow: 2, windowCount: 2, windowAnalyzed: 2, liveComments: [comment(2), comment(1)] }
  const [positions] = await Promise.all([
    movement,
    (async () => { push(second); await expect(monitor.getByText(comment(2).content)).toBeVisible() })(),
  ])
  expect(new Set(positions).size).toBeGreaterThan(3)
  expect(Math.max(...positions) - Math.min(...positions)).toBeGreaterThan(20)
  // Shared dataset or old account events must never enter this account's stream.
  push({ ...second, revision: 99, liveComments: [comment(99)] }, '2')
  push({ ...second, revision: 99, liveComments: [comment(98)] }, '1', '8')
  await expect(monitor.getByText(comment(99).content)).toHaveCount(0)
  await expect(monitor.getByText(comment(98).content)).toHaveCount(0)
  persisted = { ...second, status: 'completed', revision: 7, inflow: 6, windowCount: 6, windowAnalyzed: 6, liveComments: [6, 5, 4, 3, 2, 1].map(comment) }
  push(persisted)
  await expect(monitor.getByText('播放完成', { exact: false })).toBeVisible()
  const list = monitor.getByLabel('本轮已播放评论')
  expect(await list.evaluate(element => getComputedStyle(element).overflowY)).toBe('hidden')
  await monitor.screenshot({ path: testInfo.outputPath('stream-completed.png') })
  await page.reload()
  await expect(monitor.getByText('已流入', { exact: true }).locator('..').getByText('6', { exact: true })).toBeVisible()
  await expect(monitor.getByRole('button', { name: '重播', exact: true })).toBeVisible()
})

test('fallback snapshots still reveal batched comments in chronological order', async ({ page }) => {
  const base = { generation: 'fallback', revision: 1, status: 'playing', speed: 5, total: 3, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null as number | null, alertCount: 0, alerts: [], liveComments: [] as unknown[] }
  let state = { ...base, generation: '', status: 'idle', revision: 0 }
  await page.route('**/socket.io/**', route => route.abort())
  await page.routeWebSocket('**/socket.io/**', socket => socket.close())
  await page.route('**/api/**', route => {
    const path = new URL(route.request().url()).pathname
    if (!path.startsWith('/api/')) return route.continue()
    if (path === '/api/auth/status') return route.fulfill({ json: { user: { id: '1', username: 'viewer', displayName: '播放人员', role: 'member', active: true }, csrfToken: 'test' } })
    if (path === '/api/datasets') return route.fulfill({ json: { datasets: [{ id: '7', name: '逐条播放', commentCount: 3, permissions: ['view'] }] } })
    if (path.endsWith('/problems')) return route.fulfill({ json: { problems: [] } })
    if (path.endsWith('/comments')) return route.fulfill({ json: { comments: [], total: 0, page: 1 } })
    if (path.endsWith('/stats')) return route.fulfill({ json: { total: 3, analyzed: 3, sentiment: { pos: 3, neg: 0, neu: 0 }, topics: [], keywords: [], trend: [] } })
    if (path.endsWith('/simulate')) return route.fulfill({ json: state })
    if (path.endsWith('/start')) { state = { ...base }; return route.fulfill({ json: state }) }
    return route.fulfill({ json: {} })
  })
  await page.goto('/dashboard?dataset=7')
  await page.getByRole('region', { name: '评论重放' }).getByRole('button', { name: '播放', exact: true }).click()
  state = { ...base, revision: 4, inflow: 3, windowCount: 3, windowAnalyzed: 3, windowNegRate: 0, liveComments: [3, 2, 1].map(id => ({ id: String(id), content: `兜底第${id}条`, author: '用户', platform: '导入', analyzed: true, sentiment: 'pos' })) }
  const steps = await page.evaluate(() => new Promise<string[][]>(resolve => {
    const seen: string[][] = [], start = performance.now()
    function sample() {
      const list = document.querySelector('[aria-label="本轮已播放评论"]')
      const visible = Array.from(list?.children ?? []).filter(element => Number(getComputedStyle(element).opacity) > 0.75 && element.getBoundingClientRect().height > 40).map(element => element.querySelector('p')?.textContent?.trim() ?? '').filter(Boolean)
      if (visible.length && JSON.stringify(visible) !== JSON.stringify(seen.at(-1))) seen.push(visible)
      if (performance.now() - start < 1800) requestAnimationFrame(sample); else resolve(seen)
    }
    requestAnimationFrame(sample)
  }))
  expect(steps[0]).toEqual(['兜底第1条'])
  expect(steps.at(-1)).toEqual(['兜底第3条', '兜底第2条', '兜底第1条'])
})
