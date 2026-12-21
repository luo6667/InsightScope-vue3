import type { Page } from '@playwright/test'
import { expect, test } from '@playwright/test'

async function aiAction(page: Page, name: string) {
  const toggle = page.getByRole('button', { name: 'AI', exact: true })
  if (await toggle.getAttribute('aria-expanded') !== 'true') await toggle.click()
  return page.getByRole('button', { name, exact: true })
}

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
    if (path.endsWith('/classification-runs') && method === 'POST') return route.fulfill({ json: { run: { id: '1' } } })
    if (path.endsWith('/simulate')) return route.fulfill({ json: { generation: '', status: 'idle', revision: 0, speed: 5, total: 0, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null, alertCount: 0, alerts: [], liveComments: [] } })
    if (path === '/api/users') return route.fulfill({ json: { users: [user] } })
    if (path.endsWith('/analysis') && method === 'GET') return route.fulfill({ json: { job: null } })
    if (path.endsWith('/problems/unassigned')) return route.fulfill({ json: { comments, total: comments.length, page: 1 } })
    if (path.endsWith('/problems') && method === 'GET') return route.fulfill({ json: { problems: cards } })
    if (/\/problems\/\d+$/.test(path) && method === 'GET') return route.fulfill({ json: { problem: cards.find((card) => path.endsWith('/' + card.id)), comments: path.endsWith('/3') ? [comments[0]] : [], events: [], page: 1 } })
    if (path.endsWith('/problems/praise')) return route.fulfill({ json: { problem: cards[1] } })
    if (path.endsWith('/comments') && method === 'POST') return route.fulfill({ json: { ok: true } })
    return route.fulfill({ json: {} })
  })
  await page.goto('/problems?dataset=7')
})

for (const width of [1280, 390]) {
  test(`resolved issues show evidence without historical trend at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 860 })
    let dismissed = false
    let reopened = false
    const trendRequests: string[] = []
    const resolvedCard = () => ({ ...cards[0], status: reopened ? 'in_progress' : 'resolved', effectiveAt: '2026-11-20T00:00:00Z', resolvedAt: '2026-11-20T01:00:00Z', recurrenceAt: dismissed || reopened ? null : '2026-11-21T01:00:00Z', recurrenceCommentId: dismissed || reopened ? null : 10 })
    page.on('request', request => { if (request.url().endsWith('/trend')) trendRequests.push(request.url()) })
    await page.route('**/api/datasets/7/problems', route => route.fulfill({ json: { problems: [resolvedCard(), cards[1]] } }))
    await page.route('**/api/datasets/7/problems/1**', async route => {
      const path = new URL(route.request().url()).pathname
      if (path.endsWith('/recurrence/dismiss')) {
        expect(route.request().postDataJSON().reason).toBe('核查为旧版本反馈')
        expect(route.request().postDataJSON().commentId).toBe('10')
        dismissed = true
        return route.fulfill({ json: { ok: true } })
      }
      if (route.request().method() === 'PATCH') {
        expect(route.request().postDataJSON().status).toBe('in_progress')
        reopened = true
      }
      return route.fulfill({ json: { problem: resolvedCard(), comments: [], events: [], page: 1 } })
    })
    await page.goto('/problems?dataset=7&problem=1')
    const drawer = page.getByRole('region', { name: '物流问题' })
    await expect(drawer.getByRole('link', { name: '查看证据' })).toHaveAttribute('href', /comment=10/)
    await drawer.getByRole('button', { name: '编辑', exact: true }).click()
    const editor = page.getByRole('dialog', { name: '编辑问题' })
    const reminder = editor.getByRole('status').filter({ hasText: '修复后出现新增同类负面反馈' })
    await expect(reminder).toBeVisible()
    await expect(page.getByRole('combobox', { name: '状态', exact: true })).toHaveValue('resolved')
    await expect(page.getByText('用于区分修复前后的新增反馈', { exact: false })).toBeVisible()
    await expect(page.getByText('解决前后 7 天反馈趋势')).toHaveCount(0)
    await expect(reminder.getByRole('link', { name: '查看证据' })).toHaveAttribute('href', /comment=10/)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`reminder-${width}.png`), fullPage: true })
    await reminder.getByRole('button', { name: '排除提示' }).click()
    await expect(page.getByText('请先在备注中填写排除复发的依据')).toBeVisible()
    await page.getByPlaceholder('记录处理依据或下一步动作').fill('核查为旧版本反馈')
    await reminder.getByRole('button', { name: '排除提示' }).click()
    await expect(reminder).toHaveCount(0)
    await expect(page.getByRole('combobox', { name: '状态', exact: true })).toHaveValue('resolved')
    dismissed = false
    await page.reload()
    await expect(drawer.getByRole('link', { name: '查看证据' })).toBeVisible()
    await drawer.getByRole('button', { name: '编辑', exact: true }).click()
    await page.getByRole('combobox', { name: '状态', exact: true }).selectOption('in_progress')
    await page.getByPlaceholder('记录处理依据或下一步动作').fill('确认仍有问题，重新处理')
    await page.getByRole('button', { name: '保存处理记录' }).click()
    await expect(reminder).toHaveCount(0)
    await expect(drawer.getByText('处理中', { exact: true })).toBeVisible()
    await expect(drawer.getByRole('combobox', { name: '状态', exact: true })).toHaveCount(0)
    expect(trendRequests).toEqual([])
    await page.screenshot({ path: testInfo.outputPath(`resolved-${width}.png`), fullPage: true })
  })
}

for (const field of ['截止时间', '修复实际生效时间']) {
  test(`invalid ${field} preserves problem edits and shows an inline error`, async ({ page }) => {
    await page.getByRole('button', { name: /物流问题/ }).click()
    await page.getByRole('button', { name: '编辑', exact: true }).click()
    await page.getByRole('combobox', { name: '状态', exact: true }).selectOption('resolved')
    const note = page.getByPlaceholder('记录处理依据或下一步动作')
    await note.fill('待核对处理时间')
    const date = page.getByLabel(field)
    await date.fill('10000-01-01T12:00')
    await page.getByRole('button', { name: '保存处理记录' }).click()
    await expect(page.getByText('Invalid time value', { exact: true })).toBeVisible()
    await expect(note).toHaveValue('待核对处理时间')
    await expect(date).toHaveValue('10000-01-01T12:00')
  })
}

test('problem card list keeps its height and scroll position when switching feedback', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 720 })
  let release = () => {}
  const pending = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/datasets', async route => {
    await pending
    await route.fallback()
  })
  await page.route('**/api/datasets/7/problems', route => route.fulfill({
    json: { problems: [cards[0], ...Array.from({ length: 8 }, (_, index) => ({
      ...cards[0], id: String(index + 10), title: `问题类型 ${index + 1}`,
    }))] },
  }))
  await page.route(/\/api\/datasets\/7\/problems\/\d+\?/, route => {
    const id = new URL(route.request().url()).pathname.split('/').pop()!
    return route.fulfill({ json: {
      problem: { ...cards[0], id, title: id === '1' ? cards[0].title : `问题类型 ${Number(id) - 9}` },
      comments: id === '11' ? Array.from({ length: 12 }, (_, index) => ({
        ...comments[0], id: String(index + 100), content: `较长的关联反馈 ${index + 1}`,
      })) : [], events: [], page: 1,
    } })
  })
  await page.reload()
  const list = page.getByRole('region', { name: '问题卡片列表' })
  await expect(list).toBeVisible()
  const toolbar = page.getByRole('button', { name: 'AI', exact: true })
  await expect(toolbar).toBeHidden()
  // Finish the route's vertical entrance animation before releasing the delayed response.
  await expect(page.locator('main > div')).toHaveCSS('opacity', '1')
  release()
  await expect(toolbar).toBeVisible()
  await expect.poll(() => list.evaluate(element => element.scrollHeight > element.clientHeight)).toBe(true)
  const height = await list.evaluate(element => element.clientHeight)
  expect(await list.evaluate(element => element.scrollHeight)).toBeGreaterThan(
    await list.evaluate(element => element.clientHeight),
  )
  await list.evaluate(element => { element.scrollTop = 120 })
  const scroll = await list.evaluate(element => element.scrollTop)
  expect(scroll).toBeGreaterThan(0)
  for (const index of [2, 3, 4]) {
    await list.getByRole('button', { name: new RegExp(`问题类型 ${index}`) }).click()
    await expect(page.getByRole('region', { name: `问题类型 ${index}` })).toBeVisible()
    expect(await list.evaluate(element => element.clientHeight)).toBe(height)
    expect(await list.evaluate(element => element.scrollTop)).toBe(scroll)
  }
})

test('card workspace shows feedback first and filters the card column', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1536, height: 980 })
  await page.addInitScript(() => localStorage.setItem('insight-theme', 'light'))
  const sample = ['产品不好用', '用户给出差评', '快递配送慢', '登录后闪退', '退款到账慢'].map((title, index) => ({
    ...cards[0], id: String(index + 20), title, commentCount: index === 0 ? 3 : 0,
    status: index === 2 ? 'in_progress' : 'pending',
  }))
  await page.route('**/api/datasets/7/problems', route => route.fulfill({ json: { problems: sample } }))
  await page.route('**/api/datasets/7/workflows/current', route => route.fulfill({ json: {
    job: { id: '5', datasetId: '7', status: 'completed', stage: 'done', total: 6, analysisDone: 6, processed: 6, assigned: 6, failed: 0, unassigned: 0, reportId: 51, attempt: 1, error: '' },
  } }))
  await page.route(/\/api\/datasets\/7\/problems\/2\d\?/, route => {
    const id = new URL(route.request().url()).pathname.split('/').pop()
    const comments = id === '20' ? ['按钮太小，点了好几次才有反应。', '设置入口不太好找。', '整体操作有点复杂，新手不太容易上手。'].map((content, index) => ({
      id: String(index + 50), content, author: '用户反馈', timestamp: '2025-01-15T10:24:00Z', assignmentSource: 'manual',
    })) : []
    return route.fulfill({ json: { problem: sample.find(card => card.id === id), comments, events: [], page: 1 } })
  })
  await page.reload()
  const list = page.getByRole('region', { name: '问题卡片列表' })
  const detail = page.getByRole('region', { name: '产品不好用' })
  await expect(detail.getByText('设置入口不太好找。')).toBeVisible()
  await expect(page.getByRole('button', { name: '查看结果' })).toBeVisible()
  await expect(detail.getByRole('textbox', { name: '问题名称' })).toHaveCount(0)
  expect((await list.boundingBox())!.x).toBeLessThan((await detail.boundingBox())!.x)
  await page.screenshot({ path: testInfo.outputPath('problem-feedback-layout.png') })
  await page.getByRole('button', { name: '搜索问题', exact: true }).click()
  const search = page.getByRole('textbox', { name: '按名称搜索问题' })
  await search.fill('后闪')
  await expect(list.getByRole('button', { name: '登录后闪退' })).toBeVisible()
  await expect(list.getByRole('button', { name: '产品不好用' })).toHaveCount(0)
  await search.clear()
  await expect(list.getByRole('button', { name: '产品不好用' })).toBeVisible()
  await page.getByRole('button', { name: '搜索问题', exact: true }).click()
  await page.getByRole('button', { name: '筛选问题', exact: true }).click()
  await page.getByRole('combobox', { name: '按状态筛选问题' }).selectOption('in_progress')
  await list.getByRole('button', { name: '快递配送慢' }).click()
  await expect(page.getByRole('region', { name: '快递配送慢' })).toBeVisible()
})

test('only administrators can confirm deletion of the selected problem card', async ({ page }, testInfo) => {
  await page.addInitScript(() => localStorage.setItem('insight-theme', 'light'))
  let deleted = false
  let writes = 0
  await page.route('**/api/datasets/7/problems', route => route.fulfill({
    json: { problems: deleted ? cards.slice(0, 2) : cards },
  }))
  await page.route('**/api/datasets/7/problems/3', async route => {
    if (route.request().method() !== 'DELETE') return route.fallback()
    writes++
    if (writes === 1) return route.fulfill({ status: 404, json: { error: '接口不存在' } })
    if (writes === 2) {
      return route.fulfill({ status: 409, json: { error: '此卡片有关联的 Wiki 知识页，无法删除' } })
    }
    deleted = true
    return route.fulfill({ status: 204 })
  })
  await page.route('**/api/datasets/7/problems/3?page=1', route => route.fulfill({ json: {
    problem: cards[2], comments: [{ ...comments[0], timestamp: '2026-12-19T06:30:00Z' }], events: [], page: 1,
  } }))
  await page.reload()
  await page.getByRole('button', { name: /发货问题/ }).click()
  const drawer = page.getByRole('region', { name: '发货问题' })
  const list = page.getByRole('region', { name: '问题卡片列表' })
  const edit = drawer.getByRole('button', { name: '编辑', exact: true })
  const remove = drawer.getByRole('button', { name: '删除卡片', exact: true })
  await expect(edit).toBeVisible()
  await expect(remove).toBeVisible()
  await expect(list.getByRole('button', { name: '删除卡片', exact: true })).toHaveCount(0)
  expect((await remove.boundingBox())!.x).toBeGreaterThan((await edit.boundingBox())!.x)
  await page.screenshot({ path: testInfo.outputPath('problem-detail-delete.png') })
  await remove.click()
  const dialog = page.getByRole('dialog', { name: '删除问题卡片？' })
  await expect(dialog.getByText(/关联评论将退回未归类/)).toBeVisible()
  await dialog.getByRole('button', { name: '取消' }).click()
  expect(writes).toBe(0)
  await remove.click()
  await dialog.getByRole('button', { name: '确认删除卡片' }).click()
  await expect(drawer.getByRole('alert')).toHaveText('当前连接的 API 不支持删除问题卡片，请确认已启动新版后端。')
  await remove.click()
  await dialog.getByRole('button', { name: '确认删除卡片' }).click()
  await expect(page.getByText('此卡片有关联的 Wiki 知识页，无法删除')).toBeVisible()
  await expect(page.getByRole('button', { name: /发货问题/ })).toBeVisible()
  await remove.click()
  await dialog.getByRole('button', { name: '确认删除卡片' }).click()
  await expect(page.getByRole('button', { name: /发货问题/ })).toHaveCount(0)
  await expect(drawer).toHaveCount(0)
  await expect(page).toHaveURL(/\?dataset=7$/)
  await page.route('**/api/auth/status', route => route.fulfill({
    json: { user: { ...user, role: 'member' }, csrfToken: 'test' },
  }))
  await page.reload()
  await page.getByRole('button', { name: '物流问题' }).click()
  const memberDrawer = page.getByRole('region', { name: '物流问题' })
  await expect(memberDrawer.getByRole('button', { name: '编辑', exact: true })).toBeVisible()
  await expect(memberDrawer.getByRole('button', { name: '删除卡片' })).toHaveCount(0)
})

test('the editor protects unsaved changes and restores focus when closed', async ({ page }) => {
  await page.getByRole('button', { name: '物流问题' }).click()
  const edit = page.getByRole('button', { name: '编辑', exact: true })
  await edit.click()
  const editor = page.getByRole('dialog', { name: '编辑问题' })
  const note = editor.getByRole('textbox', { name: '处理备注' })
  await expect(editor.getByRole('textbox', { name: '问题名称' })).toBeFocused()
  await note.fill('还未保存')
  await editor.getByRole('button', { name: '退出编辑' }).click()
  const prompt = page.getByRole('dialog', { name: '放弃未保存的修改？' })
  await prompt.getByRole('button', { name: '取消' }).click()
  await expect(note).toHaveValue('还未保存')
  await page.keyboard.press('Escape')
  await prompt.getByRole('button', { name: '放弃修改' }).click()
  await expect(editor).toHaveCount(0)
  await expect(edit).toBeFocused()
  await page.getByRole('button', { name: '发货问题' }).click()
  await expect(page.getByRole('region', { name: '发货问题' })).toBeVisible()
  await expect(note).toHaveCount(0)
})

test('processing history displays Chinese status and priority labels', async ({ page }) => {
  const detail = '待研判 → 已解决；优先级 中 → 高；实际生效 2026-08-07T06:25:00Z；备注 medium 保留原文'
  await page.route('**/api/datasets/7/problems/1**', route => route.fulfill({ json: { problem: cards[0], comments: [], events: [{ id: 1, kind: 'update', actorId: 1, createdAt: '2026-12-02T06:58:24Z', detail }], page: 1 } }))
  await page.goto('/problems?dataset=7&problem=1')
  await page.getByRole('tab', { name: /^处理记录/ }).click()
  await expect(page.getByText(detail, { exact: false })).toBeVisible()
  await expect(page.getByText('pending → resolved', { exact: false })).toHaveCount(0)
  await expect(page.getByText('优先级 medium → high', { exact: false })).toHaveCount(0)
})

for (const width of [1280, 390]) {
  test(`linked comment actions have button styling at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 860 })
    await page.getByRole('button', { name: /发货问题/ }).click()
    const original = page.getByRole('link', { name: '查看原评论', exact: true })
    const praise = page.getByRole('button', { name: '移入好评', exact: true })
    const remove = page.getByRole('button', { name: '移出', exact: true })
    await expect(praise).toHaveCount(0)
    for (const control of [original, remove]) {
      await expect(control).toBeVisible()
      expect(await control.evaluate(element => getComputedStyle(element).borderTopWidth)).toBe('1px')
    }
    await expect(original).toHaveAttribute('href', /comment=10/)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`comment-actions-${width}.png`), fullPage: true })
    const unassigned = page.waitForRequest(request => request.method() === 'DELETE' && request.url().endsWith('/problems/3/comments/10'))
    await remove.click()
    await unassigned
  })

  test(`member deletion confirms and preserves rows on failure at ${width}px`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width, height: 860 })
    let members = [user, { id: '2', username: 'member', displayName: '待删除人员', role: 'member', active: true }]
    let calls = 0
    let fail = true
    let release = () => {}
    const pending = new Promise<void>(resolve => { release = resolve })
    await page.route('**/api/users', route => route.fulfill({ json: { users: members } }))
    await page.route('**/api/users/2', async route => {
      expect(route.request().method()).toBe('DELETE')
      calls++
      if (fail) return route.fulfill({ status: 500, json: { error: '删除失败，请重试' } })
      await pending
      members = members.filter(member => member.id !== '2')
      return route.fulfill({ status: 204 })
    })
    await page.goto('/users')
    const row = page.locator('div.border-b').filter({ has: page.getByText('待删除人员 (member)', { exact: true }) }).last()
    const buttons = row.getByRole('button')
    await expect(buttons).toHaveText(['配置权限', '停用', '删除成员'])
    const deleteButton = row.getByRole('button', { name: '删除成员' })
    const color = await deleteButton.evaluate(element => getComputedStyle(element).color)
    const rgb = color.match(/[\d.]+/g)!.map(Number)
    expect(rgb[0]).toBeGreaterThan(rgb[1]!)
    await expect(page.getByRole('button', { name: '删除成员' }).first()).toBeDisabled()
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    await page.screenshot({ path: testInfo.outputPath(`member-delete-${width}.png`), fullPage: true })
    page.once('dialog', dialog => dialog.dismiss())
    await deleteButton.click()
    expect(calls).toBe(0)
    page.once('dialog', dialog => dialog.accept())
    await deleteButton.click()
    await expect(page.getByText('删除失败，请重试', { exact: true })).toBeVisible()
    await expect(deleteButton).toBeEnabled()
    fail = false
    page.once('dialog', dialog => dialog.accept())
    await deleteButton.click()
    await expect(row.getByRole('button', { name: '删除中…' })).toBeDisabled()
    release()
    await expect(page.getByText('待删除人员 (member)', { exact: true })).toHaveCount(0)
    expect(calls).toBe(2)
  })
}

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
  await (await aiAction(page, '一键自动分析')).click()
  const confirmation = page.getByRole('dialog', { name: '启动一键 AI 自动分析' })
  await expect(confirmation).toBeVisible()
  await confirmation.getByRole('button', { name: '取消', exact: true }).click()
  expect(actions).toEqual([])
  await (await aiAction(page, '一键自动分析')).click()
  await page.keyboard.press('Escape')
  await expect(confirmation).toHaveCount(0)
  expect(actions).toEqual([])
  await (await aiAction(page, '一键自动分析')).click()
  await confirmation.getByRole('button', { name: '确认启动' }).click()
  await expect(page.getByText('任务 #91 · 运行中', { exact: false })).toBeVisible()
  await expect(page.getByRole('progressbar', { name: '自动流程进度' })).toHaveAttribute('aria-valuenow', '60')
  await expect(page.getByRole('button', { name: '创建问题', exact: true })).toBeDisabled()
  await expect(await aiAction(page, 'AI 整理')).toHaveCount(0)
  await page.getByRole('button', { name: 'AI', exact: true }).press('Escape')
  await page.getByRole('button', { name: '暂停整个流程' }).click()
  await expect(page.getByRole('button', { name: '继续自动流程' })).toBeVisible()
  await page.goto('/analysis?dataset=7')
  await expect(page.getByText('任务 #91 · 已暂停', { exact: false })).toBeVisible()
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词', exact: false })).toHaveCount(0)
  await page.getByRole('button', { name: '继续自动流程' }).click()
  await page.getByRole('button', { name: '停止自动流程' }).click()
  await page.getByRole('dialog', { name: '停止自动分析', exact: true }).getByRole('button', { name: '确认停止' }).click()
  await expect(page.getByText('任务 #91 · 已停止', { exact: false })).toBeVisible()
  await page.getByRole('button', { name: '重试失败或未完成部分' }).click()
  await expect(page.getByText('任务 #91 · 运行中', { exact: false })).toBeVisible()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: '查看逐条结果' }).click()
  await expect(page.getByText('物流很慢', { exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
  job.status = 'completed'; job.stage = 'done'; job.processed = 2; job.assigned = 2; job.reportId = 51
  await expect(page.getByRole('link', { name: '查看自动报告' })).toBeVisible({ timeout: 10000 })
  await expect(page.getByRole('link', { name: '查看归类评估' })).toHaveAttribute('href', '/problems?dataset=7&tab=quality')
  await page.route('**/api/datasets/7/reports', (route) => route.fulfill({ json: { reports: [{ id: '51', datasetId: '7', datasetName: '测试评论集', content: '自动分析报告已保存。\n[评论 #10](/comments?dataset=7&comment=10)', createdAt: new Date().toISOString() }] } }))
  await page.route('**/api/datasets/7/problem-reports', (route) => route.fulfill({ json: { reports: [] } }))
  await page.getByRole('link', { name: '查看自动报告' }).click()
  await expect(page.getByText('自动分析报告已保存。', { exact: false })).toBeVisible()
  await expect(page.getByRole('link', { name: '查看评论 #10' })).toHaveAttribute('href', '/data?tab=comments&dataset=7&comment=10')
  expect(actions).toEqual(['workflows', 'pause', 'resume', 'stop', 'retry'])
})

test('full reanalysis only starts after confirmation and submits the full scope', async ({ page }) => {
  await page.route('**/api/datasets', route => route.fulfill({ json: {
    datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems', 'run_analysis', 'generate_reports'] }],
  } }))
  await page.route('**/api/datasets/7/workflows/current', route => route.fulfill({ json: { job: null } }))
  const scopes: (string | null)[] = []
  await page.route(url => url.pathname === '/api/datasets/7/workflows' && url.searchParams.get('scope') === 'all', route => {
    scopes.push(new URL(route.request().url()).searchParams.get('scope'))
    return route.fulfill({ status: 202, json: { id: '91' } })
  })
  await page.reload()
  await (await aiAction(page, '全量重新分析')).click()
  const dialog = page.getByRole('dialog', { name: '全量重新分析', exact: true })
  await expect(dialog.getByText(/包括已经分析和归类的评论/)).toBeVisible()
  await dialog.getByRole('button', { name: '取消', exact: true }).click()
  expect(scopes).toEqual([])
  await (await aiAction(page, '全量重新分析')).click()
  await dialog.getByRole('button', { name: '确认全量重新分析' }).click()
  await expect.poll(() => scopes).toEqual(['all'])
})

test('praise cards are hidden while their comments remain browsable on mobile', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByRole('region', { name: '问题卡片列表' })).toBeVisible()
  await expect(page.getByRole('button', { name: '好评', exact: true })).toHaveCount(0)
  await page.route('**/api/datasets/7/comments?*', route => route.fulfill({ json: { comments: [{ id: '11', content: '体验很好', author: 'B', platform: 'CSV', timestamp: '2026-12-02T08:00:00Z', sentiment: 'pos', topics: [], keywords: [] }], total: 1, page: 1 } }))
  await page.goto('/data?dataset=7&tab=comments')
  await expect(page.getByText('体验很好', { exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBeTruthy()
})

test('linked feedback remains accessible after removing merge controls', async ({ page }) => {
  await page.getByRole('button', { name: /发货问题/ }).click()
  await expect(page.getByRole('button', { name: /发货问题/ })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.getByRole('button', { name: /物流问题/ })).toHaveAttribute('aria-pressed', 'false')
  await expect(page.getByRole('tab', { name: /已关联/ })).toHaveAttribute('aria-selected', 'true')
  await page.getByRole('button', { name: /^未归类/ }).click()
  const queue = page.getByRole('region', { name: '未归类' })
  await expect(queue.getByText('物流很慢')).toBeVisible()
  await queue.getByRole('combobox', { name: '归入问题' }).selectOption('3')
  await expect(queue.getByRole('button', { name: '归入当前问题' }).first()).toBeEnabled()
  await page.getByRole('button', { name: /发货问题/ }).click()
  await expect(page.getByRole('tab', { name: /已关联/ })).toHaveAttribute('aria-selected', 'true')
  await expect(page.getByRole('link', { name: '查看原评论', exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '移入好评', exact: true })).toHaveCount(0)
  await expect(page.getByText('当前页归类来源', { exact: false })).toHaveCount(0)
})

test('problem feedback shows assignment sources and batches the selected comments', async ({ page }) => {
  const linkedComments = [
    { ...comments[0], assignmentSource: 'ai', assignmentEvidence: '配送延迟' },
    { ...comments[1], assignmentSource: 'manual' },
  ]
  await page.route('**/api/datasets/7/problems/3?page=*', route => route.fulfill({
    json: { problem: { ...cards[2], commentCount: 2 }, comments: linkedComments, events: [], page: 1 },
  }))
  await page.route('**/api/datasets/7/problems/3/comments/batch', route => route.fulfill({
    json: { results: comments.map(comment => ({ commentId: comment.id, ok: true })) },
  }))

  await page.getByRole('button', { name: /发货问题/ }).click()
  const panel = page.getByRole('tabpanel')
  await expect(panel.getByText('AI 建议经人工确认：配送延迟')).toBeVisible()
  await expect(panel.getByText('人工归类', { exact: true })).toBeVisible()
  const selectPage = panel.getByRole('checkbox', { name: '全选当前页' })
  const selectedCount = panel.getByText('已选 2 条', { exact: true })
  const batchRequest = () => page.waitForRequest(request =>
    request.method() === 'POST' && request.url().endsWith('/problems/3/comments/batch'),
  )

  await selectPage.check()
  await expect(selectedCount).toBeVisible()
  const unassign = batchRequest()
  await panel.getByRole('button', { name: '批量移出', exact: true }).click()
  expect((await unassign).postDataJSON()).toEqual({ action: 'unassign', commentIds: ['10', '11'] })
  await expect(panel.getByText('已选 0 条', { exact: true })).toBeVisible()

  await page.getByRole('button', { name: /^未归类/ }).click()
  await page.getByRole('combobox', { name: '归入问题' }).selectOption('3')
  await selectPage.check()
  await expect(selectedCount).toBeVisible()
  const assign = batchRequest()
  await panel.getByRole('button', { name: '批量归入', exact: true }).click()
  expect((await assign).postDataJSON()).toEqual({ action: 'assign', commentIds: ['10', '11'] })
  await expect(panel.getByText('已选 0 条', { exact: true })).toBeVisible()
})

test('dashboard loads the deferred charts', async ({ page }) => {
  await page.route('**/api/datasets/7/stats**', (route) => route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [{ name: '物流', count: 1 }], keywords: [], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', (route) => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  const start = Date.now()
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('情感分布', { exact: true })).toBeVisible()
  await expect(page.getByText('评论趋势（按天）', { exact: true })).toBeVisible()
  await expect(page.getByRole('region', { name: '评论重放' })).toHaveCount(0)
  console.log(`Dashboard mock: charts visible after ${Date.now() - start} ms`)
})

test('demo mode opts into replay and built-in scenarios across reloads', async ({ page }, testInfo) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  const requests: string[] = []
  const actions: string[] = []
  const createdScenarios: string[] = []
  await page.route('**/api/datasets/7/stats**', (route) =>
    route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [], keywords: [], trend: [] } }),
  )
  await page.route('**/api/datasets/7/comments**', (route) => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  await page.route('**/api/scenarios', (route) => {
    requests.push('scenarios')
    return route.fulfill({ json: { scenarios: [{ id: 'trial', name: '演示场景样本', description: '预标注样本', count: 2, days: 1 }] } })
  })
  await page.route('**/api/datasets', (route) => {
    if (route.request().method() !== 'POST') return route.fallback()
    createdScenarios.push(route.request().postDataJSON().scenarioId)
    return route.fulfill({ json: { id: '7', count: 2 } })
  })
  let replay = { generation: 'first', status: 'idle', revision: 0, speed: 5, total: 2, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null, alertCount: 0, alerts: [], liveComments: [] }
  await page.route('**/api/datasets/7/simulate**', (route) => {
    if (route.request().method() === 'GET') {
      requests.push('replay')
    } else {
      const action = new URL(route.request().url()).pathname.split('/').at(-1)!
      actions.push(action)
      replay = { ...replay, revision: replay.revision + 1 }
      if (action === 'start') replay = { ...replay, status: 'playing', inflow: 1 }
      if (action === 'pause') replay = { ...replay, status: 'paused' }
      if (action === 'replay') replay = { ...replay, status: 'playing', generation: 'restarted', inflow: 0 }
    }
    return route.fulfill({ json: replay })
  })

  const replayPanel = page.getByRole('region', { name: '评论重放' })
  const toggle = page.getByRole('switch', { name: '启用演示模式' })
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('情感分布', { exact: true })).toBeVisible()
  await expect(replayPanel).toHaveCount(0)
  await page.screenshot({ path: testInfo.outputPath('dashboard-default.png'), fullPage: true })
  await page.goto('/import')
  await expect(page.getByText('粘贴评论导入', { exact: true })).toBeVisible()
  await expect(page.getByText('演示数据 · 内置舆情场景')).toHaveCount(0)
  expect(requests).toEqual([])

  await page.goto('/settings')
  await expect(toggle).not.toBeChecked()
  await toggle.press('Space')
  await expect(toggle).toBeChecked()
  await page.reload()
  await expect(toggle).toBeChecked()
  await expect(page.locator('main > div')).toHaveCSS('opacity', '1')
  await page.screenshot({ path: testInfo.outputPath('demo-mode-settings.png'), fullPage: true })
  await page.goto('/import')
  await page.getByRole('button', { name: /演示场景样本/ }).click()
  await expect(page).toHaveURL(/\/dashboard\?dataset=7$/)
  expect(createdScenarios).toEqual(['trial'])
  await replayPanel.getByRole('button', { name: '播放', exact: true }).click()
  await replayPanel.getByRole('button', { name: '暂停', exact: true }).click()
  await expect(replayPanel.getByText(/已暂停 · 1 \/ 2 条/)).toBeVisible()
  await page.reload()
  await expect(replayPanel.getByRole('button', { name: '继续', exact: true })).toBeEnabled()
  await replayPanel.getByRole('button', { name: '重播', exact: true }).click()
  const confirmation = page.getByRole('dialog', { name: '重新播放评论' })
  await expect(confirmation).toBeVisible()
  await confirmation.getByRole('button', { name: '确认重播' }).click()
  await expect(replayPanel.getByText(/播放中 · 0 \/ 2 条/)).toBeVisible()
  await page.screenshot({ path: testInfo.outputPath('dashboard-demo-mode.png'), fullPage: true })
  expect(actions).toEqual(['start', 'pause', 'replay'])
  expect(requests).toContain('scenarios')
  expect(requests).toContain('replay')

  await page.goto('/settings')
  await toggle.press('Space')
  await page.reload()
  await expect(toggle).not.toBeChecked()
  const requestCount = requests.length
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('情感分布', { exact: true })).toBeVisible()
  await expect(replayPanel).toHaveCount(0)
  await page.goto('/import')
  await expect(page.getByText('粘贴评论导入', { exact: true })).toBeVisible()
  await expect(page.getByText('演示数据 · 内置舆情场景')).toHaveCount(0)
  expect(requests).toHaveLength(requestCount)
})

test('empty dashboard directs users to import and mentions scenarios only in demo mode', async ({ page }) => {
  await page.route('**/api/datasets', (route) => route.fulfill({ json: { datasets: [] } }))
  await page.goto('/dashboard')
  await expect(page.getByText(/先导入一批真实反馈/)).toBeVisible()
  await expect(page.getByText(/创建内置场景/)).toHaveCount(0)
  await expect(page.getByRole('link', { name: '导入数据', exact: true }).last()).toHaveAttribute('href', '/data?tab=import')
  await page.goto('/settings')
  await page.getByRole('switch', { name: '启用演示模式' }).press('Space')
  await page.goto('/dashboard')
  await expect(page.getByText(/创建内置场景/)).toBeVisible()
})

test('settings remove the dictionary and dashboard explains saved AI keywords', async ({ page }) => {
  await page.goto('/settings')
  await expect(page.getByRole('button', { name: '保存词典' })).toHaveCount(0)
  await expect(page.getByText('自定义关键词词典', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '保存设置', exact: true })).toBeVisible()
  const dictionaryRequests: string[] = []
  page.on('request', request => { if (new URL(request.url()).searchParams.has('dictionary')) dictionaryRequests.push(request.url()) })
  await page.route('**/api/datasets/7/stats**', route => route.fulfill({ json: { total: 3, analyzed: 2, sentiment: { pos: 1, neu: 1, neg: 1 }, topics: [], keywords: [{ word: 'AI识别的业务关键词', count: 2 }], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', route => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByText('关键词云（AI 分析结果）', { exact: true })).toBeVisible()
  await expect(page.getByText('汇总已分析 2 / 3 条评论的关键词；同一关键词在每条评论中只计一次。')).toBeVisible()
  expect(dictionaryRequests).toEqual([])
  await page.route('**/api/datasets/7/stats**', route => route.fulfill({ json: { total: 3, analyzed: 3, sentiment: { pos: 1, neu: 1, neg: 1 }, topics: [], keywords: [], trend: [] } }))
  await page.reload()
  await expect(page.getByText('已分析评论暂未提取到关键词。')).toBeVisible()
})

test('members with dataset view permission can play, change speed, and pause replay', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('insight-demo-mode', 'true'))
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets/7/stats**', route => route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [], keywords: [], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', route => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  const actions: string[] = []
  let state = { generation: 'test-round', status: 'idle', revision: 0, speed: 5, total: 0, inflow: 0, windowCount: 0, windowAnalyzed: 0, windowNegRate: null, alertCount: 0, alerts: [], liveComments: [] }
  await page.route('**/api/datasets/7/simulate**', route => {
    if(route.request().method()==='GET') return route.fulfill({json:state})
    const action=new URL(route.request().url()).pathname.split('/').at(-1)!
    actions.push(action)
    if(action==='start')state={...state,status:'playing',total:2,revision:state.revision+1}
    if(action==='pause')state={...state,status:'paused',revision:state.revision+1}
    if(action==='speed')state={...state,speed:10,revision:state.revision+1}
    return route.fulfill({json:state})
  })
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByRole('button', { name: '播放', exact: true })).toBeEnabled()
  await expect(page.getByLabel('评论重放速度')).toBeEnabled()
  await page.getByRole('button', { name: '播放', exact: true }).click()
  await expect(page.getByRole('button', { name: '暂停', exact: true })).toBeVisible()
  await page.getByLabel('评论重放速度').selectOption('10')
  await page.getByRole('button', { name: '暂停', exact: true }).click()
  await expect(page.getByRole('button', { name: '继续', exact: true })).toBeVisible()
  expect(actions).toEqual(['start', 'speed', 'pause'])
})

test('replay controls remain disabled without dataset view permission', async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem('insight-demo-mode', 'true'))
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: [] }] } }))
  await page.route('**/api/datasets/7/stats**', route => route.fulfill({ json: { total: 2, analyzed: 2, sentiment: { pos: 1, neu: 0, neg: 1 }, topics: [], keywords: [], trend: [] } }))
  await page.route('**/api/datasets/7/comments**', route => route.fulfill({ json: { comments: [], total: 0, page: 1 } }))
  await page.goto('/dashboard?dataset=7')
  await expect(page.getByRole('button', { name: '播放', exact: true })).toBeDisabled()
  await expect(page.getByLabel('评论重放速度')).toBeDisabled()
  await expect(page.getByText('需要此评论集的查看权限才能控制评论重放。')).toBeVisible()
})

test('missing account model configuration explains disabled analysis without hiding history', async ({ page }) => {
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'run_analysis', 'manage_problems', 'generate_reports'] }] } }))
  await page.route('**/api/datasets/7/workflows/current', route => route.fulfill({ json: { job: { id: '9', datasetId: '7', status: 'completed', stage: 'done', total: 2, analysisDone: 2, processed: 2, assigned: 2, failed: 0, unassigned: 0, reportId: 51, attempt: 1, error: '' } } }))
  await page.route('**/api/datasets/7/analysis', route => route.fulfill({ json: { job: { id: '8', datasetId: '7', status: 'done', total: 2, processed: 2, failed: 0, concurrency: 6 } } }))
  await page.goto('/analysis?dataset=7')
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词' })).toHaveCount(0)
  await expect((await aiAction(page, '一键自动分析'))).toBeDisabled()
  await expect(page.getByText(/当前账号尚未配置 API Key/)).toBeVisible()
  await expect(page.getByRole('link', { name: '前往模型设置' })).toHaveAttribute('href', '/settings')
  await expect(page.getByText('String must contain at least 1 character(s)')).toHaveCount(0)
  await expect(page.getByText(/任务 #9 · 已完成/)).toBeVisible()
  await expect(page.getByRole('link', { name: '查看自动报告' })).toBeVisible()
  await page.getByRole('link', { name: '前往模型设置' }).click()
  await page.getByPlaceholder('sk-...').fill('test-key-for-member')
  await page.getByPlaceholder('https://api.openai.com/v1').fill('not-a-url')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await page.goto('/analysis?dataset=7')
  await expect(page.getByText(/AI 服务地址格式不正确/)).toBeVisible()
  await expect((await aiAction(page, '一键自动分析'))).toBeDisabled()
  await page.getByRole('link', { name: '前往模型设置' }).click()
  await page.getByPlaceholder('https://api.openai.com/v1').fill('https://example.com/v1')
  await page.getByRole('button', { name: '保存设置', exact: true }).click()
  await page.goto('/analysis?dataset=7')
  await expect((await aiAction(page, '一键自动分析'))).toBeEnabled()
  await expect(page.getByRole('button', { name: '仅分析情感、主题与关键词' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: '前往模型设置' })).toHaveCount(0)
})

test('ongoing workflow controls remain usable without a locally saved key', async ({ page }) => {
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'run_analysis', 'manage_problems', 'generate_reports'] }] } }))
  let status = 'running'
  await page.route('**/api/datasets/7/workflows/current', route => route.fulfill({ json: { job: { id: '9', datasetId: '7', status, stage: 'analysis', total: 2, analysisDone: 0, processed: 0, assigned: 0, failed: 0, unassigned: 0, reportId: null, attempt: 1, error: '' } } }))
  await page.route('**/api/datasets/7/workflows/9/pause', route => { status = 'paused'; return route.fulfill({ json: { ok: true } }) })
  await page.goto('/analysis?dataset=7')
  await expect(page.getByText(/当前账号尚未配置 API Key/)).toBeVisible()
  await expect(page.getByRole('button', { name: '停止自动流程' })).toBeEnabled()
  await page.getByRole('button', { name: '暂停整个流程' }).click()
  await expect(page.getByRole('button', { name: '继续自动流程' })).toBeEnabled()
})

test('quality review can label praise without changing business categories', async ({ page }) => {
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member', displayName: '售后处理专员小王' }, csrfToken: 'test' } }))
  const run = { id: '9', source: 'assist', model: 'mock', status: 'completed', createdAt: '2026-12-02T08:00:00Z' }
  let sampled = false
  let reviewed = false
  await page.route('**/api/datasets/7/classification-runs', route => route.fulfill({ json: { runs: [run] } }))
  await page.route('**/api/datasets/7/classification-runs/9?*', route => route.fulfill({ json: {
    run, accuracy: reviewed ? 0 : null,
    metrics: { total: 1, valid: 1, failed: 0, pending: 0, sampled: Number(sampled), reviewed: Number(reviewed), correct: 0 },
    items: sampled ? [{ id: '1', commentId: '11', content: '体验很好', kind: 'uncertain', predictionTitle: '暂不归类', goldKind: 'praise', goldTitle: '好评', reviewedAt: reviewed ? run.createdAt : null, correct: reviewed ? false : null }] : [],
    previous: {},
  } }))
  await page.route('**/api/datasets/7/classification-runs/9/sample', route => {
    sampled = true
    return route.fulfill({ json: { ok: true } })
  })
  await page.route('**/api/datasets/7/classification-runs/9/predictions/1', route => {
    reviewed = true
    return route.fulfill({ json: { ok: true } })
  })
  const businessWrites:string[]=[]
  page.on('request', request => {if(request.method()==='POST' && request.url().includes('/problems'))businessWrites.push(request.url())})
  await page.reload()
  const tabs = page.getByRole('navigation', { name: '问题处理标签' })
  await expect(tabs.getByRole('link', { name: '问题卡片' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('region', { name: '问题卡片列表' })).toBeVisible()
  await tabs.getByRole('link', { name: '归类评估', exact: true }).click()
  await expect(page).toHaveURL(/\/problems\?dataset=7&tab=quality$/)
  await expect(page.getByRole('region', { name: '问题卡片列表' })).toHaveCount(0)
  await expect(page.getByRole('heading', { name: '归类质量评估' })).toBeVisible()
  await expect(page.getByRole('link', { name: '成员管理', exact: true })).toHaveCount(0)
  await expect(page.getByText('暂无评估', {exact:true})).toBeVisible()
  await page.getByRole('button', { name: '抽取本轮最多 150 条核对样本' }).click()
  await page.getByLabel('人工标注归属').selectOption('praise')
  const saved=page.waitForRequest(request=>request.url().endsWith('/predictions/1')&&request.method()==='PATCH')
  await page.getByRole('button',{name:'确认正确归属'}).click()
  expect((await saved).postDataJSON()).toEqual({kind:'praise'})
  await expect(page.getByText('0%', { exact: true })).toBeVisible()
  await page.goBack()
  await expect(page.getByRole('region', { name: '问题卡片列表' })).toBeVisible()
  await page.goForward()
  await expect(page.getByText('0%', { exact: true })).toBeVisible()
  expect(businessWrites).toEqual([])
})

test('card review loads linked feedback and saves a human answer without moving it', async ({ page }) => {
  let reviewed = false
  await page.route('**/api/datasets/7/classification-runs', route => route.fulfill({ json: { runs: [] } }))
  await page.route('**/api/datasets/7/problems/3/reviews?*', route => route.fulfill({ json: {
    items: [{ commentId: '10', content: '快递迟到了', goldKind: reviewed ? 'uncertain' : '',
      goldProblemId: null, goldTitle: reviewed ? '暂不归类' : '', reviewedAt: reviewed ? '2026-12-02T08:00:00Z' : null }],
    total: 1, page: 1, limit: 20,
  } }))
  await page.route('**/api/datasets/7/problems/3/reviews/10', route => {
    expect(route.request().method()).toBe('PATCH')
    expect(route.request().postDataJSON()).toEqual({ kind: 'uncertain' })
    reviewed = true
    return route.fulfill({ json: { ok: true } })
  })
  const writes: string[] = []
  page.on('request', request => {
    if (request.method() !== 'GET' && request.url().includes('/api/datasets/7/')) writes.push(new URL(request.url()).pathname)
  })
  await page.goto('/problems?dataset=7&tab=quality')
  const runPicker = page.getByRole('combobox', { name: 'AI 评估轮次' })
  const cardPicker = page.getByRole('combobox', { name: '选择待核对的问题卡片' })
  const [runBox, cardBox] = await Promise.all([runPicker.boundingBox(), cardPicker.boundingBox()])
  expect(cardBox!.x).toBeLessThan(runBox!.x)
  expect(Math.abs(cardBox!.y - runBox!.y)).toBeLessThan(2)
  expect(cardBox!.width).toBeLessThan(runBox!.width)
  await cardPicker.selectOption('3')
  await expect(page.getByText('快递迟到了', { exact: true })).toBeVisible()
  await page.getByRole('combobox', { name: '人工判定归属' }).selectOption('uncertain')
  await page.getByRole('button', { name: '保存人工答案' }).click()
  await expect(page.getByText('人工答案：暂不归类', { exact: true })).toBeVisible()
  expect(writes).toEqual(['/api/datasets/7/problems/3/reviews/10'])
})

test('view-only employees can inspect quality results but cannot label', async ({ page }) => {
  await page.route('**/api/auth/status', route => route.fulfill({ json: { user: { ...user, id: '2', role: 'member' }, csrfToken: 'test' } }))
  await page.route('**/api/datasets', route => route.fulfill({ json: { datasets: [{ id: '7', name: '测试评论集', permissions: ['view'] }] } }))
  const run={id:'9',source:'automation',model:'mock',status:'completed',createdAt:'2026-12-02T08:00:00Z'}
  await page.route('**/api/datasets/7/classification-runs',route=>route.fulfill({json:{runs:[run]}}))
  await page.route('**/api/datasets/7/classification-runs/9?*',route=>route.fulfill({json:{run,accuracy:null,metrics:{total:1,valid:1,failed:0,pending:0,sampled:1,reviewed:0,correct:0},items:[{id:'1',commentId:'11',content:'体验很好',predictionTitle:'暂不归类',kind:'uncertain',reviewedAt:null}],previous:{}}}))
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/quality?dataset=7&tag=a&tag=b#review')
  await expect(page).toHaveURL(/\/problems\?dataset=7&tag=a&tag=b&tab=quality#review$/)
  await expect(page.getByRole('navigation', { name: '问题处理标签' }).getByRole('link', { name: '归类评估' })).toHaveAttribute('aria-current', 'page')
  await expect(page.getByRole('navigation', { name: '移动导航' }).getByRole('link', { name: '质检', exact: true })).toHaveCount(0)
  await expect(page.getByText('当前评论集仅可查看质检结果，抽样和标注需要“处理问题”权限。')).toBeVisible()
  await expect(page.getByText('体验很好', { exact: true })).toBeVisible()
  await expect(page.getByRole('button', { name: '确认正确归属' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: '抽取本轮最多 150 条核对样本' })).toHaveCount(0)
  await expect(page.getByLabel('人工标注归属')).toBeDisabled()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true)
})

test('quality comparison uses the selected dataset and browser model after confirmation', async ({ page }) => {
  await page.route('**/api/datasets', route => route.fulfill({ json: {
    datasets: [{ id: '7', name: '测试评论集', permissions: ['view', 'manage_problems', 'run_analysis'] }],
  } }))
  await page.route('**/api/datasets/7/classification-runs', route => route.fulfill({ json: { runs: [] } }))
  await page.route('**/api/datasets/7/classification-comparison/wiki', route => route.fulfill({
    json: { pages: [{ id: '21', title: '登录闪退 Wiki' }] },
  }))
  let requests = 0
  await page.route('**/api/datasets/7/classification-comparison?*', route => {
    requests++
    expect(new URL(route.request().url()).searchParams.get('wikiId')).toBe('21')
    expect(route.request().postDataJSON()).toMatchObject({ apiKey: 'test-key', model: 'mock', temperature: 0.2 })
    expect(route.request().headers()['x-csrf-token']).toBe('test')
    const baseline = { elapsedMs: 1200, requests: 1, failedRequests: 0, valid: 4, correct: 2, usageRequests: 1,
      usage: { prompt_tokens: 40, completion_tokens: 15, total_tokens: 55 } }
    const result = { sampleSize: 4, enrichedBatches: 1, wikiTitle: '登录闪退 Wiki', baseline,
      enhanced: { ...baseline, elapsedMs: 1500, correct: 3, usage: { prompt_tokens: 50, completion_tokens: 15, total_tokens: 65 } } }
    return route.fulfill({ contentType: 'text/event-stream', body:
      'data: {"completed":0,"total":2}\n\ndata: ' + JSON.stringify({ result }) + '\n\n' })
  })
  await page.goto('/problems?dataset=7&tab=quality')
  await page.getByLabel('参考 Wiki', { exact: true }).selectOption('21')
  await page.getByRole('button', { name: '运行真实对照' }).click()
  const confirmation = page.getByRole('dialog', { name: '运行真实归类对照？' })
  await expect(confirmation).toBeVisible()
  await expect(confirmation).toContainText('登录闪退 Wiki')
  expect(requests).toBe(0)
  await confirmation.getByRole('button', { name: '开始对照' }).click()
  await expect(page.getByRole('row', { name: /归类准确率/ })).toContainText('50.0%（2/4）')
  await expect(page.getByRole('row', { name: /归类准确率/ })).toContainText('75.0%（3/4）')
  await expect(page.getByRole('row', { name: /归类耗时/ })).toContainText('1.50 秒')
  await expect(page.getByRole('row', { name: /总 Token/ })).toContainText('65')
  await expect(page.getByText('本次参考 Wiki：登录闪退 Wiki')).toBeVisible()
  expect(requests).toBe(1)
})
